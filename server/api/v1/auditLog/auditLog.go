// Package auditLog lets superusers search the audit log.
package auditLog

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const maxPerPage = 100

var categories = []string{"auth", "salt", "key", "playbook", "salt_tree", "saved_job", "saved_filter", "inventory", "rollout", "schedule", "notification", "token", "credential", "team", "cache", "audit", "other"}

// Entry is an audit entry as the API returns it.
type Entry struct {
	ID       uint64    `json:"id"`
	Time     time.Time `json:"time"`
	Username string    `json:"username" example:"megadude"`
	// Known is false if a failed sign-in didn't name a user for certain. What Agartha did by itself
	// has the username Agartha and is known.
	Known   bool   `json:"known"`
	Action  string `json:"action" example:"salt.run"`
	Summary string `json:"summary" example:"state.apply on web*"`
	// Status is the HTTP status of the response, or 0 until the request finishes.
	Status    int                `json:"status" example:"200"`
	ClientIP  string             `json:"client_ip" example:"192.0.2.1"`
	UserAgent string             `json:"user_agent"`
	Details   model.AuditDetails `json:"details"`
}

// Page is one page of the audit log.
type Page struct {
	Count   int64   `json:"count"`
	Results []Entry `json:"results"`
}

type handler struct {
	database *gorm.DB
}

// AddRoutes registers the audit log. Only superusers can read it.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	rg.GET("/audit_log", middleware.AdministrationRequired(), handler{database: database}.list)
}

// list searches the audit log.
//
//	@Summary		Search the audit log.
//	@Description	Returns sign-ins and what users changed or ran, newest first. Only superusers can read it.
//	@Tags			AuditLog
//	@Produce		json
//	@Param			search		query		string	false	"Text in the username, the summary or the address"
//	@Param			category	query		string	false	"Kind of action"	Enums(auth, salt, key, playbook, salt_tree, saved_job, saved_filter, inventory, rollout, schedule, notification, token, credential, team, cache, audit, other)
//	@Param			failed		query		bool	false	"Only failed requests"
//	@Param			since		query		string	false	"Earliest time in RFC 3339 format"
//	@Param			until		query		string	false	"Latest time in RFC 3339 format"
//	@Param			page		query		int		false	"Page, starting with 1"
//	@Param			per_page	query		int		false	"Entries per page, at most 100"	default(50)
//	@Success		200			{object}	Page
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/audit_log [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	query := h.database.WithContext(c.Request.Context()).Model(&model.AuditEntry{})
	if category := c.Query("category"); category != "" {
		if !slices.Contains(categories, category) {
			httputil.NewError(c, http.StatusBadRequest, "The category must be one of "+strings.Join(categories, ", ")+".")
			return
		}
		query = query.Where("split_part(action, '.', 1) = ?", category)
	}
	if c.Query("failed") == "true" {
		query = query.Where("status >= 400")
	}
	if search := strings.TrimSpace(c.Query("search")); search != "" {
		query = query.Where(`strpos(lower(username), lower(@text)) > 0 OR strpos(lower(summary), lower(@text)) > 0
			OR strpos(client_ip, @text) > 0 OR strpos(details->>'forwarded_for', @text) > 0`,
			map[string]any{"text": strings.ReplaceAll(strings.ToValidUTF8(search, ""), "\x00", "")})
	}
	for name, condition := range map[string]string{"since": "created_at >= ?", "until": "created_at <= ?"} {
		value := c.Query(name)
		if value == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, value)
		if err != nil {
			httputil.NewError(c, http.StatusBadRequest, "The "+name+" time must look like 2026-01-31T12:00:00Z.")
			return
		}
		query = query.Where(condition, at)
	}
	page, pageOK := number(c, "page", 1, 1_000_000)
	perPage, perPageOK := number(c, "per_page", 50, maxPerPage)
	if !pageOK || !perPageOK {
		return
	}

	query = query.Session(&gorm.Session{})
	result := Page{Results: []Entry{}}
	var entries []model.AuditEntry
	err := query.Count(&result.Count).Error
	if err == nil {
		err = query.Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&entries).Error
	}
	if err != nil {
		logger.GetLogger().Error("Failed to load the audit log", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to load the audit log.")
		return
	}
	for _, entry := range entries {
		result.Results = append(result.Results, Entry{
			ID: entry.ID, Time: entry.CreatedAt, Username: entry.Username, Known: entry.UserID != nil || entry.Action == audit.CleanupAction,
			Action: entry.Action, Summary: entry.Summary, Status: entry.Status,
			ClientIP: entry.ClientIP, UserAgent: entry.UserAgent, Details: entry.Details,
		})
	}
	c.JSON(http.StatusOK, result)
}

func number(c *gin.Context, name string, fallback, highest int) (int, bool) {
	value := c.Query(name)
	if value == "" {
		return fallback, true
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > highest {
		httputil.NewError(c, http.StatusBadRequest, name+" must be between 1 and "+strconv.Itoa(highest)+".")
		return 0, false
	}
	return parsed, true
}
