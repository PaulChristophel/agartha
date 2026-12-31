package savedJobs

import (
	"cmp"
	"encoding/json"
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
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/survey"
	"github.com/PaulChristophel/agartha/server/teams"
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
	Survey []model.SurveyQuestion `json:"survey"`
	// Notify is when to tell the channels about runs that someone starts by hand or with an API token.
	// Schedules have settings of their own.
	Notify   string   `json:"notify" enums:"never,failure,always"`
	Channels []string `json:"channels"`
	// Overlap is what happens to a new run while another one of the job hasn't finished: allow starts
	// it anyway, refuse doesn't start it, and queue lets it wait. Steps of a rollout wait for both.
	Overlap string `json:"overlap" enums:"allow,refuse,queue"`
	Shared  bool   `json:"shared"`
	// Teams that may use or edit it.
	Teams    []teams.Share `json:"teams"`
	Owner    string        `json:"owner"`
	Editable bool          `json:"editable"`
	// Manageable tells whether the caller may delete and share it.
	Manageable bool `json:"manageable"`
	// EditedBy is who changed what the job runs, if that wasn't the owner. Until the owner saves the
	// job, it doesn't run by schedules, webhooks and API tokens.
	EditedBy  string    `json:"edited_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
	// Notify is when to tell the channels about runs that someone starts by hand or with an API token.
	// "@me" is the email address of whoever starts the job. Without it, both stay as they are; a new
	// job tells nobody.
	Notify   string   `json:"notify" enums:"never,failure,always"`
	Channels []string `json:"channels"`
	// Overlap is what happens to a new run while another one of the job hasn't finished: allow starts
	// it anyway, refuse doesn't start it, and queue lets it wait. Without it, that stays as it is; a
	// new job allows it.
	Overlap string `json:"overlap" enums:"allow,refuse,queue"`
	Shared  bool   `json:"shared"`
	// Teams that may use or edit it. Without this list, they stay as they are.
	Teams *[]teams.Share `json:"teams"`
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
	notifier *notify.Notifier
}

// list retrieves the caller's saved jobs and the shared ones.
//
//	@Summary		List saved jobs.
//	@Description	Returns the caller's own saved jobs and those that are shared with everyone or the caller's teams, ordered by name.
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
	query := h.database.WithContext(c.Request.Context()).
		Preload("User").Preload("EditedBy").
		Where(teams.Visible(model.SharedJob, user.ID)).
		Order("lower(name), id")
	if jobs := middleware.TokenJobs(c); len(jobs) > 0 {
		query = query.Where("id IN ?", jobs)
	}
	err := query.Find(&templates).Error
	if err != nil {
		fail(c, "list", err)
		return
	}
	ids := make([]uint, len(templates))
	for i, template := range templates {
		ids[i] = template.ID
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedJob, ids...)
	if err != nil {
		fail(c, "list", err)
		return
	}
	jobs := make([]SavedJob, len(templates))
	for i, template := range templates {
		jobs[i] = toSavedJob(template, access)
	}
	c.JSON(http.StatusOK, jobs)
}

// get retrieves one saved job.
//
//	@Summary		Get a saved job.
//	@Description	Returns one of the caller's saved jobs, or one that others share with the caller, as the list has it.
//	@Tags			SavedJobs
//	@Produce		json
//	@Param			id	path		int	true	"Saved job ID"
//	@Success		200	{object}	SavedJob
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_jobs/{id} [get]
//	@Security		Bearer
func (h handler) get(c *gin.Context) {
	if _, template, access, ok := h.find(c); ok {
		c.JSON(http.StatusOK, toSavedJob(template, access))
	}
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
	template := model.JobTemplate{UserID: user.ID}
	if !h.checkNotify(c, user, input, template) || !h.check(c, user, input, template) {
		return
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedJob)
	if err != nil {
		fail(c, "create", err)
		return
	}
	sharing, ok := access.ShareFrom(c, 0, user.ID, false, input.Shared, input.Teams)
	if !ok {
		return
	}
	audit.From(c).Describe("%s%s", input.Name, sharing.Note)
	input.Apply(&template)
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("User", "EditedBy").Create(&template).Error; err != nil {
			return err
		}
		return teams.Save(tx, model.SharedJob, template.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "create", err)
		return
	}
	template.User = user
	h.answer(c, http.StatusCreated, user, template)
}

// update replaces a saved job.
//
//	@Summary		Replace a saved job.
//	@Description	The owner can change a saved job, and so can teams with the edit role. Superusers can also change shared ones. Only the owner and superusers can change with whom it is shared. Editors can only add credentials, inventories and jobs that they can use themselves. If someone other than the owner changes what the job runs, it only runs by hand until the owner saves it.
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
	user, template, access, ok := h.findEditable(c)
	if !ok {
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	// Whoever may edit the job can keep what they may not use themselves, but not add it.
	before := template
	if template.UserID == user.ID {
		before = model.JobTemplate{}
	}
	if !h.checkNotify(c, user, input, template) || !h.check(c, user, input, before) {
		return
	}
	sharing, ok := access.ShareFrom(c, template.ID, template.UserID, template.Shared, input.Shared, input.Teams)
	if !ok {
		return
	}
	old := contents(template)
	input.Apply(&template)
	switch {
	case template.UserID == user.ID:
		template.EditedByID, template.EditedBy = nil, nil
	case old != contents(template):
		template.EditedByID, template.EditedBy = &user.ID, &user
	}
	audit.From(c).Describe("%s%s", template.Name, sharing.Note)
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		err := tx.Omit("User", "EditedBy").
			Select("Name", "Description", "Job", "Playbook", "Steps", "Survey", "Notify", "Channels", "Overlap", "Shared", "EditedByID", "UpdatedAt").
			Updates(&template).Error
		if err != nil || sharing.Note == "" {
			return err
		}
		return teams.Save(tx, model.SharedJob, template.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "update", err)
		return
	}
	h.answer(c, http.StatusOK, user, template)
}

// contents is everything that decides what a job runs.
func contents(template model.JobTemplate) string {
	shown := toSavedJob(template, teams.Access{})
	encoded, _ := json.Marshal([]any{shown.Command, shown.Playbook, shown.Steps, shown.Survey})
	return string(encoded)
}

func (h handler) answer(c *gin.Context, status int, user model.AuthUser, template model.JobTemplate) {
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedJob, template.ID)
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(status, toSavedJob(template, access))
}

// check answers the request if the job names credentials, an inventory or other jobs that the user
// can't use. What the job had before is left alone. What only shows with the answers to the survey
// is checked when it starts.
func (h handler) check(c *gin.Context, user model.AuthUser, input Input, before model.JobTemplate) bool {
	ctx := c.Request.Context()
	playbook, known := input.Playbook, model.JobCommand{Tgt: before.Job.Tgt, TgtType: before.Job.TgtType}
	if before.Playbook != nil {
		known.Tgt, known.TgtType = before.Playbook.Tgt, before.Playbook.TgtType
	}
	problem, err := "", error(nil)
	if playbook != nil {
		added := *playbook
		if before.Playbook != nil {
			added.Credentials = slices.DeleteFunc(slices.Clone(added.Credentials), func(id uint) bool {
				return slices.Contains(before.Playbook.Credentials, id)
			})
		}
		if problem, err = runs.CheckCredentials(ctx, h.database, user, &added); problem != "" {
			problem = "Credentials: " + problem
		}
	}
	tgt, tgtType := input.Command.Tgt, input.Command.TgtType
	if playbook != nil {
		tgt, tgtType = playbook.Tgt, playbook.TgtType
	}
	switch {
	case err != nil || problem != "":
	case playbook != nil && playbook.InventoryID != 0 && playbook.TgtType != model.TargetInventory:
		problem = "A saved playbook gets its variables from the inventory that is its target."
	case len(input.Steps) > 0:
		problem, err = runs.CheckSteps(ctx, h.database, user, input.Steps, before.Steps)
	case tgt != known.Tgt || tgtType != known.TgtType:
		problem, err = runs.CheckTarget(ctx, h.database, user, input.Command, playbook, runs.ByHand)
	}
	if err != nil {
		fail(c, "check", err)
		return false
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return false
	}
	return true
}

// checkNotify answers the request if the job would tell a channel that doesn't exist.
func (h handler) checkNotify(c *gin.Context, user model.AuthUser, input Input, before model.JobTemplate) bool {
	if input.Notify == "" {
		return true
	}
	if problem := h.notifier.Check(user.Email, input.Notify, input.Channels, before.Channels); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return false
	}
	return true
}

// remove deletes a saved job.
//
//	@Summary		Delete a saved job.
//	@Description	Only the owner can delete a saved job, not teams with the edit role. Superusers can also delete shared ones.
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
	_, template, access, ok := h.findEditable(c)
	if !ok {
		return
	}
	if !access.CanManage(template.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner can delete this saved job.")
		return
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := teams.Remove(tx, model.SharedJob, template.ID); err != nil {
			return err
		}
		return tx.Delete(&model.JobTemplate{}, template.ID).Error
	})
	if err != nil {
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
		err = h.database.WithContext(c.Request.Context()).Where(teams.Visible(model.SharedJob, user.ID)).First(&template, id).Error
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
	problem, err = runs.ResolveTarget(c.Request.Context(), h.database, user, &command, playbook, runs.ByHand)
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

// find loads the requested job with its teams. One that the caller can't see looks like a missing one.
func (h handler) find(c *gin.Context) (model.AuthUser, model.JobTemplate, teams.Access, bool) {
	var template model.JobTemplate
	var access teams.Access
	user, ok := currentUser(c)
	if !ok {
		return user, template, access, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).
			Preload("User").Preload("EditedBy").
			Where(teams.Visible(model.SharedJob, user.ID)).
			First(&template, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if err == nil {
		audit.From(c).Describe("%s", template.Name)
		access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedJob, template.ID)
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Saved job not found.")
		return user, template, access, false
	case err != nil:
		fail(c, "load", err)
		return user, template, access, false
	}
	return user, template, access, true
}

// findEditable is find for jobs that the caller may change.
func (h handler) findEditable(c *gin.Context) (model.AuthUser, model.JobTemplate, teams.Access, bool) {
	user, template, access, ok := h.find(c)
	if ok && !access.CanEdit(template.ID, template.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner and teams with the edit role can change this saved job.")
		ok = false
	}
	return user, template, access, ok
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
	if message := input.Validate(); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return input, false
	}
	return input, true
}

// Validate returns what is wrong with a saved job, or an empty text. It doesn't look at what it names.
func (input Input) Validate() string {
	command := input.Command
	targeted := command.Client == "local" || command.Client == "ssh"
	switch {
	case input.Name == "":
		return "A name is required."
	case utf8.RuneCountInString(input.Name) > 255:
		return "The name can't be longer than 255 characters."
	case !slices.Contains([]string{"", model.OverlapAllow, model.OverlapRefuse, model.OverlapQueue}, input.Overlap):
		return "Overlap must be allow, refuse or queue."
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

// Apply puts everything but the teams into a stored job.
func (input Input) Apply(template *model.JobTemplate) {
	template.Name = input.Name
	template.Description = input.Description
	template.Shared = input.Shared
	template.Job, template.Playbook, template.Survey = input.Command, input.Playbook, input.Survey
	template.Steps = input.Steps
	if input.Notify != "" {
		template.Notify, template.Channels = input.Notify, input.Channels
	}
	if template.Notify == "" {
		template.Notify = model.NotifyNever
	}
	template.Overlap = cmp.Or(input.Overlap, template.Overlap, model.OverlapAllow)
	if input.Playbook != nil || len(input.Steps) > 0 {
		template.Job = model.JobCommand{}
	}
}

func toSavedJob(template model.JobTemplate, access teams.Access) SavedJob {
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
	if template.Channels == nil {
		template.Channels = []string{}
	}
	editedBy := ""
	if template.EditedBy != nil {
		editedBy = template.EditedBy.Username
	}
	return SavedJob{
		ID:          template.ID,
		Name:        template.Name,
		Description: template.Description,
		Command:     template.Job,
		Playbook:    template.Playbook,
		Steps:       template.Steps,
		Survey:      template.Survey,
		Notify:      template.Notify,
		Channels:    template.Channels,
		Overlap:     cmp.Or(template.Overlap, model.OverlapAllow),
		Shared:      template.Shared,
		Teams:       access.Shares(template.ID),
		EditedBy:    editedBy,
		Manageable:  access.CanManage(template.UserID),
		Owner:       template.User.Username,
		Editable:    access.CanEdit(template.ID, template.UserID),
		CreatedAt:   template.CreatedAt,
		UpdatedAt:   template.UpdatedAt,
	}
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" saved jobs", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" saved jobs.")
}
