// Package schedules lets users run their saved jobs at set times.
package schedules

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	runsapi "github.com/PaulChristophel/agartha/server/api/v1/runs"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/survey"
	"github.com/PaulChristophel/agartha/server/webhooks"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	maxBodySize  = 64 << 10
	maxTimeLimit = 7 * 24 * 60
)

// Schedule is a schedule as the API returns it.
type Schedule struct {
	ID      uint   `json:"id"`
	JobID   uint   `json:"job_id"`
	JobName string `json:"job_name"`
	Owner   string `json:"owner"`
	// Own tells that the schedule belongs to the caller. Superusers can only pause or delete others.
	Own       bool       `json:"own"`
	Cron      string     `json:"cron" example:"0 3 * * 1-5"`
	RunAt     *time.Time `json:"run_at"`
	TimeZone  string     `json:"time_zone" example:"Europe/Berlin"`
	Enabled   bool       `json:"enabled"`
	NextRun   *time.Time `json:"next_run"`
	TimeLimit int        `json:"time_limit" example:"60"`
	Notify    string     `json:"notify" enums:"never,failure,always"`
	Channels  []string   `json:"channels"`
	// Answers answer the survey of the job.
	Answers map[string]any `json:"answers" swaggertype:"object"`
	// LastRun is empty if the schedule has never run.
	LastRun *runsapi.Run `json:"last_run"`
	// Webhook is set if a Git server starts the job.
	Webhook *Webhook `json:"webhook"`
	// Report is set if the commits of the webhook get marked with the results.
	Report *model.GitReport `json:"report"`
}

// Input is what a client sends to create or replace a schedule.
type Input struct {
	JobID uint `json:"job_id"`
	// Cron has the fields minute, hour, day of the month, month and weekday.
	Cron string `json:"cron" example:"0 3 * * 1-5"`
	// RunAt replaces the cron expression for a job that runs once.
	RunAt    *time.Time `json:"run_at"`
	TimeZone string     `json:"time_zone" example:"Europe/Berlin"`
	Enabled  bool       `json:"enabled"`
	// TimeLimit is how many minutes a run may take before it counts as failed.
	TimeLimit int      `json:"time_limit" example:"60"`
	Notify    string   `json:"notify" enums:"never,failure,always"`
	Channels  []string `json:"channels"`
	// Webhook replaces the times. It starts the job when a Git server tells about a push or tag.
	Webhook *model.Webhook `json:"webhook"`
	// Report marks the commits of the webhook with the results, on the Git server.
	Report *model.GitReport `json:"report"`
	// NewSecret gives an existing webhook another address and secret. The old ones stop working.
	NewSecret bool `json:"new_secret"`
	// Answers answer the survey of the job. Unanswered questions get their defaults at each run. With
	// a webhook, commit, branch, tag and repository in double braces stand for what it told.
	Answers map[string]any `json:"answers" swaggertype:"object"`
}

// Webhook tells where a Git server sends its webhooks.
type Webhook struct {
	model.Webhook
	Path string `json:"path" example:"/hooks/0123456789abcdef0123456789abcdef"`
	// Secret is only there right after it was made.
	Secret string `json:"secret,omitempty"`
}

// Switch turns a schedule on or off.
type Switch struct {
	Enabled bool `json:"enabled"`
}

// Test names the channel to try.
type Test struct {
	Channel string `json:"channel"`
}

type handler struct {
	// key is what the secrets of webhooks are made from.
	key      []byte
	database *gorm.DB
	service  *runs.Service
	notifier *notify.Notifier
}

// AddRoutes registers the schedules with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, service *runs.Service, notifier *notify.Notifier, key []byte) {
	h := handler{key: key, database: database, service: service, notifier: notifier}
	rg.GET("/schedules", h.list)
	rg.GET("/schedules/:id", h.get)
	rg.POST("/schedules", h.create)
	rg.PUT("/schedules/:id", h.update)
	rg.PUT("/schedules/:id/enabled", h.enable)
	rg.DELETE("/schedules/:id", h.remove)
	rg.POST("/schedules/:id/run", h.run)
	rg.GET("/notifications/channels", h.channels)
	rg.POST("/notifications/test", h.test)
	rg.POST("/schedules/report/check", h.checkReport)
}

// list retrieves the schedules.
//
//	@Summary		List schedules.
//	@Description	Returns the caller's schedules with their latest runs. Superusers see those of all users.
//	@Tags			Schedules
//	@Produce		json
//	@Success		200	{array}		Schedule
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	database := h.database.WithContext(c.Request.Context())
	query := database.Preload("User").Preload("Job").Order("next_run NULLS LAST, id")
	if !user.IsSuperuser {
		query = query.Where("user_id = ?", user.ID)
	}
	var stored []model.JobSchedule
	if err := query.Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	ids := make([]uint, len(stored))
	for i, schedule := range stored {
		ids[i] = schedule.ID
	}
	latest := map[uint]model.JobRun{}
	if len(ids) > 0 {
		var found []model.JobRun
		err := database.Where("id IN (SELECT max(id) FROM job_runs WHERE schedule_id IN ? GROUP BY schedule_id)", ids).Find(&found).Error
		if err != nil {
			fail(c, "list", err)
			return
		}
		for _, run := range found {
			latest[*run.ScheduleID] = run
		}
	}
	schedules := make([]Schedule, len(stored))
	for i, schedule := range stored {
		schedules[i] = toSchedule(schedule, user)
		if run, ok := latest[schedule.ID]; ok {
			last := runsapi.ToRun(run)
			schedules[i].LastRun = &last
		}
	}
	c.JSON(http.StatusOK, schedules)
}

// get retrieves one schedule.
//
//	@Summary		Get a schedule.
//	@Description	Returns one of the caller's schedules with its latest run. Superusers can get those of all users.
//	@Tags			Schedules
//	@Produce		json
//	@Param			id	path		int	true	"Schedule ID"
//	@Success		200	{object}	Schedule
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules/{id} [get]
//	@Security		Bearer
func (h handler) get(c *gin.Context) {
	user, schedule, ok := h.find(c)
	if !ok {
		return
	}
	var runs []model.JobRun
	err := h.database.WithContext(c.Request.Context()).Where("schedule_id = ?", schedule.ID).Order("id DESC").Limit(1).Find(&runs).Error
	if err != nil {
		fail(c, "load", err)
		return
	}
	shown := toSchedule(schedule, user)
	if len(runs) > 0 {
		last := runsapi.ToRun(runs[0])
		shown.LastRun = &last
	}
	c.JSON(http.StatusOK, shown)
}

// create adds a schedule.
//
//	@Summary		Schedule a saved job.
//	@Description	Runs one of the caller's own saved jobs at set times, with the Salt permissions that the caller has at that time.
//	@Tags			Schedules
//	@Accept			json
//	@Produce		json
//	@Param			schedule	body		Input	true	"Schedule"
//	@Success		201			{object}	Schedule
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	schedule := model.JobSchedule{UserID: user.ID, User: user}
	if !h.bind(c, user, &schedule) {
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Omit("User", "Job").Create(&schedule).Error; err != nil {
		fail(c, "create", err)
		return
	}
	c.JSON(http.StatusCreated, h.withSecret(toSchedule(schedule, user), schedule, nil))
}

// update replaces a schedule.
//
//	@Summary		Replace a schedule.
//	@Description	Only the owner can change a schedule.
//	@Tags			Schedules
//	@Accept			json
//	@Produce		json
//	@Param			id			path		int		true	"Schedule ID"
//	@Param			schedule	body		Input	true	"New contents"
//	@Success		200			{object}	Schedule
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		404			{object}	httputil.HTTPError404
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, schedule, ok := h.findOwn(c)
	before := schedule.WebhookID
	if !ok || !h.bind(c, user, &schedule) {
		return
	}
	err := h.database.WithContext(c.Request.Context()).Model(&schedule).
		Select("JobID", "Cron", "RunAt", "TimeZone", "Enabled", "NextRun", "TimeLimit", "Notify", "Channels", "Answers", "Webhook", "WebhookID", "Report", "UpdatedAt").
		Updates(&schedule).Error
	if err != nil {
		fail(c, "update", err)
		return
	}
	c.JSON(http.StatusOK, h.withSecret(toSchedule(schedule, user), schedule, before))
}

// enable pauses or resumes a schedule.
//
//	@Summary		Pause or resume a schedule.
//	@Description	Superusers can also pause the schedules of other users, but not resume them.
//	@Tags			Schedules
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int		true	"Schedule ID"
//	@Param			switch	body		Switch	true	"Whether the schedule runs"
//	@Success		200		{object}	Schedule
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules/{id}/enabled [put]
//	@Security		Bearer
func (h handler) enable(c *gin.Context) {
	user, schedule, ok := h.find(c)
	if !ok {
		return
	}
	var input Switch
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The request is not valid JSON.")
		return
	}
	if input.Enabled && schedule.UserID != user.ID {
		httputil.NewError(c, http.StatusForbidden, "Only the owner can resume this schedule.")
		return
	}
	if input.Enabled {
		audit.From(c).Describe("Resume %s", schedule.Job.Name)
	} else {
		audit.From(c).Describe("Pause %s", schedule.Job.Name)
	}
	schedule.Enabled = input.Enabled
	if message := plan(&schedule); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return
	}
	err := h.database.WithContext(c.Request.Context()).Model(&schedule).Select("Enabled", "NextRun", "UpdatedAt").Updates(&schedule).Error
	if err != nil {
		fail(c, "update", err)
		return
	}
	c.JSON(http.StatusOK, toSchedule(schedule, user))
}

// remove deletes a schedule.
//
//	@Summary		Delete a schedule.
//	@Description	Superusers can also delete the schedules of other users. Jobs that already run go on.
//	@Tags			Schedules
//	@Param			id	path	int	true	"Schedule ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	_, schedule, ok := h.find(c)
	if !ok {
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Delete(&model.JobSchedule{}, schedule.ID).Error; err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// run starts the job of a schedule right away.
//
//	@Summary		Run a schedule now.
//	@Description	Starts the job in the same way as when its time comes, and tells the same channels about the result.
//	@Tags			Schedules
//	@Produce		json
//	@Param			id	path		int	true	"Schedule ID"
//	@Success		202	{object}	runs.Run
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		409	{object}	httputil.HTTPError	"Another run of the job hasn't finished, and the job doesn't wait, or a change freeze refuses runs with API tokens"
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules/{id}/run [post]
//	@Security		Bearer
func (h handler) run(c *gin.Context) {
	_, schedule, ok := h.findOwn(c)
	if !ok {
		return
	}
	start := runs.ByHand
	if _, viaToken := middleware.APITokenName(c); viaToken {
		start = runs.ByToken
	}
	run, err := h.service.StartSchedule(c.Request.Context(), schedule, schedule.Job.Name, start)
	if frozen, ok := errors.AsType[*runs.FrozenError](err); ok {
		httputil.NewError(c, http.StatusConflict, frozen.Error())
		return
	}
	if errors.Is(err, runs.ErrBusy) {
		httputil.NewError(c, http.StatusConflict, "Another run of this job hasn't finished.")
		return
	}
	if err != nil {
		fail(c, "run", err)
		return
	}
	c.JSON(http.StatusAccepted, runsapi.ToRun(run))
}

// channels lists where notifications can go.
//
//	@Summary		List notification channels.
//	@Description	Returns the channels that the administrator configured, and "@me" for the email address of the caller's account.
//	@Tags			Schedules
//	@Produce		json
//	@Success		200	{array}		notify.Channel
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/notifications/channels [get]
//	@Security		Bearer
func (h handler) channels(c *gin.Context) {
	if user, ok := currentUser(c); ok {
		c.JSON(http.StatusOK, h.notifier.Channels(user.Email))
	}
}

// test sends a message to a channel.
//
//	@Summary		Test a notification channel.
//	@Description	Sends a short message through the channel.
//	@Tags			Schedules
//	@Accept			json
//	@Param			test	body	Test	true	"Channel to try"
//	@Success		204
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		502	{object}	httputil.HTTPError500
//	@Router			/api/v1/notifications/test [post]
//	@Security		Bearer
func (h handler) test(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var input Test
	if err := c.ShouldBindJSON(&input); err != nil || !h.notifier.Offers(user.Email, input.Channel) {
		httputil.NewError(c, http.StatusBadRequest, "The notification channel is not known.")
		return
	}
	audit.From(c).Describe("Test %s", input.Channel)
	message := notify.Message{
		Event: "test", Title: "Test message from Agartha", Path: "/schedules",
		Lines: []string{user.Username + " tested this notification channel. It works."},
	}
	if err := h.notifier.Send(c.Request.Context(), input.Channel, user.Email, message); err != nil {
		httputil.NewError(c, http.StatusBadGateway, "The message couldn't be sent: "+err.Error()+".")
		return
	}
	c.Status(http.StatusNoContent)
}

// find loads the requested schedule. One that the caller can't see looks like a missing one.
func (h handler) find(c *gin.Context) (model.AuthUser, model.JobSchedule, bool) {
	var schedule model.JobSchedule
	user, ok := currentUser(c)
	if !ok {
		return user, schedule, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		query := h.database.WithContext(c.Request.Context()).Preload("User").Preload("Job")
		if !user.IsSuperuser {
			query = query.Where("user_id = ?", user.ID)
		}
		err = query.First(&schedule, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Schedule not found.")
		return user, schedule, false
	}
	if err != nil {
		fail(c, "load", err)
		return user, schedule, false
	}
	audit.From(c).Describe("%s", schedule.Job.Name)
	return user, schedule, true
}

func (h handler) findOwn(c *gin.Context) (model.AuthUser, model.JobSchedule, bool) {
	user, schedule, ok := h.find(c)
	if ok && schedule.UserID != user.ID {
		httputil.NewError(c, http.StatusForbidden, "Only the owner can do this with the schedule.")
		return user, schedule, false
	}
	return user, schedule, ok
}

// bind reads a schedule from the request into the stored one.
func (h handler) bind(c *gin.Context, user model.AuthUser, schedule *model.JobSchedule) bool {
	var input Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The schedule is not valid JSON or is too large.")
		return false
	}
	message := ""
	switch {
	case input.Webhook != nil && (input.Cron != "" || input.RunAt != nil):
		message = "A schedule with a webhook has no times."
	case input.Webhook != nil && webhooks.Validate(*input.Webhook) != "":
		message = webhooks.Validate(*input.Webhook)
	case input.Webhook == nil && input.Report != nil:
		message = "Only a schedule with a webhook can report to Git."
	case input.Webhook == nil && (input.Cron == "") == (input.RunAt == nil):
		message = "Either a cron expression, a time or a webhook is required."
	case len(input.Cron) > 255 || len(input.TimeZone) > 64:
		message = "The cron expression or the time zone is too long."
	case input.TimeLimit < 1 || input.TimeLimit > maxTimeLimit:
		message = "The time limit must be between 1 minute and 7 days."
	default:
		message = h.notifier.Check(user.Email, input.Notify, input.Channels, schedule.Channels)
	}
	if message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return false
	}
	if input.Report != nil {
		problem, err := h.validateReport(c.Request.Context(), user, input.Report)
		if err != nil {
			fail(c, "check the report of", err)
			return false
		}
		if problem != "" {
			httputil.NewError(c, http.StatusBadRequest, problem)
			return false
		}
	}
	var job model.JobTemplate
	err := h.database.WithContext(c.Request.Context()).Where("user_id = ?", user.ID).First(&job, input.JobID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || input.JobID == 0 {
		// Others could change their job, and would so get the rights of this user.
		httputil.NewError(c, http.StatusBadRequest, "Only your own saved jobs can be scheduled. Save a copy of a shared one first.")
		return false
	}
	if err != nil {
		fail(c, "load the job of", err)
		return false
	}
	// The run checks all this again, because the job can change later.
	problem := runs.Unattended.CheckJob(user, job)
	if problem == "" && job.Playbook != nil {
		problem, err = runs.Unattended.CheckPlaybook(c.Request.Context(), h.database, user, *job.Playbook)
	}
	if err != nil {
		fail(c, "load the playbook of", err)
		return false
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return false
	}
	if problem, err := runs.CheckTarget(c.Request.Context(), h.database, user, job.Job, job.Playbook, runs.Unattended); err != nil || problem != "" {
		if err != nil {
			fail(c, "load the inventory of", err)
		} else {
			httputil.NewError(c, http.StatusBadRequest, problem)
		}
		return false
	}
	tried := input.Answers
	if input.Webhook != nil {
		// The values look like those that a webhook will bring.
		tried = runs.Answers(input.Answers, map[string]string{
			"commit": strings.Repeat("0", 40), "branch": "main", "tag": "v1.0.0", "repository": "team/project",
		})
	}
	if len(job.Steps) > 0 {
		// The run checks this again, because the jobs can change later.
		_, problem, err := runs.PrepareRollout(c.Request.Context(), h.database, user, job, tried, runs.Unattended)
		if err != nil {
			fail(c, "check the rollout of", err)
			return false
		}
		if problem != "" {
			httputil.NewError(c, http.StatusBadRequest, "The rollout can't run: "+problem)
			return false
		}
	}
	if _, problem := survey.Resolve(job.Survey, tried); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, "The survey of the job: "+problem)
		return false
	}
	audit.From(c).Describe("%s", job.Name)
	if input.Answers == nil {
		input.Answers = map[string]any{}
	}
	schedule.Answers = input.Answers
	if input.Channels == nil {
		input.Channels = []string{}
	}
	schedule.JobID, schedule.Job = job.ID, job
	schedule.Webhook, schedule.Report = input.Webhook, input.Report
	if input.Webhook == nil {
		schedule.WebhookID = nil
	} else if schedule.WebhookID == nil || input.NewSecret {
		id, err := webhooks.NewID()
		if err != nil {
			fail(c, "create the webhook of", err)
			return false
		}
		schedule.WebhookID = &id
	}
	schedule.Cron, schedule.RunAt, schedule.TimeZone = input.Cron, input.RunAt, input.TimeZone
	schedule.Enabled, schedule.TimeLimit = input.Enabled, input.TimeLimit
	schedule.Notify, schedule.Channels = input.Notify, input.Channels
	if message := plan(schedule); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return false
	}
	return true
}

// plan sets when the schedule runs next. It returns what is wrong, or an empty text.
func plan(schedule *model.JobSchedule) string {
	now := time.Now()
	next := schedule.RunAt
	if schedule.Cron != "" {
		due, err := runs.Next(schedule.Cron, schedule.TimeZone, now)
		if err != nil {
			return "There is no next run: " + err.Error() + "."
		}
		next = &due
	} else if schedule.Webhook == nil && schedule.Enabled && !next.After(now) {
		return "The time to run is in the past."
	}
	schedule.NextRun = nil
	if schedule.Enabled && schedule.Webhook == nil {
		schedule.NextRun = next
	}
	return ""
}

func toSchedule(schedule model.JobSchedule, user model.AuthUser) Schedule {
	shown := Schedule{
		ID: schedule.ID, JobID: schedule.JobID, JobName: schedule.Job.Name,
		Owner: schedule.User.Username, Own: schedule.UserID == user.ID,
		Cron: schedule.Cron, RunAt: schedule.RunAt, TimeZone: schedule.TimeZone,
		Enabled: schedule.Enabled, NextRun: schedule.NextRun, TimeLimit: schedule.TimeLimit,
		Notify: schedule.Notify, Channels: schedule.Channels, Answers: schedule.Answers, Report: schedule.Report,
	}
	if schedule.Webhook != nil && schedule.WebhookID != nil {
		shown.Webhook = &Webhook{Webhook: *schedule.Webhook, Path: WebhookPath + *schedule.WebhookID}
	}
	if shown.Answers == nil {
		shown.Answers = map[string]any{}
	}
	if shown.Channels == nil {
		shown.Channels = []string{}
	}
	return shown
}

// withSecret adds the secret if the webhook is a new one.
func (h handler) withSecret(shown Schedule, schedule model.JobSchedule, before *string) Schedule {
	if id := schedule.WebhookID; shown.Webhook != nil && (before == nil || *before != *id) {
		shown.Webhook.Secret = webhooks.Secret(h.key, *id)
	}
	return shown
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" schedules", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" schedules.")
}
