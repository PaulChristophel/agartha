package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// APITokenPrefix starts every API token, so that the server can tell them from sign-in tokens.
const APITokenPrefix = "agt_"

const apiTokenKey = "api_token"

// apiTokenRoutes are all that API tokens can use: starting and following jobs. Everything else needs
// a sign-in, so that a leaked token can't change keys, settings or other tokens.
var apiTokenRoutes = map[string]bool{
	"GET /api/v1/saved_jobs":              true,
	"POST /api/v1/saved_jobs/:id/resolve": true,
	"GET /api/v1/runs":                    true,
	"POST /api/v1/runs":                   true,
	"GET /api/v1/runs/:id":                true,
	"GET /api/v1/jobs/:jid":               true,
	"GET /api/v1/schedules":               true,
	"POST /api/v1/schedules/:id/run":      true,
}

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
		if !apiTokenRoutes[c.Request.Method+" "+c.FullPath()] {
			httputil.NewError(c, http.StatusForbidden, "API tokens can only list saved jobs and schedules, start jobs and follow them.")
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
		// Every minute is precise enough, and spares the database a write for each request.
		database.WithContext(c.Request.Context()).Model(&model.APIToken{}).
			Where("id = ? AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')", token.ID).
			Update("last_used_at", gorm.Expr("now()"))
		c.Set("username", token.User.Username)
		c.Set("user_id", token.UserID)
		c.Set(apiTokenKey, token.Name)
		c.Next()
	}
}

// APITokenName returns the name of the API token that signed in the request, if one did.
func APITokenName(c *gin.Context) (string, bool) {
	name, ok := c.Get(apiTokenKey)
	text, _ := name.(string)
	return text, ok
}
