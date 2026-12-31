package runs

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"

	"github.com/PaulChristophel/agartha/server/livestream"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// stream sends a run whenever it changes.
//
//	@Summary		Follow a run.
//	@Description	Sends the run as it is, and again whenever it changes, as server-sent events. Each message is called "run" and holds what getting the run returns. The stream ends once the run ended, or after 10 minutes. Browsers connect again by themselves unless the page closes the stream, which it should do when finished_at is set.
//	@Tags			Runs
//	@Produce		text/event-stream
//	@Param			id	path		int	true	"Run ID"
//	@Success		200	{object}	Run
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/{id}/stream [get]
//	@Security		Bearer
func (h handler) stream(c *gin.Context) {
	user, run, ok := h.find(c, model.RoleUse, model.RoleEdit)
	if !ok {
		return
	}
	shown, err := h.whole(c, user, run)
	if err != nil {
		fail(c, "load", err)
		return
	}
	out, err := livestream.Open(c)
	if err != nil || out.Send("run", 0, shown) != nil {
		return
	}
	sent, _ := json.Marshal(shown)

	ctx := c.Request.Context()
	end := time.NewTimer(livestream.Longest)
	defer end.Stop()
	beat := time.NewTicker(livestream.Beat)
	defer beat.Stop()
	again := time.NewTicker(lookAgain)
	defer again.Stop()
	for shown.FinishedAt == nil {
		select {
		case <-ctx.Done():
			return
		case <-h.service.Stopping():
			return
		case <-end.C:
			return
		case <-beat.C:
			if out.Beat(0) != nil {
				return
			}
			continue
		case <-again.C:
		}
		var current model.JobRun
		err := h.database.WithContext(ctx).Preload("User").First(&current, run.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return
		}
		if err != nil {
			// The database can be briefly unavailable.
			continue
		}
		latest, err := h.whole(c, user, current)
		if err != nil {
			continue
		}
		shown = latest
		now, _ := json.Marshal(shown)
		if bytes.Equal(now, sent) {
			continue
		}
		if out.Send("run", 0, shown) != nil {
			return
		}
		sent = now
	}
}
