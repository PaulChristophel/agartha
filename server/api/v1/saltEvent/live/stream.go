package live

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/livestream"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// maxMissed limits how many events a client gets that it missed while it connected again.
const maxMissed = 500

type handler struct {
	feed     *feed
	stopping <-chan struct{}
}

// AddRoutes registers the stream. It ends when stopping is closed.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, table string, stopping <-chan struct{}, log *zap.Logger) {
	h := handler{
		feed:     &feed{database: database, table: table, every: time.Second, log: log, listeners: map[*listener]struct{}{}},
		stopping: stopping,
	}
	rg.GET("/salt_event/stream", h.stream)
}

// stream sends events as they arrive.
//
//	@Summary		Follow Salt's events.
//	@Description	Sends new events as they arrive, as server-sent events. Each message is called "events" and holds those that arrived together, without their data, which the event itself has. skipped is true if there were too many to send all. The stream ends after 10 minutes. Browsers then connect again by themselves and name the last event they got in Last-Event-ID, so that the server can send up to 500 that they missed.
//	@Tags			SaltEvent
//	@Produce		text/event-stream
//	@Param			tag				query		string	false	"Only events with this tag (Supports wildcards * and ? for single char matches.)"
//	@Param			master_id		query		string	false	"Only events of this master (Supports wildcards * and ? for single char matches.)"
//	@Param			Last-Event-ID	header		int		false	"ID of the last event that the client got"
//	@Success		200				{object}	Batch
//	@Failure		401				{object}	httputil.HTTPError401
//	@Failure		403				{object}	httputil.HTTPError403
//	@Failure		500				{object}	httputil.HTTPError500
//	@Failure		503				{object}	httputil.HTTPError
//	@Router			/api/v1/salt_event/stream [get]
//	@Security		Bearer
func (h handler) stream(c *gin.Context) {
	tag, master := glob(c.Query("tag")), glob(c.Query("master_id"))
	wants := func(event Event) bool { return tag(event.Tag) && master(event.MasterID) }
	joined, err := h.feed.join(wants)
	if err != nil {
		httputil.NewError(c, http.StatusServiceUnavailable, "Too many live streams are open. Try again later.")
		return
	}
	defer h.feed.leave(joined)

	ctx := c.Request.Context()
	var missed Batch
	if last, err := strconv.ParseInt(c.GetHeader("Last-Event-ID"), 10, 64); err == nil && last > 0 {
		if missed, err = h.missed(c, last, wants); err != nil {
			if ctx.Err() == nil {
				h.feed.log.Error("Failed to read missed Salt events", zap.Error(err))
				httputil.NewError(c, http.StatusInternalServerError, "Failed to retrieve salt events.")
			}
			return
		}
	}
	out, err := livestream.Open(c)
	if err != nil {
		return
	}
	if len(missed.Events) > 0 || missed.Skipped {
		if send(out, missed) != nil {
			return
		}
	}
	end := time.NewTimer(livestream.Longest)
	defer end.Stop()
	beat := time.NewTicker(livestream.Beat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.stopping:
			return
		case <-end.C:
			return
		case <-beat.C:
			err = out.Beat(h.feed.upTo(joined))
		case batch := <-joined.batches:
			err = send(out, batch)
		}
		if err != nil {
			return
		}
	}
}

func (h handler) missed(c *gin.Context, last int64, wants func(Event) bool) (Batch, error) {
	var found []Event
	err := h.feed.database.WithContext(c.Request.Context()).Table(h.feed.table).Select("id, tag, master_id, alter_time").
		Where("id > ?", last).Order("id DESC").Limit(maxMissed).Find(&found).Error
	batch := Batch{Events: []Event{}, Skipped: len(found) == maxMissed, last: last}
	if len(found) > 0 {
		batch.last = found[0].ID
	}
	for _, f := range slices.Backward(found) {
		if wants(f) {
			batch.Events = append(batch.Events, f)
		}
	}
	return batch, err
}

func send(out livestream.Stream, batch Batch) error {
	return out.Send("events", batch.last, batch)
}

// glob returns what tells whether a text matches a pattern with * and ?. An empty one matches all.
func glob(pattern string) func(string) bool {
	if pattern == "" {
		return func(string) bool { return true }
	}
	quoted := strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(pattern))
	return regexp.MustCompile("(?s)^" + quoted + "$").MatchString
}
