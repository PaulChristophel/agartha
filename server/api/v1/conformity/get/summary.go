package conformity

import (
	"fmt"
	"net/http"
	"time"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	matModel "github.com/PaulChristophel/agartha/server/model/salt/materializedView"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// staleDays is how long a minion can go without a highstate before it counts as stale.
const staleDays = 7

const isChanged = "changed_count > 0"

// isStale compares with the time of the refresh, since old data says nothing about later check-ins.
var isStale = fmt.Sprintf("COALESCE(alter_time < refreshed_at - INTERVAL '%d days', false)", staleDays)

// Summary counts the minions that the user can see.
type Summary struct {
	Total         int64 `json:"total" example:"120"`
	Conforming    int64 `json:"conforming" example:"100"`
	NonConforming int64 `json:"non_conforming" example:"12"`
	FailedToRun   int64 `json:"failed_to_run" example:"3"`
	NoHighstate   int64 `json:"no_highstate" example:"5"`
	// Changed counts minions where states made changes, whatever their status.
	Changed int64 `json:"changed" example:"7"`
	// Stale counts minions whose last check-in was more than StaleDays before the refresh.
	Stale     int64 `json:"stale" example:"4"`
	StaleDays int   `json:"stale_days" gorm:"-" example:"7"`
	// RefreshedAt is when the data was collected, or null without minions.
	RefreshedAt *time.Time `json:"refreshed_at" example:"2006-01-02T15:04:05.999999-07:00"`
}

// GetSummary counts minions by conformity.
//
//	@Summary		Count minions by conformity.
//	@Description	Count the minions by status, changes and age, and tell when the data was collected.
//	@Tags			Conformity
//	@Produce		json
//	@Success		200	{object}	Summary
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/conformity/summary [get]
//	@Security		Bearer
func GetSummary(c *gin.Context) {
	var summary Summary
	err := db.DB.WithContext(c.Request.Context()).Model(&matModel.Conformity{}).Scopes(saltaccess.From(c).Returns("id")).Select(`
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE status = 'conforming') AS conforming,
		COUNT(*) FILTER (WHERE status = 'non_conforming') AS non_conforming,
		COUNT(*) FILTER (WHERE status = 'failed_to_run') AS failed_to_run,
		COUNT(*) FILTER (WHERE status = 'no_highstate') AS no_highstate,
		COUNT(*) FILTER (WHERE ` + isChanged + `) AS changed,
		COUNT(*) FILTER (WHERE ` + isStale + `) AS stale,
		MAX(refreshed_at) AS refreshed_at`).Scan(&summary).Error
	if err != nil {
		logger.GetLogger().Error("Failed to summarize conformity", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to summarize conformity.")
		return
	}
	summary.StaleDays = staleDays
	c.JSON(http.StatusOK, summary)
}
