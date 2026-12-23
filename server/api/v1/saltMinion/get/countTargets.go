package saltMinion

import (
	"net/http"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/salt/view"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TargetCount tells how many minions a command would reach.
type TargetCount struct {
	// Matched is null if only Salt can resolve the target.
	Matched *int64 `json:"matched" example:"48"`
	// Total counts all minions that the caller can read.
	Total int64 `json:"total" example:"340"`
}

// CountTargets godoc
//
//	@Summary		Count the minions of a target.
//	@Description	Counts the known minions that a target matches, without asking them. Minions decide for themselves whether they match, so this is an estimate. It is null for targets that only Salt can resolve, such as nodegroups, pillar and compound targets with grains.
//	@Tags			SaltMinion
//	@Produce		json
//	@Param			tgt			query		string	true	"Target"		example(web*)
//	@Param			tgt_type	query		string	false	"Target type"	example(glob)
//	@Success		200			{object}	TargetCount
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_minion/targets/count [get]
//	@Security		Bearer
func CountTargets(c *gin.Context) {
	tgt := c.Query("tgt")
	if tgt == "" || len(tgt) > 100_000 {
		httputil.NewError(c, http.StatusBadRequest, "tgt is missing or too long.")
		return
	}
	// The cache can list a minion both as "id" and as "id:suffix".
	query := db.DB.WithContext(c.Request.Context()).Model(&model.SaltMinion{}).
		Select("COUNT(DISTINCT split_part(minion_id, ':', 1))").Scopes(saltaccess.From(c).Minions("minion_id"))
	var result TargetCount
	err := query.Session(&gorm.Session{}).Scan(&result.Total).Error
	if err == nil {
		if targeted, unsupported := saltaccess.Targeted(tgt, c.Query("tgt_type"), "minion_id", "grains"); unsupported == nil {
			var matched int64
			err = query.Session(&gorm.Session{}).Scopes(targeted).Scan(&matched).Error
			result.Matched = &matched
		}
	}
	if err != nil {
		logger.GetLogger().Error("Failed to count targeted minions", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to count minions.")
		return
	}
	c.JSON(http.StatusOK, result)
}
