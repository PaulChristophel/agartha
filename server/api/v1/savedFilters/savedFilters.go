// Package savedFilters stores filters of the pages with lists, so that users can apply them again and
// share them. They only choose what a page asks for. What it shows is still up to the permissions of
// whoever opens it.
package savedFilters

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	maxBodySize = 64 << 10
	maxName     = 100
	// maxQuery is about what browsers and proxies accept as an address.
	maxQuery = 8000
)

var pages = []string{"jobs", "returns", "events", "minions", "conformity"}

// SavedFilter is a named set of filters as the API returns it.
type SavedFilter struct {
	ID     uint          `json:"id"`
	Page   string        `json:"page" example:"returns"`
	Name   string        `json:"name" example:"Failed gtad runs"`
	Query  string        `json:"query" example:"args=gtad&success=false"`
	Shared bool          `json:"shared"`
	Teams  []teams.Share `json:"teams"`
	Owner  string        `json:"owner" example:"megadude"`
	// Editable tells whether the caller may change it.
	Editable bool `json:"editable"`
	// Manageable tells whether the caller may delete and share it.
	Manageable bool `json:"manageable"`
}

// Input is what a client sends to create or replace a saved filter.
type Input struct {
	// Page can't be changed later.
	Page   string `json:"page" enums:"jobs,returns,events,minions,conformity"`
	Name   string `json:"name" example:"Failed gtad runs"`
	Query  string `json:"query" example:"args=gtad&success=false"`
	Shared bool   `json:"shared"`
	// Teams that may use or edit it. Without this list, they stay as they are.
	Teams *[]teams.Share `json:"teams"`
}

type handler struct {
	database *gorm.DB
}

// AddRoutes registers the saved filters with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	h := handler{database: database}
	rg.GET("/saved_filters", h.list)
	rg.POST("/saved_filters", h.create)
	rg.PUT("/saved_filters/:id", h.update)
	rg.DELETE("/saved_filters/:id", h.remove)
}

// list retrieves the saved filters of a page.
//
//	@Summary		List saved filters.
//	@Description	Returns the caller's own saved filters and those that are shared with everyone or the caller's teams, ordered by name.
//	@Tags			SavedFilters
//	@Produce		json
//	@Param			page	query		string	false	"Only those of this page"	Enums(jobs, returns, events, minions, conformity)
//	@Success		200		{array}		SavedFilter
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_filters [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	query := h.database.WithContext(c.Request.Context()).Preload("User").
		Where(teams.Visible(model.SharedFilter, user.ID))
	if page := c.Query("page"); page != "" {
		query = query.Where("page = ?", page)
	}
	var stored []model.SavedFilter
	if err := query.Order("lower(name), id").Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	ids := make([]uint, len(stored))
	for i, filter := range stored {
		ids[i] = filter.ID
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedFilter, ids...)
	if err != nil {
		fail(c, "list", err)
		return
	}
	filters := make([]SavedFilter, len(stored))
	for i, filter := range stored {
		filters[i] = toSavedFilter(filter, access)
	}
	c.JSON(http.StatusOK, filters)
}

// create saves filters.
//
//	@Summary		Save filters.
//	@Description	Stores the filters of a page under a name.
//	@Tags			SavedFilters
//	@Accept			json
//	@Produce		json
//	@Param			filter	body		Input	true	"Filters to save"
//	@Success		201		{object}	SavedFilter
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_filters [post]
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
	if !slices.Contains(pages, input.Page) {
		httputil.NewError(c, http.StatusBadRequest, "The page must be one of "+strings.Join(pages, ", ")+".")
		return
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedFilter)
	if err != nil {
		fail(c, "create", err)
		return
	}
	sharing, ok := access.ShareFrom(c, 0, user.ID, false, input.Shared, input.Teams)
	if !ok {
		return
	}
	audit.From(c).Describe("%s%s", input.Name, sharing.Note)
	filter := model.SavedFilter{UserID: user.ID, Page: input.Page, Name: input.Name, Query: input.Query, Shared: input.Shared}
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("User").Create(&filter).Error; err != nil {
			return err
		}
		return teams.Save(tx, model.SharedFilter, filter.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "create", err)
		return
	}
	filter.User = user
	h.answer(c, http.StatusCreated, user, filter)
}

// update replaces a saved filter.
//
//	@Summary		Replace a saved filter.
//	@Description	The owner, superusers and teams with the edit role can change it. Only the owner and superusers can change with whom it is shared. It stays on the page that it was saved for.
//	@Tags			SavedFilters
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int		true	"Saved filter ID"
//	@Param			filter	body		Input	true	"New contents"
//	@Success		200		{object}	SavedFilter
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_filters/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, filter, access, ok := h.find(c)
	if !ok {
		return
	}
	if !access.CanEdit(filter.ID, filter.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner and teams with the edit role can change this filter.")
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	sharing, ok := access.ShareFrom(c, filter.ID, filter.UserID, filter.Shared, input.Shared, input.Teams)
	if !ok {
		return
	}
	filter.Name, filter.Query, filter.Shared = input.Name, input.Query, input.Shared
	audit.From(c).Describe("%s%s", filter.Name, sharing.Note)
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		err := tx.Omit("User").Select("Name", "Query", "Shared", "UpdatedAt").Updates(&filter).Error
		if err != nil || sharing.Note == "" {
			return err
		}
		return teams.Save(tx, model.SharedFilter, filter.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "update", err)
		return
	}
	h.answer(c, http.StatusOK, user, filter)
}

// remove deletes a saved filter.
//
//	@Summary		Delete a saved filter.
//	@Description	Only the owner and superusers can delete it, not teams with the edit role.
//	@Tags			SavedFilters
//	@Param			id	path	int	true	"Saved filter ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/saved_filters/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	_, filter, access, ok := h.find(c)
	if !ok {
		return
	}
	if !access.CanManage(filter.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner can delete this filter.")
		return
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := teams.Remove(tx, model.SharedFilter, filter.ID); err != nil {
			return err
		}
		return tx.Delete(&model.SavedFilter{}, filter.ID).Error
	})
	if err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// find loads the requested filter. One that the caller can't see looks like a missing one.
func (h handler) find(c *gin.Context) (model.AuthUser, model.SavedFilter, teams.Access, bool) {
	var filter model.SavedFilter
	var access teams.Access
	user, ok := currentUser(c)
	if !ok {
		return user, filter, access, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).Preload("User").
			Where(teams.Visible(model.SharedFilter, user.ID)).First(&filter, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Saved filter not found.")
		return user, filter, access, false
	}
	if err == nil {
		audit.From(c).Describe("%s", filter.Name)
		access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedFilter, filter.ID)
	}
	if err != nil {
		fail(c, "load", err)
		return user, filter, access, false
	}
	return user, filter, access, true
}

func (h handler) answer(c *gin.Context, status int, user model.AuthUser, filter model.SavedFilter) {
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedFilter, filter.ID)
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(status, toSavedFilter(filter, access))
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
		httputil.NewError(c, http.StatusBadRequest, "The saved filter is not valid JSON or is larger than 64 KB.")
		return input, false
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Query = strings.TrimPrefix(input.Query, "?")
	if message := input.validate(); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return input, false
	}
	return input, true
}

func (input Input) validate() string {
	values, err := url.ParseQuery(input.Query)
	switch {
	case input.Name == "":
		return "A name is required."
	case utf8.RuneCountInString(input.Name) > maxName:
		return "The name can't be longer than 100 characters."
	case len(input.Query) > maxQuery:
		return "The filters are too long to save."
	case err != nil:
		return "The filters must be written like the query of an address."
	case len(values) == 0:
		return "There are no filters to save."
	}
	return ""
}

func toSavedFilter(filter model.SavedFilter, access teams.Access) SavedFilter {
	return SavedFilter{
		ID:         filter.ID,
		Page:       filter.Page,
		Name:       filter.Name,
		Query:      filter.Query,
		Shared:     filter.Shared,
		Teams:      access.Shares(filter.ID),
		Owner:      filter.User.Username,
		Editable:   access.CanEdit(filter.ID, filter.UserID),
		Manageable: access.CanManage(filter.UserID),
	}
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" saved filters", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" saved filters.")
}
