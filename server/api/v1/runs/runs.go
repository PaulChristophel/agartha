// Package runs lets users start playbooks and see the jobs that Agartha started for them.
package runs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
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
	// maxWait is how many seconds a request may wait for the end of a run. Proxies often give up
	// after 60.
	maxWait = 60
)

// lookAgain is how often a request that waits looks whether the run ended.
var lookAgain = time.Second

// Run is a job that Agartha started.
type Run struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	ScheduleID *uint  `json:"schedule_id"`
	// State is queued while the run waits for another run of its job, or for its runner. The message
	// tells for which.
	State string `json:"state" enums:"queued,starting,running,succeeded,failed,missed"`
	// JID is empty until Salt started the job.
	JID      string `json:"jid"`
	OnMaster bool   `json:"on_master"`
	// Playbook is what ran, if the job was a playbook, with the survey answered.
	Playbook *model.PlaybookJob `json:"playbook"`
	// AdHoc is set for a module that a runner ran on devices without a playbook.
	AdHoc    *model.AdHocCommand `json:"ad_hoc"`
	Minions  []string            `json:"minions"`
	Problems []model.RunProblem  `json:"problems"`
	// Recovered are the minions that didn't answer before a playbook, but that were restarted or are reached over SSH.
	Recovered []model.RecoveredMinion `json:"recovered"`
	// Hosts are the recaps of a playbook, host by host, once it finished.
	Hosts             []model.HostRecap `json:"hosts"`
	Message           string            `json:"message"`
	NotificationError string            `json:"notification_error"`
	// ReportError tells why the commit of the webhook doesn't show the result on the Git server.
	ReportError string `json:"report_error"`
	// Steps are set for a rollout. They have a run once they started.
	Steps []Step `json:"steps"`
	// WaitingSince is set while a rollout needs an approval to go on.
	WaitingSince *time.Time       `json:"waiting_since"`
	Approvals    []model.Approval `json:"approvals"`
	// Received are the values that a step of a rollout got from the playbooks of earlier steps.
	Received map[string]any `json:"received,omitempty" swaggertype:"object"`
	// Trigger is what a webhook told, if one started the run: commit, repository, and branch or tag.
	Trigger map[string]string `json:"trigger"`
	// StartedBy is the user whose rights the run has.
	StartedBy string `json:"started_by"`
	// Manageable tells whether the caller may stop a rollout and approve its steps, except for those
	// that aren't approvable.
	Manageable bool       `json:"manageable"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// Step is a step of a rollout.
type Step struct {
	model.RunStep
	// State is that of its run, if it started. Otherwise it is waiting, approval or skipped.
	State string `json:"state" example:"waiting" enums:"queued,starting,running,succeeded,failed,waiting,approval,skipped"`
	// Due is when the step starts or asks for an approval, if its conditions are met.
	Due *time.Time `json:"due"`
	// AskedAt is since when the step waits for an approval.
	AskedAt *time.Time `json:"asked_at"`
	// Approvable tells whether the caller may approve the step once it waits for that. Whoever started
	// the rollout may not if the step needs someone else.
	Approvable bool `json:"approvable"`
	Run        *Run `json:"run"`
}

// Input is what to run: a saved job with the answers to its survey, or a playbook with its options.
type Input struct {
	SavedJobID uint               `json:"saved_job_id"`
	Answers    map[string]any     `json:"answers" swaggertype:"object"`
	Name       string             `json:"name"`
	Playbook   *model.PlaybookJob `json:"playbook"`

	command model.JobCommand
	request *runs.Request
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
	rg.POST("/runs/test", h.test)
	rg.POST("/runs/adhoc", h.adHoc)
	rg.GET("/runs/:id", h.detail)
	rg.GET("/runs/:id/stream", h.stream)
	rg.POST("/runs/:id/stop", h.stopRun)
	rg.POST("/runs/:id/approve", h.approve)
	rg.POST("/runs/master/:run/stop", h.stop)
	rg.POST("/runs/runner/:runner/:run/stop", h.stopOnRunner)
}

// list retrieves the latest runs.
//
//	@Summary		List runs.
//	@Description	Returns the latest 50 jobs that Agartha started for the caller, or with before, the 50 before that run. With a saved job, it returns the runs of everyone if the caller owns the job or has it through a team. Superusers see the runs of any schedule or job. The names of minions that the caller can't read are left out of the runs of others.
//	@Tags			Runs
//	@Produce		json
//	@Param			schedule_id		query		int		false	"Only the runs of this schedule"
//	@Param			saved_job_id	query		int		false	"Only the runs of this saved job"
//	@Param			waiting			query		bool	false	"Only rollouts that wait for an approval that the caller can give, with the state of their steps"
//	@Param			queued			query		bool	false	"Only queued runs that the caller can cancel"
//	@Param			jid				query		string	false	"Only the run of this Salt job"
//	@Param			before			query		int		false	"Only runs with a lower ID. The ID of the last run in a list gets the next older ones"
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
	query := h.database.WithContext(c.Request.Context()).Preload("User").Order("id DESC")
	if jobs := middleware.TokenJobs(c); len(jobs) > 0 {
		query = middleware.RunsOf(query, jobs)
	}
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
	if before := c.Query("before"); before != "" {
		id, err := strconv.ParseUint(before, 10, 63)
		if err != nil {
			httputil.NewError(c, http.StatusBadRequest, "The run to list older ones of is not valid.")
			return
		}
		query = query.Where("id < ?", id)
	}
	jid := c.Query("jid")
	if jid != "" {
		query = query.Where("jid = ?", jid)
	} else {
		// The steps of a rollout show with it.
		query = query.Where("parent_id IS NULL")
	}
	waiting := c.Query("waiting") == "true"
	if waiting {
		query = query.Where("state = ? AND waiting_since IS NOT NULL", model.RunRunning)
	} else {
		query = query.Limit(maxListed)
	}
	queued := c.Query("queued") == "true"
	if queued {
		query = query.Where("state = ?", model.RunQueued)
	}
	switch {
	case user.IsSuperuser && (schedule != "" || jid != "" || job != "" || waiting || queued):
	case waiting || queued:
		query = query.Where(h.reachable(user, model.RoleEdit))
	case job != "":
		query = query.Where(h.reachable(user, model.RoleUse, model.RoleEdit))
	default:
		query = query.Where("user_id = ?", user.ID)
	}
	var stored []model.JobRun
	if err := query.Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	listed, err := h.show(c, user, stored)
	if err != nil {
		fail(c, "list", err)
		return
	}
	if waiting {
		// So that the steps that wait for an approval, and since when, can be shown.
		if err := h.standings(c, stored, listed); err != nil {
			fail(c, "list", err)
			return
		}
		// Only the steps tell who can approve them, so the limit comes after that.
		listed = slices.DeleteFunc(listed, func(run Run) bool {
			return !slices.ContainsFunc(run.Steps, func(step Step) bool { return step.State == runs.StepApproval && step.Approvable })
		})
		listed = listed[:min(len(listed), maxListed)]
	}
	c.JSON(http.StatusOK, listed)
}

// standings sets how far each step of the rollouts is.
func (h handler) standings(c *gin.Context, stored []model.JobRun, shown []Run) error {
	ids := make([]uint, len(stored))
	for i, run := range stored {
		ids[i] = run.ID
	}
	if len(ids) == 0 {
		return nil
	}
	var steps []model.JobRun
	if err := h.database.WithContext(c.Request.Context()).Where("parent_id IN ?", ids).Order("step").Find(&steps).Error; err != nil {
		return err
	}
	for i, run := range stored {
		var own []model.JobRun
		for _, step := range steps {
			if step.ParentID != nil && *step.ParentID == run.ID {
				own = append(own, step)
			}
		}
		for j, standing := range runs.Standings(run, own) {
			if j < len(shown[i].Steps) {
				shown[i].Steps[j].State, shown[i].Steps[j].Due, shown[i].Steps[j].AskedAt = standing.State, standing.Due, standing.AskedAt
			}
		}
	}
	return nil
}

// reachable is the condition for the runs of a user, and those of saved jobs that the user owns or
// has through a team with one of the roles.
func (h handler) reachable(user model.AuthUser, roles ...string) *gorm.DB {
	jobs := h.database.Model(&model.JobTemplate{}).Select("id").Where(teams.Held(model.SharedJob, user.ID, roles...))
	return h.database.Where("user_id = ?", user.ID).Or("saved_job_id IN (?)", jobs)
}

// show returns runs as the user may see them.
func (h handler) show(c *gin.Context, user model.AuthUser, stored []model.JobRun) ([]Run, error) {
	ids := []uint{}
	for _, run := range stored {
		if run.UserID != user.ID && run.SavedJobID != nil && !user.IsSuperuser {
			ids = append(ids, *run.SavedJobID)
		}
	}
	var held []uint
	if len(ids) > 0 {
		err := h.database.WithContext(c.Request.Context()).Model(&model.JobTemplate{}).
			Where("id IN ?", ids).Where(teams.Held(model.SharedJob, user.ID, model.RoleEdit)).Pluck("id", &held).Error
		if err != nil {
			return nil, err
		}
	}
	shown := make([]Run, len(stored))
	for i, run := range stored {
		shown[i] = ToRun(run)
		if user.IsSuperuser || run.UserID == user.ID || (run.SavedJobID != nil && slices.Contains(held, *run.SavedJobID)) {
			shown[i].manage(run, user)
		}
		if run.UserID != user.ID {
			shown[i].hideMinions(saltaccess.From(c))
		}
	}
	return shown, nil
}

// manage lets the user stop the run and approve those of its steps that don't need someone else.
func (r *Run) manage(run model.JobRun, user model.AuthUser) {
	r.Manageable = true
	for i := range r.Steps {
		r.Steps[i].Approvable = run.Steps[i].Approval && runs.MayApprove(run, i, user.ID)
	}
}

// hideMinions leaves out the minions whose jobs the user can't read.
func (r *Run) hideMinions(scope saltaccess.Scope) {
	r.Minions = slices.DeleteFunc(slices.Clone(r.Minions), func(id string) bool { return !scope.SeesJobsOf(id) })
	r.Problems = slices.DeleteFunc(slices.Clone(r.Problems), func(problem model.RunProblem) bool { return !scope.SeesJobsOf(problem.Minion) })
	r.Recovered = slices.DeleteFunc(slices.Clone(r.Recovered), func(recovered model.RecoveredMinion) bool { return !scope.SeesJobsOf(recovered.Minion) })
	// Devices count as the runner that reached them; on the master, the hosts are minions.
	r.Hosts = slices.DeleteFunc(slices.Clone(r.Hosts), func(recap model.HostRecap) bool {
		where := recap.Minion
		if where == "" {
			where = recap.Host
		}
		return !scope.SeesJobsOf(where)
	})
}

// detail retrieves a run.
//
//	@Summary		Get a run.
//	@Description	Returns the state of a job that Agartha started. It has a job ID as soon as Salt started the job. A rollout has the runs of its steps instead. Besides whoever started it, the owner of its saved job and the teams that the job is shared with can see it. With wait, it answers once the run ended or the time is up, whichever comes first; finished_at is null if the run goes on.
//	@Tags			Runs
//	@Produce		json
//	@Param			id		path		int	true	"Run ID"
//	@Param			wait	query		int	false	"Seconds to wait for the end of the run, up to 60"
//	@Success		200		{object}	Run
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/{id} [get]
//	@Security		Bearer
func (h handler) detail(c *gin.Context) {
	wait := 0
	if value := c.Query("wait"); value != "" {
		var err error
		if wait, err = strconv.Atoi(value); err != nil || wait < 0 || wait > maxWait {
			httputil.NewError(c, http.StatusBadRequest, "The time to wait is between 0 and 60 seconds.")
			return
		}
	}
	user, run, ok := h.find(c, model.RoleUse, model.RoleEdit)
	if !ok {
		return
	}
	if wait > 0 && run.FinishedAt == nil {
		h.waitForEnd(c, run.ID, time.Duration(wait)*time.Second)
		if c.Request.Context().Err() != nil {
			return
		}
		// Even without an end, more may be known about the run now.
		if user, run, ok = h.find(c, model.RoleUse, model.RoleEdit); !ok {
			return
		}
	}
	shown, err := h.whole(c, user, run)
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(http.StatusOK, shown)
}

// whole returns a run as the user sees it, with the runs of its steps.
func (h handler) whole(c *gin.Context, user model.AuthUser, run model.JobRun) (Run, error) {
	found, err := h.show(c, user, []model.JobRun{run})
	if err != nil {
		return Run{}, err
	}
	shown := found[0]
	if len(run.Steps) == 0 {
		return shown, nil
	}
	var steps []model.JobRun
	if err := h.database.WithContext(c.Request.Context()).Where("parent_id = ?", run.ID).Order("step").Find(&steps).Error; err != nil {
		return Run{}, err
	}
	for _, step := range steps {
		if step.Step < len(shown.Steps) {
			started := ToRun(step)
			if step.UserID != user.ID {
				started.hideMinions(saltaccess.From(c))
			}
			shown.Steps[step.Step].Run = &started
		}
	}
	for i, standing := range runs.Standings(run, steps) {
		shown.Steps[i].State, shown.Steps[i].Due, shown.Steps[i].AskedAt = standing.State, standing.Due, standing.AskedAt
	}
	return shown, nil
}

// waitForEnd returns once the run ended, the time is up, the client went away or Agartha stops.
func (h handler) waitForEnd(c *gin.Context, id uint, wait time.Duration) {
	httputil.KeepOpen(c, wait+30*time.Second)
	ctx := c.Request.Context()
	timeUp := time.NewTimer(wait)
	defer timeUp.Stop()
	again := time.NewTicker(lookAgain)
	defer again.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.service.Stopping():
			return
		case <-timeUp.C:
			return
		case <-again.C:
		}
		var going int64
		err := h.database.WithContext(ctx).Model(&model.JobRun{}).Where("id = ? AND finished_at IS NULL", id).Count(&going).Error
		// The database can be briefly unavailable. The run is loaded again at the end anyway.
		if ctx.Err() != nil || (err == nil && going == 0) {
			return
		}
	}
}

// stopRun ends a rollout before its next step, and a queued run before it starts.
//
//	@Summary		Stop a rollout, or cancel a queued run.
//	@Description	Keeps the remaining steps of a rollout from starting. A step that already runs goes on. A run that is queued ends without starting. Whoever started the run can do that, the owner of the saved job, teams with the edit role for it, and superusers, even if a step needs the approval of someone else.
//	@Tags			Runs
//	@Produce		json
//	@Param			id	path		int	true	"Run ID"
//	@Success		200	{object}	Stopped
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/{id}/stop [post]
//	@Security		Bearer
func (h handler) stopRun(c *gin.Context) {
	user, run, ok := h.find(c, model.RoleEdit)
	if !ok {
		return
	}
	audit.From(c).Describe("%s", run.Name)
	if run.State == model.RunQueued && h.service.Cancel(run, user.Username) {
		c.JSON(http.StatusOK, Stopped{Stopping: true})
		return
	}
	if len(run.Steps) == 0 {
		// A queued run can have started just now.
		httputil.NewError(c, http.StatusBadRequest, "Only rollouts and queued runs can be stopped here.")
		return
	}
	c.JSON(http.StatusOK, Stopped{Stopping: h.service.StopRollout(run, user.Username)})
}

// approve lets a rollout go on.
//
//	@Summary		Approve a step of a rollout.
//	@Description	Lets a rollout start the step that waits for an approval. Whoever started the rollout can do that, the owner of the saved job, teams with the edit role for it, and superusers. If the step has approval_by_other, whoever started the rollout gets 403, whatever else they are. The owner of the schedule counts as that for scheduled rollouts and webhooks, and the owner of the token for API tokens. The step runs with the rights of whoever started the rollout.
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
	user, run, ok := h.find(c, model.RoleEdit)
	if !ok {
		return
	}
	var input Approval
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The approval is not valid JSON.")
		return
	}
	audit.From(c).Describe("%s, step %d", run.Name, input.Step+1)
	err := h.service.Approve(c.Request.Context(), run.ID, input.Step, user)
	switch {
	case errors.Is(err, runs.ErrNotWaiting):
		httputil.NewError(c, http.StatusConflict, sentence(err))
	case errors.Is(err, runs.ErrOwnRollout):
		httputil.NewError(c, http.StatusForbidden, sentence(err))
	case err != nil:
		fail(c, "approve", err)
	default:
		c.Status(http.StatusNoContent)
	}
}

// find loads the requested run. Superusers find those of others too, and so does who has the saved
// job of the run through a team with one of the roles.
func (h handler) find(c *gin.Context, roles ...string) (model.AuthUser, model.JobRun, bool) {
	var run model.JobRun
	user, ok := currentUser(c)
	if !ok {
		return user, run, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		query := h.database.WithContext(c.Request.Context()).Preload("User")
		if !user.IsSuperuser {
			query = query.Where(h.reachable(user, roles...))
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
//	@Description	Runs a saved job with the answers to its survey, or a playbook with its options. Playbooks are copied to the minions and start there, or run from the Salt master or from the runner of an inventory that lists devices. It answers before the job starts, with a run to follow. If another run of a saved job hasn't finished, the new one is queued or refused, as the job says. Runs from a runner are queued while it works on as many playbooks as the device list allows. A queued run starts later with the rights that the caller has then. Runs from the master need the permission to run any command on the master and on all minions. With an API token, Agartha signs in to Salt as the token's owner, and refuses saved jobs that someone other than their owner changed. With an Idempotency-Key, sending the same request again returns the run that it started before instead of starting another, for as long as the run is kept.
//	@Tags			Runs
//	@Accept			json
//	@Produce		json
//	@Param			run				body		Input	true	"What to run"
//	@Param			Idempotency-Key	header		string	false	"A unique value of up to 255 characters, such as a UUID, to send again when repeating the request"
//	@Success		200	{object}	Run	"The run that this request started before"
//	@Success		202	{object}	Run
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		409	{object}	httputil.HTTPError	"Another run of the saved job hasn't finished, and the job doesn't wait, or a change freeze refuses runs with API tokens. The Idempotency-Key can be used again"
//	@Failure		422	{object}	httputil.HTTPError	"The key was used for a different request"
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
	if jobs := middleware.TokenJobs(c); len(jobs) > 0 && !slices.Contains(jobs, input.SavedJobID) {
		httputil.NewError(c, http.StatusForbidden, "This API token can only start and follow its saved jobs.")
		return
	}
	if key := c.GetHeader("Idempotency-Key"); key != "" {
		if len(key) > 255 || strings.ContainsFunc(key, func(r rune) bool { return r < ' ' || r > '~' }) {
			httputil.NewError(c, http.StatusBadRequest, "The Idempotency-Key has at most 255 characters, all of them plain ASCII.")
			return
		}
		// The order of the fields doesn't matter this way.
		plain, err := json.Marshal(input)
		if err != nil {
			fail(c, "start", err)
			return
		}
		sum := sha256.Sum256(plain)
		input.request = &runs.Request{Key: key, Hash: hex.EncodeToString(sum[:])}
		if h.repeated(c, user, *input.request) {
			return
		}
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
			h.startRollout(c, user, job, input, start)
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
	job := runs.Job{Name: input.Name, Command: command, Playbook: input.Playbook, Request: input.request}
	if input.SavedJobID != 0 {
		job.SavedJobID = &input.SavedJobID
	}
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
		h.refuse(c, user, input.request, err)
		return
	}
	run.User = user
	shown := ToRun(run)
	shown.manage(run, user)
	c.JSON(http.StatusAccepted, shown)
}

// repeated answers a request that started a run before, and returns whether it did.
func (h handler) repeated(c *gin.Context, user model.AuthUser, request runs.Request) bool {
	var run model.JobRun
	err := h.database.WithContext(c.Request.Context()).Preload("User").
		Where("user_id = ? AND request_key = ?", user.ID, request.Key).First(&run).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return false
	case err != nil:
		fail(c, "start", err)
	case run.RequestHash != request.Hash:
		httputil.NewError(c, http.StatusUnprocessableEntity, "This Idempotency-Key was used for a different request.")
	default:
		audit.From(c).Describe("%s, repeated request for run %d", run.Name, run.ID)
		shown := ToRun(run)
		shown.manage(run, user)
		c.JSON(http.StatusOK, shown)
	}
	return true
}

// refuse answers a request whose run didn't start. The same request can have been faster, and be the
// very run that keeps the job busy.
func (h handler) refuse(c *gin.Context, user model.AuthUser, request *runs.Request, err error) {
	busy := errors.Is(err, runs.ErrBusy)
	frozen, isFrozen := errors.AsType[*runs.FrozenError](err)
	switch {
	case request != nil && (busy || isFrozen || errors.Is(err, runs.ErrRepeated)) && h.repeated(c, user, *request):
	case busy:
		httputil.NewError(c, http.StatusConflict, "Another run of this job hasn't finished.")
	case isFrozen:
		httputil.NewError(c, http.StatusConflict, frozen.Error())
	default:
		fail(c, "start", err)
	}
}

func (h handler) startRollout(c *gin.Context, user model.AuthUser, job model.JobTemplate, input Input, start runs.Start) {
	record := audit.From(c)
	record.SetAction("rollout.run")
	record.Describe("%s, %d steps", job.Name, len(job.Steps))
	steps, problem, err := runs.PrepareRollout(c.Request.Context(), h.database, user, job, input.Answers, start)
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
	run, err := h.service.StartRollout(c.Request.Context(), user, job, steps, input.request, start)
	if err != nil {
		h.refuse(c, user, input.request, err)
		return
	}
	run.User = user
	shown := ToRun(run)
	shown.manage(run, user)
	c.JSON(http.StatusAccepted, shown)
}

// Test names the devices to reach and how to sign in to them.
type Test struct {
	InventoryID uint   `json:"inventory_id" example:"3"`
	Credentials []uint `json:"credentials"`
}

// test finds out whether a runner reaches its devices.
//
//	@Summary		Test the connection to devices.
//	@Description	Signs in to the devices of an inventory from its runner and runs a harmless command. The output of the Salt job is JSON: "keys" are the SSH host keys that each device shows, and "output" is what Ansible printed. Devices whose host key isn't trusted get no password.
//	@Tags			Runs
//	@Accept			json
//	@Produce		json
//	@Param			test	body		Test	true	"What to test"
//	@Success		202		{object}	Run
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/test [post]
//	@Security		Bearer
func (h handler) test(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	token, ok := saltToken(c)
	if !ok {
		return
	}
	var input Test
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The test is not valid JSON.")
		return
	}
	target := model.PlaybookJob{
		Place: model.OnRunner, Tgt: strconv.FormatUint(uint64(input.InventoryID), 10), TgtType: model.TargetInventory, Credentials: input.Credentials,
	}
	problem, err := runs.CheckCredentials(c.Request.Context(), h.database, user, &target)
	if problem == "" && err == nil {
		problem, err = runs.ResolveTarget(c.Request.Context(), h.database, user, &model.JobCommand{}, &target, runs.ByHand)
	}
	if err != nil {
		fail(c, "start", err)
		return
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	record := audit.From(c)
	record.Describe("%d devices of inventory %d from %s", len(target.Devices.List.Devices), input.InventoryID, target.Devices.Runner)
	record.Save()
	job := runs.Job{Name: "Connection test", Test: &runs.DeviceTest{Devices: *target.Devices, Credentials: input.Credentials}}
	run, err := h.service.Start(c.Request.Context(), user, job, token, false, record.ID())
	if err != nil {
		fail(c, "start", err)
		return
	}
	run.User = user
	c.JSON(http.StatusAccepted, ToRun(run))
}

// adHoc runs one module on devices.
//
//	@Summary		Run an ad hoc command on devices.
//	@Description	Runs one Ansible module on the devices of an inventory from its runner, as the ansible command does: free-form arguments for modules such as shell, command and raw, or key=value pairs for the others. Salt has to let the caller run commands (cmd.run_all) on the runner. Only devices whose SSH host key is trusted are reached. The output of the Salt job is that of a playbook with one task.
//	@Tags			Runs
//	@Accept			json
//	@Produce		json
//	@Param			command	body		model.AdHocCommand	true	"What to run"
//	@Success		202		{object}	Run
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/adhoc [post]
//	@Security		Bearer
func (h handler) adHoc(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	token, ok := saltToken(c)
	if !ok {
		return
	}
	var command model.AdHocCommand
	if err := c.ShouldBindJSON(&command); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The command is not valid JSON.")
		return
	}
	command.Module, command.Limit = strings.TrimSpace(command.Module), strings.TrimSpace(command.Limit)
	if problem := runs.ValidateAdHoc(command); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	target := model.PlaybookJob{
		Place: model.OnRunner, Tgt: strconv.FormatUint(uint64(command.InventoryID), 10), TgtType: model.TargetInventory, Credentials: command.Credentials,
	}
	problem, err := runs.CheckCredentials(c.Request.Context(), h.database, user, &target)
	if problem == "" && err == nil {
		problem, err = runs.ResolveTarget(c.Request.Context(), h.database, user, &model.JobCommand{}, &target, runs.ByHand)
	}
	if err != nil {
		fail(c, "start", err)
		return
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	record := audit.From(c)
	record.Describe("%s on devices of inventory %d from %s", runs.AdHocName(command), command.InventoryID, target.Devices.Runner)
	record.Save()
	job := runs.Job{Name: runs.AdHocName(command), AdHoc: &runs.AdHoc{Command: command, Devices: *target.Devices}}
	run, err := h.service.Start(c.Request.Context(), user, job, token, false, record.ID())
	if err != nil {
		fail(c, "start", err)
		return
	}
	run.User = user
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

// stopOnRunner ends a playbook that runs on a runner.
//
//	@Summary		Stop a playbook on a runner.
//	@Description	Stops a playbook that a runner runs on devices. The ID is the one that the first line of its script names. Salt has to let the caller run commands (cmd.run_all) on the runner. What the playbook already changed stays.
//	@Tags			Runs
//	@Produce		json
//	@Param			runner	path		string	true	"ID of the minion that is the runner"
//	@Param			run		path		string	true	"ID of the run on the runner"
//	@Success		200		{object}	Stopped
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		502		{object}	httputil.HTTPError500
//	@Router			/api/v1/runs/runner/{runner}/{run}/stop [post]
//	@Security		Bearer
func (h handler) stopOnRunner(c *gin.Context) {
	token, ok := saltToken(c)
	if !ok {
		return
	}
	audit.From(c).Describe("on %s", c.Param("runner"))
	stopping, err := h.service.StopOnRunner(c.Request.Context(), token, c.Param("runner"), c.Param("run"))
	switch {
	case errors.Is(err, runs.ErrRunnerDenied):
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
		ID: run.ID, Name: run.Name, ScheduleID: run.ScheduleID, State: run.State, JID: run.JID, OnMaster: run.OnMaster, Playbook: run.Playbook.Short(),
		Minions: run.Minions, Problems: run.Problems, Message: run.Message, NotificationError: run.NotificationError, ReportError: run.ReportError,
		CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt, StartedBy: run.User.Username,
	}
	if shown.Minions == nil {
		shown.Minions = []string{}
	}
	if shown.Problems == nil {
		shown.Problems = []model.RunProblem{}
	}
	if shown.Recovered = run.Recovered; shown.Recovered == nil {
		shown.Recovered = []model.RecoveredMinion{}
	}
	if shown.Hosts = run.Hosts; shown.Hosts == nil {
		shown.Hosts = []model.HostRecap{}
	}
	if run.State == model.RunRunning {
		shown.WaitingSince = run.WaitingSince
	}
	shown.Approvals, shown.Trigger, shown.Received = run.Approvals, run.Trigger, run.Received
	shown.AdHoc = run.AdHoc
	if shown.Approvals == nil {
		shown.Approvals = []model.Approval{}
	}
	shown.Steps = make([]Step, len(run.Steps))
	for i, step := range run.Steps {
		step.Command, step.Playbook, step.Accepts = step.Command.Shown(), step.Playbook.Short(), nil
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
