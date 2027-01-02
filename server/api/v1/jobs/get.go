package jobs

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/model/custom"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Detail combines a stored job and all its returns. Unknown counts remain null.
type Detail struct {
	JID     string             `json:"jid"`
	Load    custom.JSON        `json:"load"`
	Returns []model.SaltReturn `json:"returns"`
	// Targets are the minions that the job was sent to.
	Targets         []string   `json:"targets"`
	TargetedCount   *int       `json:"targeted_count"`
	ReturnedCount   int        `json:"returned_count"`
	SuccessfulCount int        `json:"successful_count"`
	FailedCount     int        `json:"failed_count"`
	PendingCount    *int       `json:"pending_count"`
	StartedAt       *time.Time `json:"started_at"`
	LastReturnAt    *time.Time `json:"last_return_at"`
	// SaltSSH tells that the job ran through salt-ssh. Salt then stores the user of the master in load,
	// so StartedBy names who started the job in Agartha, if anyone did.
	SaltSSH   bool   `json:"salt_ssh"`
	StartedBy string `json:"started_by,omitempty" example:"ann"`
}

type handler struct {
	database *gorm.DB
	tables   config.SaltDBTables
}

// getJob retrieves a job with its complete stored returns.
//
// @Summary Get a job with its returns and summary.
// @Description Returns the original load and the stored returns of all minions that the user can read, ordered by minion ID. targets lists the minions that the job was sent to, from load.Minions, load.minions or the event that Salt sent when it published the job. Without any of these, targets and the targeted and pending counts are null; pending counts targeted IDs without a return and does not imply they are still running. Success counts use the stored return success flag. started_at is the stored job alter_time, not a measured execution start; last_return_at is the newest return alter_time. Jobs without returns return an empty array and a null last_return_at. salt_ssh tells that the job ran through salt-ssh; Salt stores the user that the master runs as for these, so started_by names who started the job in Agartha, if anyone did.
// @Tags Jobs
// @Produce json
// @Param jid path string true "Stored job identifier"
// @Param load_output query bool false "Load the return and full_ret fields of the returns. This defaults to true; false leaves them null, which keeps jobs of many minions small"
// @Success 200 {object} Detail
// @Failure 401 {object} httputil.HTTPError401
// @Failure 403 {object} httputil.HTTPError403
// @Failure 404 {object} httputil.HTTPError404
// @Failure 500 {object} httputil.HTTPError500
// @Router /api/v1/jobs/{jid} [get]
// @Security Bearer
func (h handler) getJob(c *gin.Context) {
	database := h.database.WithContext(c.Request.Context())
	scope := saltaccess.From(c)
	var job model.JID
	result := database.Table(h.tables.JIDs).Scopes(scope.Jobs(h.tables.SaltReturns, h.tables.UseJSONB)).Where("jid = ?", c.Param("jid")).Find(&job)
	if result.Error != nil {
		h.fail(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		httputil.NewError(c, http.StatusNotFound, "No jid present.")
		return
	}
	returns := make([]model.SaltReturn, 0)
	columns := []string{"fun", "jid", "id", model.SuccessColumn, "alter_time"}
	if loadOutput, err := strconv.ParseBool(c.Query("load_output")); err != nil || loadOutput {
		columns = append(columns, "return", "full_ret")
	}
	if err := scope.JobReturns(database, h.tables.SaltReturns).Select(columns).Where("jid = ?", job.JID).Order("id ASC").Find(&returns).Error; err != nil {
		h.fail(c, err)
		return
	}
	scope.MarkHidden(returns)
	viaSSH := model.ViaSSH(job.Load.Data)
	scope.HideMinions(job.Load.Data)
	scope.HidePillar(job.Load.Data)
	targets, known := resolvedTargets(job.Load)
	if !known {
		var err error
		if targets, err = h.publishedTargets(database, job.JID, scope); err != nil {
			h.fail(c, err)
			return
		}
	}
	detail := summarize(job, returns, targets)
	if detail.SaltSSH = viaSSH; viaSSH {
		starters, err := audit.Starters(c.Request.Context(), h.database, []string{job.JID})
		if err != nil {
			// The job itself matters more.
			logger.GetLogger().Warn("Failed to find out who started a job", zap.Error(err))
		}
		detail.StartedBy = starters[job.JID]
	}
	c.JSON(http.StatusOK, detail)
}

// publishedTargets reads the targeted minions from the event of a job, because many returners don't
// store them with the job. It returns nil if there is none.
func (h handler) publishedTargets(database *gorm.DB, jid string, scope saltaccess.Scope) ([]string, error) {
	var event model.SaltEvent
	result := database.Table(h.tables.SaltEvents).Select("data").Where("tag = ?", "salt/job/"+jid+"/new").Limit(1).Find(&event)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	scope.HideMinions(event.Data.Data)
	targets, _ := resolvedTargets(event.Data)
	return targets, nil
}

func (h handler) fail(c *gin.Context, err error) {
	logger.GetLogger().Error("Failed to fetch job details", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to fetch job details.")
}

// summarize counts the returns. Without known targets, they are nil.
func summarize(job model.JID, returns []model.SaltReturn, targets []string) Detail {
	detail := Detail{Targets: targets, JID: job.JID, Load: job.Load, Returns: returns, StartedAt: job.AlterTime, ReturnedCount: len(returns)}
	returnedIDs := make(map[string]bool, len(returns))
	for _, ret := range returns {
		returnedIDs[ret.ID] = true
		if ret.Success {
			detail.SuccessfulCount++
		} else {
			detail.FailedCount++
		}
		if ret.AlterTime != nil && (detail.LastReturnAt == nil || ret.AlterTime.After(*detail.LastReturnAt)) {
			detail.LastReturnAt = ret.AlterTime
		}
	}
	if targets != nil {
		targeted, pending := len(targets), 0
		for _, id := range targets {
			if !returnedIDs[id] {
				pending++
			}
		}
		detail.TargetedCount, detail.PendingCount = &targeted, &pending
	}
	return detail
}

// resolvedTargets returns each targeted minion once, in order.
func resolvedTargets(load custom.JSON) ([]string, bool) {
	object, ok := load.Data.(map[string]any)
	if !ok {
		return nil, false
	}
	value, exists := object["Minions"]
	if !exists {
		value = object["minions"]
	}
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	targets := make([]string, 0, len(list))
	for _, value := range list {
		id, ok := value.(string)
		if !ok || id == "" {
			return nil, false
		}
		targets = append(targets, id)
	}
	slices.Sort(targets)
	return slices.Compact(targets), true
}
