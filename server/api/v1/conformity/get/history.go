package conformity

import (
	"net/http"
	"strconv"
	"time"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Day counts all minions at the last refresh of a day.
type Day struct {
	Day           string `json:"day" example:"2026-12-23"`
	Total         int64  `json:"total" example:"120"`
	Conforming    int64  `json:"conforming" example:"100"`
	NonConforming int64  `json:"non_conforming" example:"12"`
	FailedToRun   int64  `json:"failed_to_run" example:"3"`
	NoHighstate   int64  `json:"no_highstate" example:"5"`
}

// GetHistory returns how conformity developed.
//
//	@Summary		Conformity over time.
//	@Description	The totals of each day on which the conformity data was refreshed, oldest first. They cover all minions, so the list is empty for callers who can't read the jobs of all of them.
//	@Tags			Conformity
//	@Produce		json
//	@Param			days	query		int	false	"How far to go back, 1 to 730. The default is 90."
//	@Success		200		{array}		Day
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/conformity/history [get]
//	@Security		Bearer
func GetHistory(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "90"))
	if err != nil || days < 1 || days > 730 {
		httputil.NewError(c, http.StatusBadRequest, "days must be a number from 1 to 730.")
		return
	}
	history := []Day{}
	if !saltaccess.From(c).AllJobs {
		c.JSON(http.StatusOK, history)
		return
	}
	err = db.DB.WithContext(c.Request.Context()).Model(&model.ConformityDay{}).
		Select("to_char(day, 'YYYY-MM-DD') AS day, total, conforming, non_conforming, failed_to_run, no_highstate").
		Where("day > ?", time.Now().AddDate(0, 0, -days).Format(time.DateOnly)).Order("conformity_days.day").Scan(&history).Error
	if err != nil {
		logger.GetLogger().Error("Failed to load the conformity history", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to load the conformity history.")
		return
	}
	c.JSON(http.StatusOK, history)
}
