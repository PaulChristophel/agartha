package jobs

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// maxCounted is the largest page of the job list.
const maxCounted = 200

// Counts tells how a job went.
type Counts struct {
	Successful int `json:"successful"`
	Failed     int `json:"failed"`
	// Pending counts targeted minions without a return. It is null if the targets aren't known.
	Pending *int `json:"pending"`
}

// getCounts counts the returns of several jobs.
//
// @Summary Count the returns of several jobs.
// @Description Returns the counts of up to 200 jobs by job ID, only of minions that the user can read. Jobs that aren't stored are left out. pending is null if it isn't known which minions a job was sent to, and does not imply that they are still running.
// @Tags Jobs
// @Produce json
// @Param jid query string true "Job IDs, separated by commas"
// @Success 200 {object} map[string]Counts
// @Failure 400 {object} httputil.HTTPError400
// @Failure 401 {object} httputil.HTTPError401
// @Failure 403 {object} httputil.HTTPError403
// @Failure 500 {object} httputil.HTTPError500
// @Router /api/v1/jobs/counts [get]
// @Security Bearer
func (h handler) getCounts(c *gin.Context) {
	ids := strings.FieldsFunc(c.Query("jid"), func(r rune) bool { return r == ',' })
	if len(ids) == 0 || len(ids) > maxCounted {
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("jid must have 1 to %d job IDs.", maxCounted))
		return
	}
	counts, err := h.countReturns(h.database.WithContext(c.Request.Context()), saltaccess.From(c), ids)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, counts)
}

func (h handler) countReturns(database *gorm.DB, scope saltaccess.Scope, ids []string) (map[string]Counts, error) {
	// Only the minions are needed, whereas the arguments of a job can be large.
	columns := "jid, load"
	eventColumns := "tag, data"
	if h.tables.UseJSONB {
		columns = `jid, jsonb_strip_nulls(jsonb_build_object('Minions', load->'Minions', 'minions', load->'minions')) AS load`
		eventColumns = `tag, jsonb_strip_nulls(jsonb_build_object('minions', data->'minions')) AS data`
	}
	var jobs []model.JID
	if err := database.Table(h.tables.JIDs).Scopes(scope.Jobs(h.tables.SaltReturns, h.tables.UseJSONB)).
		Select(columns).Where("jid IN ?", ids).Find(&jobs).Error; err != nil {
		return nil, err
	}
	counts := make(map[string]Counts, len(jobs))
	if len(jobs) == 0 {
		return counts, nil
	}

	targeted := make(map[string]int, len(jobs))
	var tags []string
	for _, job := range jobs {
		counts[job.JID] = Counts{}
		scope.HideMinions(job.Load.Data)
		if targets, known := resolvedTargets(job.Load); known {
			targeted[job.JID] = len(targets)
		} else {
			tags = append(tags, "salt/job/"+job.JID+"/new")
		}
	}
	// Many returners don't store the minions with the job.
	if len(tags) > 0 {
		var events []model.SaltEvent
		if err := database.Table(h.tables.SaltEvents).Select(eventColumns).Where("tag IN ?", tags).Find(&events).Error; err != nil {
			return nil, err
		}
		for _, event := range events {
			scope.HideMinions(event.Data.Data)
			if targets, known := resolvedTargets(event.Data); known {
				targeted[strings.Split(event.Tag, "/")[2]] = len(targets)
			}
		}
	}

	var rows []struct {
		JID        string `gorm:"column:jid"`
		Successful int
		Returned   int
	}
	if err := database.Table(h.tables.SaltReturns).Scopes(scope.Returns("id")).
		Select("jid, COUNT(*) FILTER (WHERE "+model.Succeeded+") AS successful, COUNT(*) AS returned").
		Where("jid IN ?", ids).Group("jid").Scan(&rows).Error; err != nil {
		return nil, err
	}
	returned := make(map[string]int, len(rows))
	for _, row := range rows {
		if _, visible := counts[row.JID]; visible {
			counts[row.JID] = Counts{Successful: row.Successful, Failed: row.Returned - row.Successful}
			returned[row.JID] = row.Returned
		}
	}
	for jid, count := range targeted {
		job := counts[jid]
		job.Pending = new(max(0, count-returned[jid]))
		counts[jid] = job
	}
	return counts, nil
}
