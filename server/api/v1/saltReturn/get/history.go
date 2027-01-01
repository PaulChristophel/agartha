package saltReturn

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// History tells how often functions ran and failed.
type History struct {
	// Since is the first day with counts, or null if there are none.
	Since *string `json:"since" example:"2026-10-01"`
	// Days are those with returns of the chosen functions, oldest first.
	Days []HistoryDay `json:"days"`
	// Functions are all that returned something in this time, whichever were chosen.
	Functions []HistoryFunction `json:"functions"`
}

// HistoryDay counts the returns of a day.
type HistoryDay struct {
	Day       string `json:"day" example:"2026-12-23"`
	Succeeded int64  `json:"succeeded" example:"120"`
	Failed    int64  `json:"failed" example:"3"`
}

// HistoryFunction counts the returns of a function.
type HistoryFunction struct {
	Fun       string `json:"fun" example:"runner.state.orch"`
	Succeeded int64  `json:"succeeded" example:"120"`
	Failed    int64  `json:"failed" example:"3"`
	// SucceededBefore and FailedBefore are for as many days right before.
	SucceededBefore int64 `json:"succeeded_before" example:"118"`
	FailedBefore    int64 `json:"failed_before" example:"1"`
}

const counts = "SUM(succeeded) AS succeeded, SUM(failed) AS failed"

// GetHistory returns how often functions ran and failed over time.
//
//	@Summary		Functions over time.
//	@Description	Counts the returns per day and per function, with one return for each minion that ran it. The counts stay when the returns are deleted. They cover all minions, so they are empty for callers who can't read the jobs of all of them.
//	@Tags			SaltReturn
//	@Produce		json
//	@Param			days	query		int			false	"How many days to count, 1 to 365, today included. The default is 30."
//	@Param			fun		query		[]string	false	"Only these functions in days, such as state.apply, or runner.* for all that start with it."	collectionFormat(multi)
//	@Success		200		{object}	History
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_return/history [get]
//	@Security		Bearer
func GetHistory(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	if err != nil || days < 1 || days > 365 {
		httputil.NewError(c, http.StatusBadRequest, "days must be a number from 1 to 365.")
		return
	}
	history := History{Days: []HistoryDay{}, Functions: []HistoryFunction{}}
	if !saltaccess.From(c).AllJobs {
		c.JSON(http.StatusOK, history)
		return
	}
	database := db.DB.WithContext(c.Request.Context())
	now := time.Now()
	from, before := now.AddDate(0, 0, 1-days).Format(time.DateOnly), now.AddDate(0, 0, 1-2*days).Format(time.DateOnly)

	err = database.Raw("SELECT to_char(MIN(day), 'YYYY-MM-DD') FROM function_days").Row().Scan(&history.Since)
	if err == nil {
		err = chosen(database.Table("function_days"), c.QueryArray("fun")).
			Select("to_char(day, 'YYYY-MM-DD') AS day, "+counts).
			Where("day >= ?", from).Group("function_days.day").Order("function_days.day").Scan(&history.Days).Error
	}
	if err == nil {
		err = database.Raw(`SELECT fun, COALESCE(SUM(succeeded) FILTER (WHERE day >= @from), 0) AS succeeded,
			COALESCE(SUM(failed) FILTER (WHERE day >= @from), 0) AS failed,
			COALESCE(SUM(succeeded) FILTER (WHERE day < @from), 0) AS succeeded_before,
			COALESCE(SUM(failed) FILTER (WHERE day < @from), 0) AS failed_before
			FROM function_days WHERE day >= @before GROUP BY fun ORDER BY fun`,
			map[string]any{"from": from, "before": before}).Scan(&history.Functions).Error
	}
	if err != nil {
		logger.GetLogger().Error("Failed to load the history of functions", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to load the history of functions.")
		return
	}
	c.JSON(http.StatusOK, history)
}

// chosen limits a query to functions. Those that end with * stand for all with that beginning.
func chosen(query *gorm.DB, functions []string) *gorm.DB {
	var conditions []string
	var values []any
	for _, fun := range functions {
		if prefix, ok := strings.CutSuffix(fun, "*"); ok {
			conditions = append(conditions, "starts_with(fun, ?)")
			values = append(values, prefix)
		} else if fun != "" {
			conditions = append(conditions, "fun = ?")
			values = append(values, fun)
		}
	}
	if len(conditions) == 0 {
		return query
	}
	return query.Where(strings.Join(conditions, " OR "), values...)
}
