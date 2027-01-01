package conformity

import (
	"net/http"
	"strconv"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// FailingState is a state that failed in the latest highstate of some minions.
type FailingState struct {
	// State is the function of the state.
	State string `json:"state" example:"pkg.installed"`
	// StateID is the ID of the state in its SLS file.
	StateID string `json:"state_id" example:"install nginx"`
	SLS     string `json:"sls" example:"webserver.nginx"`
	Minions int64  `json:"minions" example:"12"`
	// Examples are the first of these minions.
	Examples []string `json:"examples" gorm:"serializer:json" example:"web1,web2"`
}

// failedStates finds the failed states in the latest highstates of the minions that didn't conform at
// the last refresh, each once per minion. The key of a state is its module, ID, name and function.
// The name can differ between minions, and a state whose requisite failed isn't the cause.
func failedStates(database *gorm.DB, scope saltaccess.Scope) *gorm.DB {
	failed := database.Table("vw_salt_highstates AS highstate").
		Joins("JOIN mat_conformity ON mat_conformity.id = highstate.id AND mat_conformity.status = 'non_conforming'").
		Joins(`CROSS JOIN LATERAL jsonb_each(CASE WHEN jsonb_typeof(highstate.return) = 'object' THEN highstate.return ELSE '{}'::jsonb END) AS item(key, value)`).
		Scopes(scope.Returns("highstate.id")).
		Where("item.value ->> 'result' = 'false'").
		Where("COALESCE(item.value ->> 'comment', '') NOT LIKE 'One or more requisite failed%'").
		Select(`DISTINCT highstate.id AS minion,
			split_part(item.key, '_|-', 1) || '.' || split_part(item.key, '_|-', 4) AS state,
			COALESCE(item.value ->> '__id__', split_part(item.key, '_|-', 2)) AS state_id,
			COALESCE(item.value ->> '__sls__', '') AS sls`)
	return database.Table("(?) AS failed", failed)
}

func failingStates(database *gorm.DB, scope saltaccess.Scope, limit int) ([]FailingState, error) {
	states := []FailingState{}
	err := failedStates(database, scope).
		Select("state, state_id, sls, COUNT(*) AS minions, to_jsonb((array_agg(minion ORDER BY minion))[1:5]) AS examples").
		Group("state, state_id, sls").Order("minions DESC, state, state_id, sls").Limit(limit).Scan(&states).Error
	return states, err
}

// GetFailingStates finds the states that fail on the most minions.
//
//	@Summary		Most common failing states.
//	@Description	Counts on how many minions each state failed in their latest highstate, the most common first. It covers the minions that didn't conform when the conformity data was refreshed. States that only failed because of a requisite are left out.
//	@Tags			Conformity
//	@Produce		json
//	@Param			limit	query		int	false	"How many states to return, 1 to 100. The default is 20."
//	@Success		200		{array}		FailingState
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/conformity/failing_states [get]
//	@Security		Bearer
func GetFailingStates(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		httputil.NewError(c, http.StatusBadRequest, "limit must be a number from 1 to 100.")
		return
	}
	states, err := failingStates(db.DB.WithContext(c.Request.Context()), saltaccess.From(c), limit)
	if err != nil {
		logger.GetLogger().Error("Failed to count failing states", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to count failing states.")
		return
	}
	c.JSON(http.StatusOK, states)
}

// GetFailingStateMinions finds the minions on which a state fails.
//
//	@Summary		Minions on which a state fails.
//	@Description	Returns the IDs of all minions on which a state failed in their latest highstate, as counted by the most common failing states. The list is empty if it doesn't fail anywhere.
//	@Tags			Conformity
//	@Produce		json
//	@Param			state		query		string	true	"The function of the state"	example(pkg.installed)
//	@Param			state_id	query		string	true	"The ID of the state"
//	@Param			sls			query		string	false	"The SLS file of the state"
//	@Success		200			{array}		string
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/conformity/failing_states/minions [get]
//	@Security		Bearer
func GetFailingStateMinions(c *gin.Context) {
	state, stateID := c.Query("state"), c.Query("state_id")
	if state == "" || stateID == "" {
		httputil.NewError(c, http.StatusBadRequest, "state and state_id are required.")
		return
	}
	minions := []string{}
	err := failedStates(db.DB.WithContext(c.Request.Context()), saltaccess.From(c)).
		Where("state = ? AND state_id = ? AND sls = ?", state, stateID, c.Query("sls")).
		Order("minion").Pluck("minion", &minions).Error
	if err != nil {
		logger.GetLogger().Error("Failed to list the minions of a failing state", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to list the minions of a failing state.")
		return
	}
	c.JSON(http.StatusOK, minions)
}
