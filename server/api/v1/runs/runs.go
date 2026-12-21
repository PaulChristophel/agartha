// Package runs lets users start playbooks and see the jobs that Agartha started for them.
package runs

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/api/validate"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/survey"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	maxBodySize = 1 << 20
	maxListed   = 50
)

// Run is a job that Agartha started.
type Run struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	ScheduleID *uint  `json:"schedule_id"`
	State      string `json:"state" enums:"starting,running,succeeded,failed,missed"`
	// JID is empty until Salt started the job.
	JID      string `json:"jid"`
	OnMaster bool   `json:"on_master"`
	// Playbook is what ran, if the job was a playbook, with the survey answered.
	Playbook          *model.PlaybookJob `json:"playbook"`
	Minions           []string           `json:"minions"`
	Problems          []model.RunProblem `json:"problems"`
	Message           string             `json:"message"`
	NotificationError string             `json:"notification_error"`
	// Steps are set for a rollout. They have a run once they started.
	Steps []Step `json:"steps"`
	// WaitingSince is set while a rollout needs an approval to go on.
	WaitingSince *time.Time       `json:"waiting_since"`
	Approvals    []model.Approval `json:"approvals"`
	// Trigger is what a webhook told, if one started the run: commit, repository, and branch or tag.
	Trigger    map[string]string `json:"trigger"`
	CreatedAt  time.Time         `json:"created_at"`
	FinishedAt *time.Time        `json:"finished_at"`
}

// Step is a step of a rollout.
type Step struct {
	model.RunStep
	Run *Run `json:"run"`
}

// Input is what to run: a saved job with the answers to its survey, or a playbook with its options.
type Input struct {
	SavedJobID uint               `json:"saved_job_id"`
	Answers    map[string]any     `json:"answers" swaggertype:"object"`
	Name       string             `json:"name"`
	Playbook   *model.PlaybookJob `json:"playbook"`

	command model.JobCommand
}

// Approval names the step that may start.
type Approval struct {
	// Step is counted from 0.
	Step int `json:"step" example:"1"`
}

// Stopped tells whether there was something to stop.
type Stopped struct {
	Stopping bool `json:"stopping"`
}

type handler struct {
	database *gorm.DB
	service  *runs.Service
}

// AddRoutes registers the runs with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, service *runs.Service) {
	h := handler{database: database, service: service}
	rg.GET("/runs", h.list)
	rg.POST("/runs", h.create)
	rg.GET("/runs/:id", h.detail)
	rg.POST("/runs/:id/stop", h.stopRollout)
	rg.POST("/runs/:id/approve", h.approve)
	rg.POST("/runs/master/:run/stop", h.stop)
}

// list retrieves the latest runs.
//
//	@Summary		List runs.
//	@Description	Returns the latest 50 jobs that Agartha started for the caller. Superusers see the runs of any schedule or job.
//	@Tags			Runs
//	@Produce		json
//	@Param			schedule_id		query		int		false	"Only the runs of this schedule"
//	@Param			saved_job_id	query		int		false	"Only the runs of this rollout"
//	@Param			jid				query		string	false	"Only the run of this Salt job"
//	@Success		200				{array}		Run
//	@Failure		400				{object}	httputil.HTTPError400
//	@Failure		401				{object}	httputil.HTTPError401
//	@Failure		403				{object}	httputil.HTTPError403
//	@Failure		500				{object}	httputil.HTTPError500
//	@Router			/api/v1/runs [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	query := h.database.WithContext(c.Request.Context()).Order("id DESC").Limit(maxListed)
	schedule := c.Query("schedule_id")
	if schedule != "" {
		id, err := strconv.ParseUint(schedule, 10, 63)
		if err != nil {
			httputil.NewError(c, http.StatusBadRequest, "The schedule is not valid.")
			return
		}
		query = query.Where("schedule_id = ?", id)
	}
	job := c.Query("saved_job_id")
	if job != "" {
		id, err := strconv.ParseUint(job, 10, 63)
		if err != nil {
			httputil.NewError(c, http.StatusBadRequest, "The saved job is not valid.")
			return
		}
		query = query.Where("saved_job_id = ?", id)
	}
	jid := c.Query("jid")
	if jid != "" {
		query = query.Where("jid = ?", jid)
	} else {
		// The steps of a rollout show with it.
		query = query.Where("parent_id IS NULL")
	}
	if (schedule == "" && jid == "") || !user.IsSuperuser {
		query = query.Where("user_id = ?", user.ID)
	}
	var stored []model.JobRun
	if err := query.Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	listed := make([]Run, len(stored))
	for i, run := range stored {
		listed[i] = ToRun(run)
	}
	c.JSON(http.StatusOK, listed)
}

// detail retrieves a run.
//
//	@Summary		Get a run.
//	@Description	Returns the state of a job that Agartha started. It has a job ID as soon as Salt started the job. A rollout has the runs of its steps instead.
//	@Tags			Runs
//	@Produce		json
//	@Param			id	path		int	true	"Run ID"
//	@Success		200	{object}	Run
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/{id} [get]
//	@Security		Bearer
func (h handler) detail(c *gin.Context) {
	_, run, ok := h.find(c)
	if !ok {
		return
	}
	shown := ToRun(run)
	if len(run.Steps) > 0 {
		var steps []model.JobRun
		if err := h.database.WithContext(c.Request.Context()).Where("parent_id = ?", run.ID).Order("step").Find(&steps).Error; err != nil {
			fail(c, "load", err)
			return
		}
		for _, step := range steps {
			if step.Step < len(shown.Steps) {
				started := ToRun(step)
				shown.Steps[step.Step].Run = &started
			}
		}
	}
	c.JSON(http.StatusOK, shown)
}

// stopRollout ends a rollout before its next step.
//
//	@Summary		Stop a rollout.
//	@Description	Keeps the remaining steps of a rollout from starting. A step that already runs goes on.
//	@Tags			Runs
//	@Produce		json
//	@Param			id	path		int	true	"Run ID"
//	@Success		200	{object}	Stopped
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/{id}/stop [post]
//	@Security		Bearer
func (h handler) stopRollout(c *gin.Context) {
	user, run, ok := h.find(c)
	if !ok {
		return
	}
	audit.From(c).Describe("%s", run.Name)
	if len(run.Steps) == 0 {
		httputil.NewError(c, http.StatusBadRequest, "Only rollouts can be stopped here.")
		return
	}
	c.JSON(http.StatusOK, Stopped{Stopping: h.service.StopRollout(run, user.Username)})
}

// approve lets a rollout go on.
//
//	@Summary		Approve a step of a rollout.
//	@Description	Lets a rollout start the step that waits for an approval. Whoever started the rollout can do that, and superusers.
//	@Tags			Runs
//	@Accept			json
//	@Param			id			path	int			true	"Run ID"
//	@Param			approval	body	Approval	true	"The step"
//	@Success		204
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		409	{object}	httputil.HTTPError
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/{id}/approve [post]
//	@Security		Bearer
func (h handler) approve(c *gin.Context) {
	user, run, ok := h.find(c)
	if !ok {
		return
	}
	var input Approval
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The approval is not valid JSON.")
		return
	}
	audit.From(c).Describe("%s, step %d", run.Name, input.Step+1)
	err := h.service.Approve(c.Request.Context(), run.ID, input.Step, user.Username)
	switch {
	case errors.Is(err, runs.ErrNotWaiting):
		httputil.NewError(c, http.StatusConflict, sentence(err))
	case err != nil:
		fail(c, "approve", err)
	default:
		c.Status(http.StatusNoContent)
	}
}

// find loads the requested run. Superusers find those of others too, as in the lists.
func (h handler) find(c *gin.Context) (model.AuthUser, model.JobRun, bool) {
	var run model.JobRun
	user, ok := currentUser(c)
	if !ok {
		return user, run, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		query := h.database.WithContext(c.Request.Context())
		if !user.IsSuperuser {
			query = query.Where("user_id = ?", user.ID)
		}
		err = query.First(&run, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Run not found.")
		return user, run, false
	}
	if err != nil {
		fail(c, "load", err)
		return user, run, false
	}
	return user, run, true
}

// create runs a saved job or a playbook.
//
//	@Summary		Run a saved job or a playbook.
//	@Description	Runs a saved job with the answers to its survey, or a playbook with its options. Playbooks are copied to the minions and start there, or run from the Salt master. It answers before the job starts, with a run to follow. Runs from the master need the permission to run any command on the master and on all minions. With an API token, Agartha signs in to Salt as the token's owner, and refuses saved jobs that someone other than their owner changed.
//	@Tags			Runs
//	@Accept			json
//	@Produce		json
//	@Param			run	body		Input	true	"What to run"
//	@Success		202	{object}	Run
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	// API tokens have no Salt session. The service signs in as their owner instead.
	token, start := "", runs.ByToken
	if _, viaToken := middleware.APITokenName(c); !viaToken {
		if token, ok = saltToken(c); !ok {
			return
		}
		start = runs.ByHand
	}
	var input Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The run is not valid JSON or is larger than 1 MB.")
		return
	}
	if input.SavedJobID != 0 {
		var job model.JobTemplate
		err := h.database.WithContext(c.Request.Context()).Where(teams.Visible(model.SharedJob, user.ID)).First(&job, input.SavedJobID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			httputil.NewError(c, http.StatusNotFound, "Saved job not found.")
			return
		}
		if err != nil {
			fail(c, "start", err)
			return
		}
		if problem := start.CheckJob(user, job); problem != "" {
			httputil.NewError(c, http.StatusForbidden, problem)
			return
		}
		if len(job.Steps) > 0 {
			h.startRollout(c, user, job, input.Answers, start)
			return
		}
		command, playbook, problem := survey.Apply(job, input.Answers)
		if problem != "" {
			httputil.NewError(c, http.StatusBadRequest, problem)
			return
		}
		input.Name, input.Playbook, input.command = job.Name, playbook, command
	} else if len(input.Answers) > 0 {
		httputil.NewError(c, http.StatusBadRequest, "Only saved jobs have surveys to answer.")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	command := input.command
	targeted := command.Client == "local" || command.Client == "ssh"
	message := ""
	switch {
	case input.Name == "" || utf8.RuneCountInString(input.Name) > 255:
		message = "A name with at most 255 characters is required."
	case input.Playbook != nil:
		message = runs.ValidatePlaybook(*input.Playbook)
	case input.SavedJobID == 0:
		message = "A playbook is required."
	case strings.TrimSpace(command.Fun) == "" || (targeted && strings.TrimSpace(command.Tgt) == ""):
		message = "The command needs a function and a target."
	}
	if message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return
	}
	if problem, err := runs.CheckCredentials(c.Request.Context(), h.database, user, input.Playbook); err != nil || problem != "" {
		if err != nil {
			httputil.NewError(c, http.StatusInternalServerError, "Failed to check the credentials.")
		} else {
			httputil.NewError(c, http.StatusBadRequest, "Credentials: "+problem)
		}
		return
	}
	if problem, err := runs.ResolveTarget(c.Request.Context(), h.database, user, &command, input.Playbook, start); err != nil || problem != "" {
		if err != nil {
			fail(c, "start", err)
		} else {
			httputil.NewError(c, http.StatusBadRequest, problem)
		}
		return
	}
	record := audit.From(c)
	job := runs.Job{Name: input.Name, Command: command, Playbook: input.Playbook}
	if input.Playbook != nil {
		record.Describe("%s", runs.Summary(input.Name, *input.Playbook))
	} else {
		record.SetAction("salt.run")
		record.Describe("%s: %s on %s", input.Name, command.Fun, command.Tgt)
	}
	master := saltaccess.From(c).MasterCommands
	if input.Playbook != nil && input.Playbook.Place == model.OnMaster && !master {
		httputil.NewError(c, http.StatusForbidden, sentence(runs.ErrMasterDenied))
		return
	}
	// The job adds its ID to this entry later.
	record.Save()
	run, err := h.service.Start(c.Request.Context(), user, job, token, master, record.ID())
	if err != nil {
		fail(c, "start", err)
		return
	}
	c.JSON(http.StatusAccepted, ToRun(run))
}

func (h handler) startRollout(c *gin.Context, user model.AuthUser, job model.JobTemplate, answers map[string]any, start runs.Start) {
	record := audit.From(c)
	record.SetAction("rollout.run")
	record.Describe("%s, %d steps", job.Name, len(job.Steps))
	steps, problem, err := runs.PrepareRollout(c.Request.Context(), h.database, user, job, answers, start)
	if err != nil {
		fail(c, "start", err)
		return
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	// Rather now than after some of the steps.
	if runs.NeedsMaster(steps) && !saltaccess.From(c).MasterCommands {
		httputil.NewError(c, http.StatusForbidden, sentence(runs.ErrMasterDenied))
		return
	}
	run, err := h.service.StartRollout(c.Request.Context(), user, job, steps)
	if err != nil {
		fail(c, "start", err)
		return
	}
	c.JSON(http.StatusAccepted, ToRun(run))
}

// stop ends a playbook that runs on the Salt master.
//
//	@Summary		Stop a playbook on the Salt master.
//	@Description	Stops a playbook that runs from the Salt master. The ID is the one that the first line of its script names. What the playbook already changed stays.
//	@Tags			Runs
//	@Produce		json
//	@Param			run	path		string	true	"ID of the run on the master"
//	@Success		200	{object}	Stopped
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		502	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/master/{run}/stop [post]
//	@Security		Bearer
func (h handler) stop(c *gin.Context) {
	token, ok := saltToken(c)
	if !ok {
		return
	}
	if !saltaccess.From(c).MasterCommands {
		httputil.NewError(c, http.StatusForbidden, sentence(runs.ErrMasterDenied))
		return
	}
	stopping, err := h.service.StopOnMaster(c.Request.Context(), token, c.Param("run"))
	switch {
	case errors.Is(err, runs.ErrMasterDenied):
		httputil.NewError(c, http.StatusForbidden, sentence(err))
	case err != nil:
		httputil.NewError(c, http.StatusBadGateway, sentence(err))
	default:
		c.JSON(http.StatusOK, Stopped{Stopping: stopping})
	}
}

// saltToken returns the token that the caller got when the browser signed in to Salt.
func saltToken(c *gin.Context) (string, bool) {
	token := c.GetHeader("X-Auth-Token")
	if token == "" {
		token, _ = sessions.Default(c).Get("salt_token").(string)
	}
	if _, err := validate.Token(token); err != nil {
		httputil.NewError(c, http.StatusUnauthorized, "Sign in again to use Salt.")
		return "", false
	}
	return token, true
}

// ToRun returns a run as the API shows it.
func ToRun(run model.JobRun) Run {
	shown := Run{
		ID: run.ID, Name: run.Name, ScheduleID: run.ScheduleID, State: run.State, JID: run.JID, OnMaster: run.OnMaster, Playbook: run.Playbook,
		Minions: run.Minions, Problems: run.Problems, Message: run.Message, NotificationError: run.NotificationError,
		CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt,
	}
	if shown.Minions == nil {
		shown.Minions = []string{}
	}
	if shown.Problems == nil {
		shown.Problems = []model.RunProblem{}
	}
	if run.State == model.RunRunning {
		shown.WaitingSince = run.WaitingSince
	}
	shown.Approvals, shown.Trigger = run.Approvals, run.Trigger
	if shown.Approvals == nil {
		shown.Approvals = []model.Approval{}
	}
	shown.Steps = make([]Step, len(run.Steps))
	for i, step := range run.Steps {
		shown.Steps[i] = Step{RunStep: step}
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

func sentence(err error) string {
	message := err.Error()
	return strings.ToUpper(message[:1]) + message[1:] + "."
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" runs", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" runs.")
}
