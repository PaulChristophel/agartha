package savedJobs

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/survey"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const maxBodySize = 1 << 20

// SavedJob is a saved command as the API returns it.
type SavedJob struct {
	ID          uint             `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Command     model.JobCommand `json:"command"`
	// Playbook is set if the job runs a playbook. Then the command is empty.
	Playbook *model.PlaybookJob `json:"playbook"`
	// Steps are set if the job is a rollout, which runs other saved jobs one after another. Each step
	// needs the one before to succeed on all minions. Then the command is empty.
	Steps []model.RolloutStep `json:"steps"`
	// Survey asks for values when the job runs.
	Survey    []model.SurveyQuestion `json:"survey"`
	Shared    bool                   `json:"shared"`
	Owner     string                 `json:"owner"`
	Editable  bool                   `json:"editable"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

// Input is what a client sends to create or replace a saved job.
type Input struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Command     model.JobCommand `json:"command"`
	// Playbook replaces the command.
	Playbook *model.PlaybookJob `json:"playbook"`
	// Steps make the job a rollout instead.
	Steps  []model.RolloutStep    `json:"steps"`
	Survey []model.SurveyQuestion `json:"survey"`
	Shared bool                   `json:"shared"`
}

// Answers answer the survey of a saved job.
type Answers struct {
	Answers map[string]any `json:"answers" swaggertype:"object"`
}

// Resolved is a saved job with the survey answered.
type Resolved struct {
	Command  model.JobCommand   `json:"command"`
	Playbook *model.PlaybookJob `json:"playbook"`
}

type handler struct {
	database *gorm.DB
}

// list retrieves the caller's saved jobs and the shared ones.
//
//	@Summary		List saved jobs.
//	@Description	Returns the caller's own saved jobs and those that other users share, ordered by name.
//	@Tags			SavedJobs
//	@Produce		json
//	@Success		200	{array}		SavedJob
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_jobs [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var templates []model.JobTemplate
	err := h.database.WithContext(c.Request.Context()).
		Preload("User").
		Where("user_id = ? OR shared", user.ID).
		Order("lower(name), id").
		Find(&templates).Error
	if err != nil {
		fail(c, "list", err)
		return
	}
	jobs := make([]SavedJob, len(templates))
	for i, template := range templates {
		jobs[i] = toSavedJob(template, user)
	}
	c.JSON(http.StatusOK, jobs)
}

// create saves a job.
//
//	@Summary		Save a job.
//	@Description	Stores a Salt command, a playbook with its options, or a rollout under a name. A rollout runs other saved jobs one after another, each only if the one before succeeded. It does not run anything.
//	@Tags			SavedJobs
//	@Accept			json
//	@Produce		json
//	@Param			job	body		Input	true	"Job to save"
//	@Success		201	{object}	SavedJob
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_jobs [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	if problem, err := runs.CheckCredentials(c.Request.Context(), h.database, user, input.Playbook); err != nil || problem != "" {
		if err != nil {
			fail(c, "check the credentials of", err)
		} else {
			httputil.NewError(c, http.StatusBadRequest, "Credentials: "+problem)
		}
		return
	}
	if !h.checkTargets(c, user, input) {
		return
	}
	template := model.JobTemplate{UserID: user.ID}
	audit.From(c).Describe("%s", input.Name)
	input.apply(&template)
	if err := h.database.WithContext(c.Request.Context()).Omit("User").Create(&template).Error; err != nil {
		fail(c, "create", err)
		return
	}
	template.User = user
	c.JSON(http.StatusCreated, toSavedJob(template, user))
}

// update replaces a saved job.
//
//	@Summary		Replace a saved job.
//	@Description	Only the owner can change a saved job. Superusers can also change shared ones.
//	@Tags			SavedJobs
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int		true	"Saved job ID"
//	@Param			job	body		Input	true	"New contents"
//	@Success		200	{object}	SavedJob
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_jobs/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, template, ok := h.findEditable(c)
	if !ok {
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	// Superusers can change the jobs of others, whose credentials they may not use themselves.
	if template.UserID == user.ID {
		if problem, err := runs.CheckCredentials(c.Request.Context(), h.database, user, input.Playbook); err != nil || problem != "" {
			if err != nil {
				fail(c, "check the credentials of", err)
			} else {
				httputil.NewError(c, http.StatusBadRequest, "Credentials: "+problem)
			}
			return
		}
		if !h.checkTargets(c, user, input) {
			return
		}
	}
	input.apply(&template)
	err := h.database.WithContext(c.Request.Context()).
		Select("Name", "Description", "Job", "Playbook", "Steps", "Survey", "Shared", "UpdatedAt").
		Updates(&template).Error
	if err != nil {
		fail(c, "update", err)
		return
	}
	c.JSON(http.StatusOK, toSavedJob(template, user))
}

// checkTargets answers the request if the job names an inventory, or a rollout names jobs, that it
// can't run. What only shows with the answers to the survey is checked when it starts.
func (h handler) checkTargets(c *gin.Context, user model.AuthUser, input Input) bool {
	problem, err := runs.CheckSteps(c.Request.Context(), h.database, user, input.Steps)
	if problem == "" && err == nil && len(input.Steps) == 0 {
		problem, err = runs.CheckTarget(c.Request.Context(), h.database, user, input.Command, input.Playbook, false)
	}
	if err != nil {
		fail(c, "check the targets of", err)
		return false
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return false
	}
	return true
}

// remove deletes a saved job.
//
//	@Summary		Delete a saved job.
//	@Description	Only the owner can delete a saved job. Superusers can also delete shared ones.
//	@Tags			SavedJobs
//	@Param			id	path	int	true	"Saved job ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_jobs/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	_, template, ok := h.findEditable(c)
	if !ok {
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Delete(&model.JobTemplate{}, template.ID).Error; err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// resolve answers the survey of a saved job.
//
//	@Summary		Answer the survey of a saved job.
//	@Description	Returns the job as it would run with these answers. Unanswered questions get their defaults. Answers fill in the placeholders of a command, written as the variable name in double braces, or become variables of a playbook. Nothing runs.
//	@Tags			SavedJobs
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int		true	"Saved job ID"
//	@Param			answers	body		Answers	true	"Answers"
//	@Success		200		{object}	Resolved
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_jobs/{id}/resolve [post]
//	@Security		Bearer
func (h handler) resolve(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var input Answers
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The answers are not valid JSON or are larger than 1 MB.")
		return
	}
	var template model.JobTemplate
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).Where("user_id = ? OR shared", user.ID).First(&template, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Saved job not found.")
		return
	case err != nil:
		fail(c, "load", err)
		return
	}
	if len(template.Steps) > 0 {
		httputil.NewError(c, http.StatusBadRequest, "A rollout has no single command. Start it through /api/v1/runs.")
		return
	}
	command, playbook, problem := survey.Apply(template, input.Answers)
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	problem, err = runs.ResolveTarget(c.Request.Context(), h.database, user, &command, playbook, false)
	if err != nil {
		fail(c, "load the inventory of", err)
		return
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	c.JSON(http.StatusOK, Resolved{Command: command, Playbook: playbook})
}

// findEditable loads the requested job. A job that the caller can't see looks like a missing one.
func (h handler) findEditable(c *gin.Context) (model.AuthUser, model.JobTemplate, bool) {
	var template model.JobTemplate
	user, ok := currentUser(c)
	if !ok {
		return user, template, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).
			Preload("User").
			Where("user_id = ? OR shared", user.ID).
			First(&template, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if err == nil {
		audit.From(c).Describe("%s", template.Name)
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Saved job not found.")
	case err != nil:
		fail(c, "load", err)
	case !canEdit(template, user):
		httputil.NewError(c, http.StatusForbidden, "Only the owner can change this saved job.")
	default:
		return user, template, true
	}
	return user, template, false
}

func canEdit(template model.JobTemplate, user model.AuthUser) bool {
	return template.UserID == user.ID || (template.Shared && user.IsSuperuser)
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

func bindInput(c *gin.Context) (Input, bool) {
	var input Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The saved job is not valid JSON or is larger than 1 MB.")
		return input, false
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if message := input.validate(); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return input, false
	}
	return input, true
}

func (input Input) validate() string {
	command := input.Command
	targeted := command.Client == "local" || command.Client == "ssh"
	switch {
	case input.Name == "":
		return "A name is required."
	case utf8.RuneCountInString(input.Name) > 255:
		return "The name can't be longer than 255 characters."
	case survey.Validate(input.Survey) != "":
		return survey.Validate(input.Survey)
	case len(input.Steps) > 0 && input.Playbook != nil:
		return "A saved job is either a playbook or a rollout."
	case len(input.Steps) > 0:
		return runs.ValidateSteps(input.Steps)
	case input.Playbook != nil:
		return runs.ValidatePlaybook(*input.Playbook)
	case !slices.Contains([]string{"local", "runner", "ssh", "wheel"}, command.Client):
		return "The client must be local, runner, ssh or wheel."
	case strings.TrimSpace(command.Fun) == "":
		return "A function is required."
	case targeted && strings.TrimSpace(command.Tgt) == "":
		return "A target is required."
	}
	return ""
}

func (input Input) apply(template *model.JobTemplate) {
	template.Name = input.Name
	template.Description = input.Description
	template.Shared = input.Shared
	template.Job, template.Playbook, template.Survey = input.Command, input.Playbook, input.Survey
	template.Steps = input.Steps
	if input.Playbook != nil || len(input.Steps) > 0 {
		template.Job = model.JobCommand{}
	}
}

func toSavedJob(template model.JobTemplate, user model.AuthUser) SavedJob {
	if template.Job.Args == nil {
		template.Job.Args = []any{}
	}
	if template.Job.Kwargs == nil {
		template.Job.Kwargs = map[string]any{}
	}
	if template.Survey == nil {
		template.Survey = []model.SurveyQuestion{}
	}
	if template.Steps == nil {
		template.Steps = []model.RolloutStep{}
	}
	return SavedJob{
		ID:          template.ID,
		Name:        template.Name,
		Description: template.Description,
		Command:     template.Job,
		Playbook:    template.Playbook,
		Steps:       template.Steps,
		Survey:      template.Survey,
		Shared:      template.Shared,
		Owner:       template.User.Username,
		Editable:    canEdit(template, user),
		CreatedAt:   template.CreatedAt,
		UpdatedAt:   template.UpdatedAt,
	}
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" saved jobs", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" saved jobs.")
}
