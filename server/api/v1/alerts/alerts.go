// Package alerts lists what is wrong now.
package alerts

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/upkeep"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// maxListed limits the problems of each kind that are listed. The counts have all.
const maxListed = 1000

var kinds = []string{upkeep.AlertQuiet, upkeep.AlertConformity, upkeep.AlertKey, upkeep.AlertFailures}

// Alert is a minion or a function with a problem.
type Alert struct {
	Kind string `json:"kind" enums:"quiet,conformity,key,failures" example:"conformity"`
	// Subject is the ID of the minion, or the function for failures.
	Subject string `json:"subject" example:"web1"`
	// Since is when Agartha first told the channel for alerts about it, or null if it didn't.
	Since *time.Time `json:"since"`
}

// Alerts are the problems that the caller may see.
type Alerts struct {
	// Counts has the number of problems of each kind. Kinds that the caller may not see are missing.
	Counts map[string]int `json:"counts" example:"conformity:2,quiet:1"`
	// QuietDays is how many days without a return make a minion quiet.
	QuietDays int     `json:"quiet_days" example:"3"`
	Alerts    []Alert `json:"alerts"`
}

// Finder finds problems.
type Finder interface {
	Problems(ctx context.Context, kind string) (subjects []string, known bool, err error)
	QuietDays() int
}

// AddRoutes registers the route with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, finder Finder) {
	rg.GET("/alerts", list(database, finder))
}

// list godoc
//
//	@Summary		List what is wrong now.
//	@Description	Returns the accepted minions that returned nothing for some days (quiet), those that don't conform with their highstate (conformity), those whose key waits to be accepted (key), and the functions that fail far more often than usual (failures). It looks now, whether or not a channel is told about these. The caller gets the minions that they can read, keys with the permission to list them, and functions if they can read the jobs of all minions. Each kind lists at most 1000; the counts have all.
//	@Tags			Alerts
//	@Produce		json
//	@Param			kind	query		string	false	"Only this kind"	Enums(quiet, conformity, key, failures)
//	@Success		200		{object}	Alerts
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/alerts [get]
//	@Security		Bearer
func list(database *gorm.DB, finder Finder) gin.HandlerFunc {
	return func(c *gin.Context) {
		wanted := kinds
		if kind := c.Query("kind"); kind != "" {
			if !slices.Contains(kinds, kind) {
				httputil.NewError(c, http.StatusBadRequest, "The kind is quiet, conformity, key or failures.")
				return
			}
			wanted = []string{kind}
		}
		ctx, scope := c.Request.Context(), saltaccess.From(c)
		found := Alerts{Counts: map[string]int{}, QuietDays: finder.QuietDays(), Alerts: []Alert{}}
		for _, kind := range wanted {
			switch kind {
			case upkeep.AlertFailures:
				if !scope.AllJobs {
					continue
				}
			case upkeep.AlertKey:
				allowed, ok := middleware.HasWheelPermission(c, database, "key.list_all")
				if !ok {
					return
				}
				if !allowed {
					continue
				}
			}
			subjects, known, err := finder.Problems(ctx, kind)
			if err != nil {
				fail(c, err)
				return
			}
			if !known {
				continue
			}
			if kind == upkeep.AlertQuiet || kind == upkeep.AlertConformity {
				subjects = slices.DeleteFunc(subjects, func(id string) bool { return !scope.SeesJobsOf(id) })
			}
			found.Counts[kind] = len(subjects)
			for _, subject := range subjects[:min(len(subjects), maxListed)] {
				found.Alerts = append(found.Alerts, Alert{Kind: kind, Subject: subject})
			}
		}
		if len(found.Alerts) > 0 {
			var told []model.Alert
			if err := database.WithContext(ctx).Where("kind IN ?", wanted).Find(&told).Error; err != nil {
				fail(c, err)
				return
			}
			since := make(map[[2]string]*time.Time, len(told))
			for _, alert := range told {
				since[[2]string{alert.Kind, alert.Subject}] = &alert.Since
			}
			for i, alert := range found.Alerts {
				found.Alerts[i].Since = since[[2]string{alert.Kind, alert.Subject}]
			}
		}
		c.JSON(http.StatusOK, found)
	}
}

func fail(c *gin.Context, err error) {
	logger.GetLogger().Error("Failed to look for problems", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to look for problems.")
}
