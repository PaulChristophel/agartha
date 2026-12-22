// Package dashboard answers what the cards of the dashboard need and no other page asks for.
package dashboard

import (
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/middleware"
	"github.com/PaulChristophel/agartha/server/saltaccess"
)

// listedQuiet limits the minions that are named. The count covers all of them.
const listedQuiet = 100

var returnsTable = "salt_returns"

// SetOptions sets the names of Salt's tables.
func SetOptions(tables config.SaltDBTables) {
	if tables.SaltReturns != "" {
		returnsTable = tables.SaltReturns
	}
}

// AddRoutes registers the routes. They only read, so reading Salt's data is enough for them.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	rg.POST("/dashboard/quiet_minions", middleware.SaltPermissionRequired(database, middleware.ReadSaltData), quietMinions(database))
	addListRoutes(rg, database)
}

// QuietRequest names the accepted minions, as the Keys card got them from the database or from Salt.
type QuietRequest struct {
	Minions []string `json:"minions" binding:"max=100000"`
	// Days without a return, 1 to 90. 0 is 3.
	Days int `json:"days" example:"3"`
}

// QuietMinion is an accepted minion without a recent return.
type QuietMinion struct {
	ID string `json:"id" example:"web1"`
	// LastReturn is empty if the minion never returned anything that is still stored.
	LastReturn *time.Time `json:"last_return"`
}

// QuietMinions are the named minions that the caller can read and that returned nothing lately.
type QuietMinions struct {
	Days     int           `json:"days" example:"3"`
	Accepted int           `json:"accepted" example:"120"`
	Count    int           `json:"count" example:"2"`
	Minions  []QuietMinion `json:"minions"`
}

// quietMinions godoc
//
//	@Summary		Quiet minions
//	@Description	Of the accepted minions named, those that the caller can read and that returned nothing for some days: those without any stored return first, then the longest quiet. At most 100 are named; count has all. It only reads.
//	@Tags			Dashboard
//	@Accept			json
//	@Produce		json
//	@Param			request	body		QuietRequest	true	"The accepted minions"
//	@Success		200		{object}	QuietMinions
//	@Failure		400		{object}	httputil.HTTPError400
//	@Router			/api/v1/dashboard/quiet_minions [post]
//	@Security		Bearer
func quietMinions(database *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		// The dashboard asks for this on its own, and it changes nothing.
		audit.From(c).Skip()
		var request QuietRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			httputil.NewError(c, http.StatusBadRequest, "The minions are not valid.")
			return
		}
		days := request.Days
		if days == 0 {
			days = 3
		}
		if days < 1 || days > 90 {
			httputil.NewError(c, http.StatusBadRequest, "days must be a number from 1 to 90.")
			return
		}
		ctx := c.Request.Context()
		scope := saltaccess.From(c)
		accepted := slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(request.Minions))), func(id string) bool {
			return id == "" || !scope.SeesJobsOf(id)
		})

		var recent []string
		err := database.WithContext(ctx).Table(returnsTable).Distinct("id").
			Where("alter_time >= ?", time.Now().AddDate(0, 0, -days)).Pluck("id", &recent).Error
		if err != nil {
			httputil.NewError(c, http.StatusInternalServerError, "The returns can't be read.")
			return
		}
		quiet := quietOf(accepted, recent)

		var last []struct {
			ID   string
			Last time.Time
		}
		if len(quiet) > 0 {
			err = database.WithContext(ctx).Table(returnsTable).Select("id, max(alter_time) AS last").
				Where("id IN ?", quiet).Group("id").Scan(&last).Error
			if err != nil {
				httputil.NewError(c, http.StatusInternalServerError, "The returns can't be read.")
				return
			}
		}
		seen := make(map[string]time.Time, len(last))
		for _, row := range last {
			seen[row.ID] = row.Last
		}
		c.JSON(http.StatusOK, QuietMinions{Days: days, Accepted: len(accepted), Count: len(quiet), Minions: ordered(quiet, seen)})
	}
}

// quietOf returns the minions that have no recent return.
func quietOf(accepted, recent []string) []string {
	returned := make(map[string]bool, len(recent))
	for _, id := range recent {
		returned[id] = true
	}
	quiet := []string{}
	for _, id := range accepted {
		if !returned[id] {
			quiet = append(quiet, id)
		}
	}
	return quiet
}

// ordered puts minions that never returned first, then the longest quiet, and keeps at most
// listedQuiet of them.
func ordered(quiet []string, seen map[string]time.Time) []QuietMinion {
	minions := make([]QuietMinion, len(quiet))
	for i, id := range quiet {
		minions[i].ID = id
		if at, ok := seen[id]; ok {
			minions[i].LastReturn = &at
		}
	}
	slices.SortStableFunc(minions, func(a, b QuietMinion) int {
		switch {
		case a.LastReturn == nil && b.LastReturn == nil:
			return 0
		case a.LastReturn == nil:
			return -1
		case b.LastReturn == nil:
			return 1
		}
		return a.LastReturn.Compare(*b.LastReturn)
	})
	return minions[:min(len(minions), listedQuiet)]
}
