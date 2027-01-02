// Package audit records sign-ins and what users change or run.
package audit

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/forward"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	contextKey   = "audit_record"
	saveTimeout  = 5 * time.Second
	maxSummary   = 1000
	statusClosed = 499
)

// actions names the routes that change something. An empty name leaves a route out, because it only
// refreshes a view of existing data or changes how the pages look. Routes that are missing here are recorded as "other.change".
var actions = map[string]string{
	"POST /auth/token":  "auth.login",
	"POST /auth/logout": "auth.logout",

	"POST /auth/two_factor/setup":               "two_factor.setup",
	"POST /auth/two_factor/enable":              "two_factor.enable",
	"POST /auth/two_factor/disable":             "two_factor.disable",
	"POST /auth/two_factor/recovery_codes":      "two_factor.recovery_codes",
	"DELETE /api/v1/admin/users/:id/two_factor": "two_factor.reset",
	// Sign-in services send the browser back with GET.
	"GET /cas":                "auth.login",
	"GET /auth/oidc/callback": "auth.login",

	"POST /api/v1/netapi":       "salt.run",
	"POST /api/v1/netapi/":      "salt.run",
	"POST /api/v1/netapi/login": "salt.login",

	"POST /api/v1/salt_keys":                    "key.write",
	"POST /api/v1/salt_keys/minion_keys/accept": "key.accept",
	"POST /api/v1/salt_keys/minion_keys/reject": "key.reject",
	"POST /api/v1/salt_keys/minion_keys/delete": "key.delete",
	// Looking up fingerprints only reads.
	"POST /api/v1/salt_keys/minion_keys/fingerprints": "",
	"DELETE /api/v1/salt_keys/bank/:bank":             "key.delete",
	"DELETE /api/v1/salt_keys/:bank/*key":             "key.delete",

	"POST /api/v1/playbooks":              "playbook.create",
	"POST /api/v1/playbooks/import":       "playbook.import",
	"PUT /api/v1/playbooks/:id":           "playbook.update",
	"DELETE /api/v1/playbooks/:id":        "playbook.delete",
	"POST /api/v1/playbooks/git":          "playbook.import",
	"PUT /api/v1/playbooks/:id/source":    "playbook.follow",
	"DELETE /api/v1/playbooks/:id/source": "playbook.unfollow",
	"POST /api/v1/playbooks/:id/sync":     "playbook.sync",

	"POST /api/v1/salt_trees":       "salt_tree.create",
	"PUT /api/v1/salt_trees/:id":    "salt_tree.update",
	"DELETE /api/v1/salt_trees/:id": "salt_tree.delete",

	"POST /api/v1/saved_jobs":               "saved_job.create",
	"PUT /api/v1/saved_jobs/:id":            "saved_job.update",
	"DELETE /api/v1/saved_jobs/:id":         "saved_job.delete",
	"POST /api/v1/saved_filters":            "saved_filter.create",
	"PUT /api/v1/saved_filters/:id":         "saved_filter.update",
	"DELETE /api/v1/saved_filters/:id":      "saved_filter.delete",
	"POST /api/v1/inventories":              "inventory.create",
	"POST /api/v1/runs/test":                "inventory.test",
	"PUT /api/v1/inventories/:id":           "inventory.update",
	"DELETE /api/v1/inventories/:id":        "inventory.delete",
	"POST /api/v1/inventories/git":          "inventory.import",
	"POST /api/v1/inventories/lookup":       "inventory.lookup",
	"PUT /api/v1/inventories/:id/source":    "inventory.follow",
	"DELETE /api/v1/inventories/:id/source": "inventory.unfollow",
	"POST /api/v1/inventories/:id/sync":     "inventory.sync",

	"POST /api/v1/import": "import.run",

	// Filling in a survey runs nothing.
	"POST /api/v1/saved_jobs/:id/resolve": "",

	"POST /api/v1/runs":                          "playbook.run",
	"POST /api/v1/runs/master/:run/stop":         "playbook.stop",
	"POST /api/v1/runs/runner/:runner/:run/stop": "playbook.stop",

	"POST /api/v1/runs/:id/stop":    "rollout.stop",
	"POST /api/v1/runs/:id/approve": "rollout.approve",

	"POST /api/v1/schedules":            "schedule.create",
	"PUT /api/v1/schedules/:id":         "schedule.update",
	"PUT /api/v1/schedules/:id/enabled": "schedule.update",
	"DELETE /api/v1/schedules/:id":      "schedule.delete",
	// The job records itself, as it does when its time comes.
	"POST /api/v1/schedules/:id/run":  "",
	"POST /api/v1/notifications/test": "notification.test",

	"POST /api/v1/tokens":       "token.create",
	"DELETE /api/v1/tokens/:id": "token.delete",

	"POST /api/v1/credentials":       "credential.create",
	"PUT /api/v1/credentials/:id":    "credential.update",
	"DELETE /api/v1/credentials/:id": "credential.delete",

	"POST /api/v1/teams":                     "team.create",
	"PUT /api/v1/teams/:id":                  "team.update",
	"DELETE /api/v1/teams/:id":               "team.delete",
	"PUT /api/v1/teams/:id/salt_groups":      "team.salt_groups",
	"POST /api/v1/teams/:id/members":         "team.add_member",
	"DELETE /api/v1/teams/:id/members/:user": "team.remove_member",

	"POST /api/v1/salt_cache/":             "cache.create",
	"DELETE /api/v1/salt_cache/uuid/:uuid": "cache.delete",
	"DELETE /api/v1/salt_cache/bank/:bank": "cache.delete",
	"DELETE /api/v1/salt_cache/:bank/*key": "cache.delete",
	"DELETE /api/v2/salt_cache/:key/*bank": "cache.delete",

	"PUT /api/v1/preferences":                  "",
	"POST /api/v1/conformity/refresh":          "",
	"POST /api/v1/salt_cache/fun_keys/refresh": "",
	"POST /api/v1/salt_minion/keys/refresh":    "",
}

// Record is the entry for the current request. All methods accept a nil Record, which belongs to a
// request that isn't recorded.
type Record struct {
	entry    model.AuditEntry
	skipped  bool
	status   int
	context  context.Context
	database *gorm.DB
}

// Log records every request that can change something, after the handlers ran. Handlers can add
// details through From.
func Log(database *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		action, known := actions[c.Request.Method+" "+c.FullPath()]
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			if !known {
				c.Next()
				return
			}
		}
		if known && action == "" {
			c.Next()
			return
		}
		if !known {
			action = "other.change"
		}

		request := c.Request.Method + " " + c.Request.URL.Path
		record := &Record{
			// The entry must be saved even if the client is gone.
			context:  context.WithoutCancel(c.Request.Context()),
			database: database,
			entry: model.AuditEntry{
				CreatedAt: time.Now(),
				Action:    action,
				Summary:   request,
				ClientIP:  c.ClientIP(),
				UserAgent: c.Request.UserAgent(),
				Details:   model.AuditDetails{Request: request},
			},
		}
		if forwarded := strings.Join(c.Request.Header.Values("X-Forwarded-For"), ", "); forwarded != record.entry.ClientIP {
			record.entry.Details.ForwardedFor = forwarded
		}
		if user, ok := middleware.AuthenticatedUser(c); ok {
			record.SetUser(user.ID, user.Username)
		}
		if name, ok := middleware.APITokenName(c); ok {
			record.entry.Details.Method = "API token " + name
		}
		c.Set(contextKey, record)

		finished := false
		defer func() {
			status := c.Writer.Status()
			if !finished && !c.Writer.Written() {
				status = http.StatusInternalServerError
			}
			if c.Request.Context().Err() != nil && status >= http.StatusInternalServerError {
				status = statusClosed
				record.Fail("The client disconnected before the answer arrived. The request may still have been carried out.")
			}
			if status >= http.StatusBadRequest {
				record.Fail(c.GetString(httputil.ErrorMessageKey))
			}
			if record.status != 0 {
				status = record.status
			}
			record.entry.Status = status
			record.Save()
		}()
		c.Next()
		finished = true
	}
}

// From returns the record of the current request, or nil.
func From(c *gin.Context) *Record {
	value, _ := c.Get(contextKey)
	record, _ := value.(*Record)
	return record
}

// Describe replaces the summary, which is the path of the request at first.
func (r *Record) Describe(format string, arguments ...any) {
	if r != nil {
		r.entry.Summary = fmt.Sprintf(format, arguments...)
	}
}

// Fail explains why the request failed. The first explanation counts.
func (r *Record) Fail(reason string) {
	if r != nil && r.entry.Details.Reason == "" {
		r.entry.Details.Reason = reason
	}
}

// FailWith is for failures that the response status doesn't show, such as redirects.
func (r *Record) FailWith(status int, reason string) {
	if r != nil {
		r.status = status
		r.Fail(reason)
	}
}

// SetUser names who sent the request.
// SetAction replaces the action that the route names, for routes that do several things.
func (r *Record) SetAction(action string) {
	if r != nil {
		r.entry.Action = action
	}
}

func (r *Record) SetUser(id uint, username string) {
	if r != nil {
		r.entry.UserID, r.entry.Username = &id, username
	}
}

// SetSignIn describes a sign-in whose user isn't known yet.
func (r *Record) SetSignIn(username, method string) {
	if r != nil {
		r.entry.Username, r.entry.Details.Method = username, method
		r.entry.Summary = "Sign in"
	}
}

// Skip leaves the request out of the log.
func (r *Record) Skip() {
	if r != nil {
		r.skipped = true
	}
}

// Save stores the entry. Calling it before a long operation keeps a trace if the server stops.
func (r *Record) Save() {
	if r == nil || r.skipped {
		return
	}
	r.entry.Username = clean(r.entry.Username, 255)
	r.entry.Action = clean(r.entry.Action, 64)
	r.entry.Summary = clean(r.entry.Summary, maxSummary)
	r.entry.ClientIP = clean(r.entry.ClientIP, 64)
	r.entry.UserAgent = clean(r.entry.UserAgent, 500)
	details := &r.entry.Details
	details.Request = clean(details.Request, 500)
	details.Method = clean(details.Method, 64)
	details.Reason = clean(details.Reason, 1000)
	details.ForwardedFor = clean(details.ForwardedFor, 500)

	ctx, cancel := context.WithTimeout(r.context, saveTimeout)
	defer cancel()
	if r.entry.Status != 0 {
		// Unfinished entries are saved again when they finish.
		defer func() { forwardEntry(r.entry) }()
	}
	if err := r.database.WithContext(ctx).Save(&r.entry).Error; err != nil {
		// The server log still tells who did what.
		logger.GetLogger().Error("Failed to save an audit entry",
			zap.Error(err),
			zap.String("username", r.entry.Username),
			zap.String("action", r.entry.Action),
			zap.String("summary", r.entry.Summary),
			zap.Int("status", r.entry.Status),
			zap.String("client_ip", r.entry.ClientIP),
		)
	}
}

// Entry is an audit entry as it is forwarded.
type Entry struct {
	ID        uint64             `json:"id"`
	Time      time.Time          `json:"time"`
	UserID    *uint              `json:"user_id"`
	Username  string             `json:"username"`
	Action    string             `json:"action"`
	Summary   string             `json:"summary"`
	Status    int                `json:"status"`
	ClientIP  string             `json:"client_ip"`
	UserAgent string             `json:"user_agent"`
	Details   model.AuditDetails `json:"details"`
}

func forwardEntry(entry model.AuditEntry) {
	forward.Send("audit", Entry{
		ID: entry.ID, Time: entry.CreatedAt, UserID: entry.UserID, Username: entry.Username, Action: entry.Action,
		Summary: entry.Summary, Status: entry.Status, ClientIP: entry.ClientIP, UserAgent: entry.UserAgent, Details: entry.Details,
	})
}

// clean shortens the text and removes what PostgreSQL can't store. Otherwise a client could keep an
// entry out of the log by sending such characters.
func clean(text string, limit int) string {
	if len(text) > 4*limit {
		text = text[:4*limit]
	}
	text = strings.ReplaceAll(strings.ToValidUTF8(text, "\uFFFD"), "\x00", "\uFFFD")
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit-1]) + "…"
}
