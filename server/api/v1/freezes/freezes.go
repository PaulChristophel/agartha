// Package freezes lets superusers plan change freezes, and everyone see them.
package freezes

import (
	"errors"
	"fmt"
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
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	maxFreezes = 200
	maxExempt  = 200
)

// Input creates or changes a change freeze. It is either a single time, with StartsAt and EndsAt, or
// comes back, with Cron and Duration.
type Input struct {
	Name    string `json:"name" example:"End of the year"`
	Reason  string `json:"reason" example:"Nobody is there to fix things."`
	Enabled bool   `json:"enabled"`
	// StartsAt and EndsAt are empty for a freeze that comes back.
	StartsAt *time.Time `json:"starts_at"`
	EndsAt   *time.Time `json:"ends_at"`
	// Cron tells when a freeze that comes back begins each time. It is empty for a single one.
	Cron string `json:"cron" example:"0 6 * * 1-5"`
	// Duration is how many minutes a freeze that comes back lasts each time.
	Duration int    `json:"duration" example:"960"`
	TimeZone string `json:"time_zone" example:"Europe/Berlin"`
	// Skip tells that runs don't start at all rather than wait for the end.
	Skip bool `json:"skip"`
	// ExemptJobs are the IDs of saved jobs that go on as usual. Only superusers see them.
	ExemptJobs []uint `json:"exempt_jobs"`
}

// Freeze is a change freeze with how it stands now.
type Freeze struct {
	ID uint `json:"id"`
	Input
	Active bool `json:"active"`
	// ActiveUntil is set while the freeze is on.
	ActiveUntil *time.Time `json:"active_until"`
	// NextStart is when it begins next, if it does.
	NextStart *time.Time `json:"next_start"`
}

// Job is a saved job that can be exempt.
type Job struct {
	ID    uint   `json:"id" example:"12"`
	Name  string `json:"name" example:"Check disks"`
	Owner string `json:"owner" example:"alice"`
}

type handler struct{ database *gorm.DB }

// AddRoutes registers the change freezes. API tokens can't use them.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	h := handler{database: database}
	rg.GET("/freezes", h.list)
	admin := rg.Group("/freezes", middleware.AdministrationRequired())
	admin.GET("/jobs", h.jobs)
	admin.POST("", h.create)
	admin.PUT("/:id", h.update)
	admin.DELETE("/:id", h.remove)
}

// list retrieves the change freezes.
//
//	@Summary		List change freezes.
//	@Description	Returns the times in which Agartha starts nothing on its own, and whether they are on now. Everyone can see them, but only superusers see which jobs are exempt.
//	@Tags			Freezes
//	@Produce		json
//	@Success		200	{array}		Freeze
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/freezes [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
		return
	}
	var stored []model.ChangeFreeze
	if err := h.database.WithContext(c.Request.Context()).Order("lower(name), id").Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	now := time.Now()
	listed := make([]Freeze, len(stored))
	for i, freeze := range stored {
		listed[i] = toFreeze(freeze, now)
		if !user.IsSuperuser {
			listed[i].ExemptJobs = []uint{}
		}
	}
	c.JSON(http.StatusOK, listed)
}

// jobs lists the saved jobs that can be exempt.
//
//	@Summary		List all saved jobs by name.
//	@Description	For superusers. Returns the names and owners of all saved jobs, so that some of them can be exempt from a change freeze.
//	@Tags			Freezes
//	@Produce		json
//	@Success		200	{array}		Job
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/freezes/jobs [get]
//	@Security		Bearer
func (h handler) jobs(c *gin.Context) {
	jobs := []Job{}
	err := h.database.WithContext(c.Request.Context()).Model(&model.JobTemplate{}).
		Select("job_templates.id, job_templates.name, auth_user.username AS owner").
		Joins("JOIN auth_user ON auth_user.id = job_templates.user_id").
		Order("lower(job_templates.name), job_templates.id").Scan(&jobs).Error
	if err != nil {
		fail(c, "list the jobs for", err)
		return
	}
	c.JSON(http.StatusOK, jobs)
}

// create plans a change freeze.
//
//	@Summary		Plan a change freeze.
//	@Description	For superusers. While the freeze is on, runs of schedules, webhooks and API tokens wait for its end or don't start, and rollouts pause before their next step. Runs that someone starts by hand meanwhile go ahead.
//	@Tags			Freezes
//	@Accept			json
//	@Produce		json
//	@Param			freeze	body		Input	true	"The freeze"
//	@Success		201		{object}	Freeze
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/freezes [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	freeze, ok := h.read(c)
	if !ok {
		return
	}
	var count int64
	if err := h.database.WithContext(c.Request.Context()).Model(&model.ChangeFreeze{}).Count(&count).Error; err != nil {
		fail(c, "store", err)
		return
	}
	if count >= maxFreezes {
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("There are %d change freezes already. Delete old ones first.", maxFreezes))
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Create(&freeze).Error; err != nil {
		fail(c, "store", err)
		return
	}
	c.JSON(http.StatusCreated, toFreeze(freeze, time.Now()))
}

// update changes a change freeze.
//
//	@Summary		Change a change freeze.
//	@Description	For superusers. Runs that wait for the freeze follow the change within seconds.
//	@Tags			Freezes
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int		true	"Freeze ID"
//	@Param			freeze	body		Input	true	"The freeze"
//	@Success		200		{object}	Freeze
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/freezes/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	before, ok := h.find(c)
	if !ok {
		return
	}
	freeze, ok := h.read(c)
	if !ok {
		return
	}
	freeze.ID, freeze.CreatedAt, freeze.UpdatedAt = before.ID, before.CreatedAt, time.Now()
	err := h.database.WithContext(c.Request.Context()).Model(&freeze).
		Select("Name", "Reason", "Enabled", "StartsAt", "EndsAt", "Cron", "Duration", "TimeZone", "Skip", "ExemptJobs", "UpdatedAt").
		Updates(&freeze).Error
	if err != nil {
		fail(c, "change", err)
		return
	}
	c.JSON(http.StatusOK, toFreeze(freeze, time.Now()))
}

// remove deletes a change freeze.
//
//	@Summary		Delete a change freeze.
//	@Description	For superusers. Runs that wait for it start within seconds, unless something else holds them back.
//	@Tags			Freezes
//	@Param			id	path	int	true	"Freeze ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/freezes/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	freeze, ok := h.find(c)
	if !ok {
		return
	}
	audit.From(c).Describe("%s", freeze.Name)
	if err := h.database.WithContext(c.Request.Context()).Delete(&model.ChangeFreeze{}, freeze.ID).Error; err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h handler) read(c *gin.Context) (model.ChangeFreeze, bool) {
	var input Input
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The change freeze is not valid JSON.")
		return model.ChangeFreeze{}, false
	}
	exempt := append([]uint{}, input.ExemptJobs...)
	slices.Sort(exempt)
	freeze := model.ChangeFreeze{
		Name: strings.TrimSpace(input.Name), Reason: strings.TrimSpace(input.Reason), Enabled: input.Enabled,
		StartsAt: input.StartsAt, EndsAt: input.EndsAt, Cron: strings.Join(strings.Fields(input.Cron), " "), Duration: input.Duration,
		TimeZone: input.TimeZone, Skip: input.Skip, ExemptJobs: slices.Compact(exempt),
	}
	problem := ""
	switch {
	case freeze.Name == "" || utf8.RuneCountInString(freeze.Name) > 100:
		problem = "A name with at most 100 characters is required."
	case utf8.RuneCountInString(freeze.Reason) > 1000:
		problem = "The reason can have at most 1000 characters."
	case len(freeze.ExemptJobs) > maxExempt:
		problem = fmt.Sprintf("At most %d saved jobs can be exempt.", maxExempt)
	default:
		problem = runs.ValidateFreeze(freeze, time.Now())
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return freeze, false
	}
	state := ""
	if !freeze.Enabled {
		state = ", off"
	}
	audit.From(c).Describe("%s, %s%s", freeze.Name, when(freeze), state)
	return freeze, true
}

// when describes the times of a freeze for the audit log.
func when(freeze model.ChangeFreeze) string {
	if freeze.Cron != "" {
		return fmt.Sprintf("%s for %d minutes (%s)", freeze.Cron, freeze.Duration, freeze.TimeZone)
	}
	return freeze.StartsAt.UTC().Format(time.RFC3339) + " to " + freeze.EndsAt.UTC().Format(time.RFC3339)
}

func (h handler) find(c *gin.Context) (model.ChangeFreeze, bool) {
	var freeze model.ChangeFreeze
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).First(&freeze, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Change freeze not found.")
		return freeze, false
	case err != nil:
		fail(c, "load", err)
		return freeze, false
	}
	return freeze, true
}

func toFreeze(freeze model.ChangeFreeze, now time.Time) Freeze {
	shown := Freeze{ID: freeze.ID, NextStart: runs.NextFreeze(freeze, now),
		Name: freeze.Name, Reason: freeze.Reason, Enabled: freeze.Enabled, StartsAt: freeze.StartsAt, EndsAt: freeze.EndsAt,
		Cron: freeze.Cron, Duration: freeze.Duration, TimeZone: freeze.TimeZone, Skip: freeze.Skip, ExemptJobs: append([]uint{}, freeze.ExemptJobs...)}
	if _, until, on := runs.FreezePeriod(freeze, now); on {
		shown.Active, shown.ActiveUntil = true, &until
	}
	return shown
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" change freezes", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" change freezes.")
}
