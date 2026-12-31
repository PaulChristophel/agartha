package schedules

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/webhooks"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// WebhookPath is where Git servers send webhooks. The ID of the webhook follows.
	WebhookPath = "/hooks/"
	// maxWebhookSize is enough for pushes with thousands of commits.
	maxWebhookSize = 5 << 20
)

// Received tells the Git server what became of a webhook.
type Received struct {
	Status  string `json:"status" enums:"started,queued,skipped,ignored"`
	Message string `json:"message"`
}

// AddWebhookRoute registers the address for Git servers. It needs no session: the sender proves
// that it knows the secret of the webhook.
func AddWebhookRoute(rg *gin.RouterGroup, database *gorm.DB, service *runs.Service, key []byte) {
	h := handler{database: database, service: service, key: key}
	rg.POST(WebhookPath+":id", h.receive)
}

// receive starts a job after a push or a new tag.
//
//	@Summary		Receive a webhook of a Git server.
//	@Description	Starts the job of a schedule after a push or a new tag. GitHub, Gitea and Forgejo sign the request with the secret (X-Hub-Signature-256); GitLab sends the secret (X-Gitlab-Token). Events that don't match are accepted and ignored.
//	@Tags			Schedules
//	@Accept			json
//	@Produce		json
//	@Param			id	path		string	true	"ID of the webhook"
//	@Success		200	{object}	Received
//	@Success		202	{object}	Received
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Router			/hooks/{id} [post]
func (h handler) receive(c *gin.Context) {
	var schedule model.JobSchedule
	err := h.database.WithContext(c.Request.Context()).Preload("Job").
		Where("webhook_id = ?", c.Param("id")).First(&schedule).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, "load", err)
		return
	}
	known := err == nil && schedule.Webhook != nil && schedule.WebhookID != nil
	var body []byte
	if known {
		if body, err = io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookSize)); err != nil {
			httputil.NewError(c, http.StatusBadRequest, "The webhook is larger than 5 MB or incomplete.")
			return
		}
	}
	if !known || !webhooks.Verify(c.Request.Header, body, webhooks.Secret(h.key, *schedule.WebhookID)) {
		// This doesn't tell whether the address or the secret is wrong.
		logger.GetLogger().Warn("Refused a webhook", zap.Bool("known", known), zap.Uint("schedule", schedule.ID), zap.String("client_ip", c.ClientIP()))
		httputil.NewError(c, http.StatusUnauthorized, "The address or the secret of the webhook is wrong.")
		return
	}
	event, values, err := webhooks.Parse(c.Request.Header, body)
	switch {
	case err != nil:
		message := err.Error()
		httputil.NewError(c, http.StatusBadRequest, strings.ToUpper(message[:1])+message[1:]+".")
		return
	case !webhooks.Matches(*schedule.Webhook, event, values):
		c.JSON(http.StatusOK, Received{"ignored", "This event doesn't start the job."})
		return
	case !schedule.Enabled:
		c.JSON(http.StatusOK, Received{"ignored", "The schedule is paused."})
		return
	}
	run, err := h.service.Trigger(c.Request.Context(), schedule, values)
	switch {
	case err != nil:
		fail(c, "run", err)
	case run.State == model.RunMissed:
		c.JSON(http.StatusOK, Received{"skipped", run.Message})
	case run.State == model.RunQueued:
		c.JSON(http.StatusAccepted, Received{"queued", run.Message})
	default:
		c.JSON(http.StatusAccepted, Received{"started", "The job starts."})
	}
}
