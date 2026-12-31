package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// APITokenPrefix starts every API token, so that the server can tell them from sign-in tokens.
const APITokenPrefix = "agt_"

const (
	apiTokenKey  = "api_token"
	tokenJobsKey = "api_token_jobs"
	noPillarKey  = "api_token_no_pillar"
)

// The routes that API tokens can use. Everything else needs a sign-in, so that a leaked token can't
// change keys, settings or other tokens.
var (
	// runRoutes are for starting and following jobs.
	runRoutes = map[string]bool{
		"GET /api/v1/saved_jobs":              true,
		"GET /api/v1/saved_jobs/:id":          true,
		"POST /api/v1/saved_jobs/:id/resolve": true,
		"GET /api/v1/runs":                    true,
		"POST /api/v1/runs":                   true,
		"GET /api/v1/runs/:id":                true,
		"GET /api/v1/runs/:id/stream":         true,
		"GET /api/v1/jobs/:jid":               true,
		"GET /api/v1/schedules":               true,
		"GET /api/v1/schedules/:id":           true,
		"POST /api/v1/schedules/:id/run":      true,
	}
	// readRoutes only read. Events, the cache, keys, credentials and users aren't among them.
	readRoutes = map[string]bool{
		"GET /api/v1/conformity/failing_states":            true,
		"GET /api/v1/conformity/failing_states/minions":    true,
		"GET /api/v1/alerts":                               true,
		"GET /api/v1/saved_jobs/:id":                       true,
		"GET /api/v1/schedules/:id":                        true,
		"GET /api/v1/saved_jobs":                           true,
		"GET /api/v1/schedules":                            true,
		"GET /api/v1/runs":                                 true,
		"GET /api/v1/runs/:id":                             true,
		"GET /api/v1/runs/:id/stream":                      true,
		"GET /api/v1/jobs/counts":                          true,
		"GET /api/v1/jobs/:jid":                            true,
		"GET /api/v1/jid":                                  true,
		"GET /api/v1/jid/:jid":                             true,
		"GET /api/v1/salt_return":                          true,
		"GET /api/v1/salt_return/fun":                      true,
		"GET /api/v1/salt_return/history":                  true,
		"GET /api/v1/salt_return/:jid":                     true,
		"GET /api/v1/salt_return/:jid/:id":                 true,
		"GET /api/v1/salt_minion":                          true,
		"GET /api/v1/salt_minion/uuid/:uuid":               true,
		"GET /api/v1/salt_minion/grains_keys":              true,
		"GET /api/v1/salt_minion/pillar_keys":              true,
		"GET /api/v1/salt_minion/targets/count":            true,
		"GET /api/v1/salt_minion/:minion_id":               true,
		"GET /api/v1/salt_minion/:minion_id/ansible_facts": true,
		"GET /api/v1/conformity/":                          true,
		"GET /api/v1/conformity/summary":                   true,
		"GET /api/v1/conformity/history":                   true,
		"GET /api/v1/conformity/:id":                       true,
		"GET /api/v1/high_state":                           true,
		"GET /api/v1/high_state/:id":                       true,
	}
	// jobRoutes are for tokens with chosen saved jobs. reachesJob checks those with an ID, and the
	// handlers of the others ask TokenJobs.
	jobRoutes = map[string]bool{
		"GET /api/v1/saved_jobs":              true,
		"GET /api/v1/saved_jobs/:id":          true,
		"POST /api/v1/saved_jobs/:id/resolve": true,
		"GET /api/v1/runs":                    true,
		"POST /api/v1/runs":                   true,
		"GET /api/v1/runs/:id":                true,
		"GET /api/v1/runs/:id/stream":         true,
		"GET /api/v1/jobs/:jid":               true,
	}
)

// HashAPIToken returns what the database stores of a token.
func HashAPIToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// APITokenAuth signs in requests with an API token. Requests with other credentials go on to
// AuthRequired.
// maxDays returns the longest that a token lasts as it is now, because superusers can change it.
func APITokenAuth(database *gorm.DB, maxDays func() int) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || parts[0] != "Bearer" || !strings.HasPrefix(parts[1], APITokenPrefix) {
			c.Next()
			return
		}
		route := c.Request.Method + " " + c.FullPath()
		if !runRoutes[route] && !readRoutes[route] {
			httputil.NewError(c, http.StatusForbidden, "API tokens can't do that.")
			c.Abort()
			return
		}
		var token model.APIToken
		query := database.WithContext(c.Request.Context()).Preload("User").
			Where("hash = ? AND (expires_at IS NULL OR expires_at > now())", HashAPIToken(parts[1]))
		// Lowering the limit also ends older tokens.
		if most := maxDays(); most > 0 {
			query = query.Where("created_at > now() - make_interval(days => ?)", most)
		}
		err := query.First(&token).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			httputil.NewError(c, http.StatusUnauthorized, "The API token is not valid, was revoked or has expired.")
			c.Abort()
			return
		case err != nil:
			httputil.NewError(c, http.StatusInternalServerError, "Unable to check the API token.")
			c.Abort()
			return
		}
		allowed, problem := false, ""
		switch {
		case token.Access == model.TokenReads:
			allowed, problem = readRoutes[route], "This API token can only read minions, returns, conformity, jobs and runs."
		case token.Access == model.TokenRuns && len(token.SavedJobIDs) > 0:
			allowed, problem = jobRoutes[route], "This API token can only start and follow its saved jobs."
			if allowed {
				allowed, err = reachesJob(c, database, route, token.SavedJobIDs)
			}
		case token.Access == model.TokenRuns:
			allowed, problem = runRoutes[route], "This API token can only list saved jobs and schedules, start jobs and follow them."
		}
		if err != nil {
			httputil.NewError(c, http.StatusInternalServerError, "Unable to check the API token.")
			c.Abort()
			return
		}
		if !allowed {
			httputil.NewError(c, http.StatusForbidden, problem)
			c.Abort()
			return
		}
		// Every minute is precise enough, and spares the database a write for each request.
		database.WithContext(c.Request.Context()).Model(&model.APIToken{}).
			Where("id = ? AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')", token.ID).
			Update("last_used_at", gorm.Expr("now()"))
		c.Set("username", token.User.Username)
		c.Set("user_id", token.UserID)
		c.Set(apiTokenKey, token.Name)
		c.Set(tokenJobsKey, token.SavedJobIDs)
		c.Set(noPillarKey, !token.Pillar)
		c.Next()
	}
}

// APITokenName returns the name of the API token that signed in the request, if one did.
func APITokenName(c *gin.Context) (string, bool) {
	name, ok := c.Get(apiTokenKey)
	text, _ := name.(string)
	return text, ok
}

// ReadsPillar tells whether the request may read the pillar of the minions that the user can see.
// Only API tokens may be kept from it. Which pillar that is depends on saltaccess.Scope.
func ReadsPillar(c *gin.Context) bool { return !c.GetBool(noPillarKey) }

// RequirePillar refuses API tokens that can't read pillar.
func RequirePillar(c *gin.Context) {
	if !ReadsPillar(c) {
		httputil.NewError(c, http.StatusForbidden, "This API token can't read pillar.")
		c.Abort()
		return
	}
	c.Next()
}

// TokenJobs returns the saved jobs that the API token of the request is limited to, or nil if there
// is no such limit.
func TokenJobs(c *gin.Context) []uint {
	value, _ := c.Get(tokenJobsKey)
	jobs, _ := value.([]uint)
	return jobs
}

// RunsOf limits a query to the runs of saved jobs, with the steps of rollouts.
func RunsOf(query *gorm.DB, jobs []uint) *gorm.DB {
	return query.Where("saved_job_id IN ? OR parent_id IN (SELECT id FROM job_runs WHERE saved_job_id IN ?)", jobs, jobs)
}

// reachesJob tells whether the saved job, run or Salt job in the address belongs to the saved jobs.
func reachesJob(c *gin.Context, database *gorm.DB, route string, jobs []uint) (bool, error) {
	column := ""
	switch route {
	case "GET /api/v1/saved_jobs", "GET /api/v1/runs", "POST /api/v1/runs":
		return true, nil
	case "GET /api/v1/saved_jobs/:id", "POST /api/v1/saved_jobs/:id/resolve":
		id, err := strconv.ParseUint(c.Param("id"), 10, 63)
		return err == nil && slices.Contains(jobs, uint(id)), nil
	case "GET /api/v1/runs/:id", "GET /api/v1/runs/:id/stream":
		if _, err := strconv.ParseUint(c.Param("id"), 10, 63); err != nil {
			return false, nil
		}
		column = "id"
	case "GET /api/v1/jobs/:jid":
		column = "jid"
	default:
		return false, nil
	}
	value := c.Param(column)
	if value == "" {
		return false, nil
	}
	var found int64
	err := RunsOf(database.WithContext(c.Request.Context()).Model(&model.JobRun{}), jobs).
		Where(column+" = ?", value).Count(&found).Error
	return found > 0, err
}
