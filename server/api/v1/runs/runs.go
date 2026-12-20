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
	JID               string             `json:"jid"`
	OnMaster          bool               `json:"on_master"`
	Minions           []string           `json:"minions"`
	Problems          []model.RunProblem `json:"problems"`
	Message           string             `json:"message"`
	NotificationError string             `json:"notification_error"`
	CreatedAt         time.Time          `json:"created_at"`
	FinishedAt        *time.Time         `json:"finished_at"`
}

// Input is a playbook to run: either a saved job, or a playbook with its options.
type Input struct {
	SavedJobID uint               `json:"saved_job_id"`
	Name       string             `json:"name"`
	Playbook   *model.PlaybookJob `json:"playbook"`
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
	rg.POST("/runs/master/:run/stop", h.stop)
}

// list retrieves the latest runs.
//
//	@Summary		List runs.
//	@Description	Returns the latest 50 jobs that Agartha started for the caller. Superusers see the runs of any schedule.
//	@Tags			Runs
//	@Produce		json
//	@Param			schedule_id	query		int	false	"Only the runs of this schedule"
//	@Success		200			{array}		Run
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		500			{object}	httputil.HTTPError500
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
	if schedule == "" || !user.IsSuperuser {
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
//	@Description	Returns the state of a job that Agartha started. It has a job ID as soon as Salt started the job.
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
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var run model.JobRun
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err != nil {
		err = gorm.ErrRecordNotFound
	} else {
		err = h.database.WithContext(c.Request.Context()).Where("user_id = ?", user.ID).First(&run, id).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Run not found.")
		return
	}
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(http.StatusOK, ToRun(run))
}

// create runs a playbook.
//
//	@Summary		Run a playbook.
//	@Description	Copies a playbook to the minions and starts it there, or runs it from the Salt master. It answers before that, with a run to follow. Runs from the master need the permission to run any command on the master and on all minions.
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
	token, ok := saltToken(c)
	if !ok {
		return
	}
	var input Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The run is not valid JSON or is larger than 1 MB.")
		return
	}
	if input.SavedJobID != 0 {
		var job model.JobTemplate
		err := h.database.WithContext(c.Request.Context()).Where("user_id = ? OR shared", user.ID).First(&job, input.SavedJobID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			httputil.NewError(c, http.StatusNotFound, "Saved job not found.")
			return
		}
		if err != nil {
			fail(c, "start", err)
			return
		}
		input.Name, input.Playbook = job.Name, job.Playbook
	}
	input.Name = strings.TrimSpace(input.Name)
	message := ""
	switch {
	case input.Playbook == nil:
		message = "A playbook is required."
	case input.Name == "" || utf8.RuneCountInString(input.Name) > 255:
		message = "A name with at most 255 characters is required."
	default:
		message = runs.ValidatePlaybook(*input.Playbook)
	}
	if message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return
	}
	record := audit.From(c)
	record.Describe("%s", runs.Summary(input.Name, *input.Playbook))
	master := saltaccess.From(c).MasterCommands
	if input.Playbook.Place == model.OnMaster && !master {
		httputil.NewError(c, http.StatusForbidden, sentence(runs.ErrMasterDenied))
		return
	}
	// The job adds its ID to this entry later.
	record.Save()
	run, err := h.service.StartPlaybook(c.Request.Context(), user, runs.Job{Name: input.Name, Playbook: input.Playbook}, token, master, record.ID())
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
		ID: run.ID, Name: run.Name, ScheduleID: run.ScheduleID, State: run.State, JID: run.JID, OnMaster: run.OnMaster,
		Minions: run.Minions, Problems: run.Problems, Message: run.Message, NotificationError: run.NotificationError,
		CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt,
	}
	if shown.Minions == nil {
		shown.Minions = []string{}
	}
	if shown.Problems == nil {
		shown.Problems = []model.RunProblem{}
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
