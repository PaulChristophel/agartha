// Package tokens lets users create and revoke API tokens for scripts.
package tokens

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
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
	maxTokens  = 50
	maxJobs    = 100
	prefixSize = 8
)

// Token is an API token as the API lists it. The token itself shows only once.
type Token struct {
	ID         uint       `json:"id"`
	Name       string     `json:"name" example:"Deploy pipeline"`
	Prefix     string     `json:"prefix" example:"agt_Xk3v9QaZ"`
	Owner      string     `json:"owner"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	// Access is run for a token that starts and follows jobs, read for one that only reads, or actions
	// for one that can only do what Actions lists.
	Access string `json:"access" example:"run" enums:"run,read,actions"`
	// Actions are what a token with the access actions can do.
	Actions []string `json:"actions" example:"key.list,key.delete" enums:"key.list,key.accept,key.reject,key.delete,cache.read,cache.delete"`
	// SavedJobIDs are the only saved jobs that the token can start and follow, if there are any.
	SavedJobIDs []uint `json:"saved_job_ids"`
	// Pillar tells whether a token that reads can also read the pillar of minions.
	Pillar bool `json:"pillar"`
}

// Created is a new token with its secret.
type Created struct {
	Token
	// Secret is the token to send as "Authorization: Bearer <secret>". It can't be shown again.
	Secret string `json:"token" example:"agt_Xk3v9QaZ..."`
}

// Input names a new token.
type Input struct {
	Name string `json:"name" example:"Deploy pipeline"`
	// Days until the token expires, or 0 for a token that doesn't expire, if the server allows that.
	Days int `json:"days" example:"90"`
	// Access is run, which is the default, to start and follow jobs, or read to read minions, returns,
	// conformity, jobs, runs, saved jobs and schedules, or actions to do only what Actions lists.
	Access string `json:"access" example:"run" enums:"run,read,actions"`
	// Actions are what a token with the access actions can do. Its owner also needs Salt's permission
	// for the same.
	Actions []string `json:"actions" example:"key.list,key.delete" enums:"key.list,key.accept,key.reject,key.delete,cache.read,cache.delete"`
	// UserID is the service account that gets the token, instead of the caller. Only superusers can
	// set it, and only with the access actions or for chosen saved jobs that the account can use.
	UserID uint `json:"user_id" example:"0"`
	// SavedJobIDs limits a token with the access run to these saved jobs.
	SavedJobIDs []uint `json:"saved_job_ids"`
	// Pillar lets a token with the access read also read the pillar of minions, which often holds secrets.
	Pillar bool `json:"pillar"`
}

// Job is a saved job that a token can be limited to.
type Job struct {
	ID   uint   `json:"id" example:"12"`
	Name string `json:"name" example:"Deploy"`
}

// Limits tell how long new tokens may last.
type Limits struct {
	// MaxDays is the longest that a token lasts, or 0 if tokens may last without end.
	MaxDays int `json:"max_days" example:"365"`
	// DefaultDays is the lifetime to suggest, or 0 for no end.
	DefaultDays int `json:"default_days" example:"90"`
}

type handler struct {
	database *gorm.DB
	// options returns the limits as they are now, because superusers can change them.
	options func() config.APITokenOptions
}

// AddRoutes registers the token routes. API tokens can't use them.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, options func() config.APITokenOptions) {
	h := handler{database: database, options: options}
	rg.GET("/tokens/limits", h.limits)
	rg.GET("/tokens/jobs", h.jobs)
	rg.GET("/tokens", h.list)
	rg.POST("/tokens", h.create)
	rg.DELETE("/tokens/:id", h.remove)
}

// limits tells how long new tokens may last.
//
//	@Summary		Get the limits of API tokens.
//	@Description	Returns the longest lifetime that the server allows for new API tokens, and the one to suggest.
//	@Tags			Tokens
//	@Produce		json
//	@Success		200	{object}	Limits
//	@Failure		401	{object}	httputil.HTTPError401
//	@Router			/api/v1/tokens/limits [get]
//	@Security		Bearer
func (h handler) limits(c *gin.Context) {
	options := h.options()
	c.JSON(http.StatusOK, Limits{MaxDays: options.MaxDays, DefaultDays: options.DefaultDays})
}

// jobs lists what a token for a service account can be limited to.
//
//	@Summary		List the saved jobs of a service account.
//	@Description	Returns the names of the saved jobs that a service account can use, its own and those shared with it, so that superusers can create a token for some of them.
//	@Tags			Tokens
//	@Produce		json
//	@Param			user_id	query		int	true	"The service account"
//	@Success		200		{array}		Job
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/tokens/jobs [get]
//	@Security		Bearer
func (h handler) jobs(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	if !user.IsSuperuser {
		httputil.NewError(c, http.StatusForbidden, "Only superusers can create tokens for others.")
		return
	}
	id, err := strconv.ParseUint(c.Query("user_id"), 10, 63)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The service account is not valid.")
		return
	}
	owner, ok := h.serviceAccount(c, uint(id))
	if !ok {
		return
	}
	jobs := []Job{}
	if err := h.database.WithContext(c.Request.Context()).Model(&model.JobTemplate{}).
		Where(teams.Visible(model.SharedJob, owner.ID)).Order("lower(name), id").Find(&jobs).Error; err != nil {
		fail(c, "list the saved jobs for", err)
		return
	}
	c.JSON(http.StatusOK, jobs)
}

// list retrieves API tokens.
//
//	@Summary		List API tokens.
//	@Description	Returns the caller's API tokens. Superusers get those of all users with all=true.
//	@Tags			Tokens
//	@Produce		json
//	@Param			all	query		bool	false	"The tokens of all users, for superusers"
//	@Success		200	{array}		Token
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/tokens [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	query := h.database.WithContext(c.Request.Context()).Preload("User").Order("id DESC")
	if c.Query("all") == "true" {
		if !user.IsSuperuser {
			httputil.NewError(c, http.StatusForbidden, "Only superusers can see the tokens of others.")
			return
		}
	} else {
		query = query.Where("user_id = ?", user.ID)
	}
	var stored []model.APIToken
	if err := query.Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	listed := make([]Token, len(stored))
	for i, token := range stored {
		listed[i] = toToken(token)
	}
	c.JSON(http.StatusOK, listed)
}

// create makes an API token.
//
//	@Summary		Create an API token.
//	@Description	Creates a token with which scripts can list saved jobs and schedules, start jobs and follow them as the caller, with the caller's Salt permissions at that time. It can be limited to chosen saved jobs, to reading, where pillar has to be allowed too, or to chosen actions on minion keys and the cache. Superusers can create tokens for chosen saved jobs or actions for service accounts. The answer holds the token, which can't be shown again.
//	@Tags			Tokens
//	@Accept			json
//	@Produce		json
//	@Param			token	body		Input	true	"Name and lifetime"
//	@Success		201		{object}	Created
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/tokens [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var input Input
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The token is not valid JSON.")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	limits := h.options()
	switch {
	case input.Name == "" || utf8.RuneCountInString(input.Name) > 100:
		httputil.NewError(c, http.StatusBadRequest, "A name with at most 100 characters is required.")
		return
	case limits.MaxDays > 0 && (input.Days < 1 || input.Days > limits.MaxDays):
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("A token lasts between 1 and %d days.", limits.MaxDays))
		return
	case input.Days < 0 || input.Days > config.MaxAPITokenDays:
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("A token lasts between 1 and %d days, or 0 for no end.", config.MaxAPITokenDays))
		return
	}
	if input.Access == "" {
		input.Access = model.TokenRuns
	}
	slices.Sort(input.SavedJobIDs)
	input.SavedJobIDs = slices.Compact(input.SavedJobIDs)
	switch {
	case input.Access != model.TokenRuns && input.Access != model.TokenReads && input.Access != model.TokenActs:
		httputil.NewError(c, http.StatusBadRequest, "The access is run, read or actions.")
		return
	case (input.Access == model.TokenActs) != (len(input.Actions) > 0):
		httputil.NewError(c, http.StatusBadRequest, "Actions belong to the access actions, which needs at least one.")
		return
	case slices.ContainsFunc(input.Actions, func(action string) bool { return !slices.Contains(model.TokenActions, action) }):
		httputil.NewError(c, http.StatusBadRequest, "The actions are "+strings.Join(model.TokenActions, ", ")+".")
		return
	case input.UserID != 0 && input.UserID != user.ID && !user.IsSuperuser:
		httputil.NewError(c, http.StatusForbidden, "Only superusers can create tokens for others.")
		return
	case input.UserID != 0 && input.UserID != user.ID && input.Access != model.TokenActs && (input.Access != model.TokenRuns || len(input.SavedJobIDs) == 0):
		httputil.NewError(c, http.StatusBadRequest, "Tokens for others are only for chosen saved jobs or actions.")
		return
	case input.Access != model.TokenRuns && len(input.SavedJobIDs) > 0:
		httputil.NewError(c, http.StatusBadRequest, "Only tokens that run jobs can be limited to saved jobs.")
		return
	case input.Pillar && input.Access != model.TokenReads:
		httputil.NewError(c, http.StatusBadRequest, "Only tokens that read can read pillar.")
		return
	case len(input.SavedJobIDs) > maxJobs:
		httputil.NewError(c, http.StatusBadRequest, "A token can be limited to at most 100 saved jobs.")
		return
	}
	// In the order in which they show, and each once.
	actions := []string{}
	for _, action := range model.TokenActions {
		if slices.Contains(input.Actions, action) {
			actions = append(actions, action)
		}
	}
	owner := user
	if input.UserID != 0 && input.UserID != user.ID {
		if owner, ok = h.serviceAccount(c, input.UserID); !ok {
			return
		}
	}
	named := input.Name
	if owner.ID != user.ID {
		named += " for " + owner.Username
	}
	switch {
	case input.Access == model.TokenActs:
		audit.From(c).Describe("%s, only %s", named, strings.Join(actions, ", "))
	case input.Pillar:
		audit.From(c).Describe("%s, only reads, with pillar", input.Name)
	case input.Access == model.TokenReads:
		audit.From(c).Describe("%s, only reads", input.Name)
	case len(input.SavedJobIDs) > 0:
		audit.From(c).Describe("%s, only saved jobs %s", named, strings.Trim(fmt.Sprint(input.SavedJobIDs), "[]"))
	default:
		audit.From(c).Describe("%s", input.Name)
	}
	if len(input.SavedJobIDs) > 0 {
		var visible int64
		if err := h.database.WithContext(c.Request.Context()).Model(&model.JobTemplate{}).
			Where(teams.Visible(model.SharedJob, owner.ID)).Where("id IN ?", input.SavedJobIDs).Count(&visible).Error; err != nil {
			fail(c, "create", err)
			return
		}
		if visible != int64(len(input.SavedJobIDs)) && owner.ID != user.ID {
			httputil.NewError(c, http.StatusBadRequest, "One of the saved jobs doesn't exist or isn't shared with "+owner.Username+".")
			return
		}
		if visible != int64(len(input.SavedJobIDs)) {
			httputil.NewError(c, http.StatusBadRequest, "One of the saved jobs doesn't exist.")
			return
		}
	}
	var count int64
	if err := h.database.WithContext(c.Request.Context()).Model(&model.APIToken{}).Where("user_id = ?", owner.ID).Count(&count).Error; err != nil {
		fail(c, "create", err)
		return
	}
	if count >= maxTokens {
		httputil.NewError(c, http.StatusBadRequest, owner.Username+" has 50 tokens already. Revoke some first.")
		return
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		fail(c, "create", err)
		return
	}
	secret := middleware.APITokenPrefix + base64.RawURLEncoding.EncodeToString(random)
	token := model.APIToken{
		UserID: owner.ID, User: owner, Name: input.Name, Prefix: secret[:len(middleware.APITokenPrefix)+prefixSize],
		Hash: middleware.HashAPIToken(secret), CreatedAt: time.Now(),
		Access: input.Access, SavedJobIDs: input.SavedJobIDs, Actions: actions, Pillar: input.Pillar,
	}
	if input.Days > 0 {
		expires := token.CreatedAt.AddDate(0, 0, input.Days)
		token.ExpiresAt = &expires
	}
	if err := h.database.WithContext(c.Request.Context()).Omit("User").Create(&token).Error; err != nil {
		fail(c, "create", err)
		return
	}
	c.JSON(http.StatusCreated, Created{Token: toToken(token), Secret: secret})
}

// serviceAccount loads the account that a superuser creates a token for. If it can't have one, this
// has answered.
func (h handler) serviceAccount(c *gin.Context, id uint) (model.AuthUser, bool) {
	var owner model.AuthUser
	database := h.database.WithContext(c.Request.Context())
	err := database.Where("two_factor_exempt AND is_active AND NOT is_superuser AND NOT is_staff").First(&owner, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusBadRequest, "Only active service accounts can get tokens from superusers.")
		return owner, false
	}
	if err != nil {
		fail(c, "create", err)
		return owner, false
	}
	// Salt checks sign-ins against what the first one stored.
	var settings int64
	if err := database.Model(&model.UserSettings{}).Where("user_id = ?", id).Count(&settings).Error; err != nil {
		fail(c, "create", err)
		return owner, false
	}
	if settings == 0 {
		httputil.NewError(c, http.StatusBadRequest, owner.Username+" has to sign in to Agartha once first.")
		return owner, false
	}
	return owner, true
}

// remove revokes an API token.
//
//	@Summary		Revoke an API token.
//	@Description	Revokes one of the caller's tokens right away. Superusers can revoke the tokens of all users.
//	@Tags			Tokens
//	@Param			id	path	int	true	"Token ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/tokens/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var token model.APIToken
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		query := h.database.WithContext(c.Request.Context()).Preload("User")
		if !user.IsSuperuser {
			query = query.Where("user_id = ?", user.ID)
		}
		err = query.First(&token, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Token not found.")
		return
	case err != nil:
		fail(c, "revoke", err)
		return
	}
	audit.From(c).Describe("%s of %s", token.Name, token.User.Username)
	if err := h.database.WithContext(c.Request.Context()).Delete(&model.APIToken{}, token.ID).Error; err != nil {
		fail(c, "revoke", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func toToken(token model.APIToken) Token {
	return Token{
		ID: token.ID, Name: token.Name, Prefix: token.Prefix, Owner: token.User.Username,
		CreatedAt: token.CreatedAt, LastUsedAt: token.LastUsedAt, ExpiresAt: token.ExpiresAt,
		Access: token.Access, SavedJobIDs: append([]uint{}, token.SavedJobIDs...), Pillar: token.Pillar,
		Actions: append([]string{}, token.Actions...),
	}
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" API tokens", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" API tokens.")
}
