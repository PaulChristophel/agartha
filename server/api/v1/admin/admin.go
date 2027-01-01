// Package admin serves what superusers manage: the users, the settings and the state of Agartha.
package admin

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/PaulChristophel/agartha/server/twofactor"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// User is an account as superusers see it.
type User struct {
	ID          uint       `json:"id"`
	Username    string     `json:"username" example:"jdoe"`
	Name        string     `json:"name" example:"Jane Doe"`
	Email       string     `json:"email"`
	IsSuperuser bool       `json:"is_superuser"`
	IsActive    bool       `json:"is_active"`
	LastLogin   *time.Time `json:"last_login"`
	DateJoined  time.Time  `json:"date_joined"`
	// Teams counts the teams that the user was added to by hand.
	Teams int `json:"teams"`
	// TwoFactor tells whether the user has a second factor.
	TwoFactor bool `json:"two_factor"`
	// TwoFactorExempt marks a service account, which never needs a second factor.
	TwoFactorExempt bool `json:"two_factor_exempt"`
	// TokensOnly tells whether a service account can only use its API tokens and not sign in.
	TokensOnly bool `json:"tokens_only"`
}

// UserInput changes what a user may do. A missing field stays as it is.
type UserInput struct {
	IsSuperuser *bool `json:"is_superuser"`
	IsActive    *bool `json:"is_active"`
	// TwoFactorExempt lets a service account sign in with its password alone if
	// auth.require_two_factor is all. Superusers and staff can't have it.
	TwoFactorExempt *bool `json:"two_factor_exempt"`
	// TokensOnly keeps a service account from signing in, and ends its sessions. Its API tokens go on
	// working.
	TokensOnly *bool `json:"tokens_only"`
}

// Status tells whether Agartha's parts work.
type Status struct {
	// Migration is the version of the database's SQL migrations.
	Migration int  `json:"migration"`
	Dirty     bool `json:"dirty"`
	// Outdated tells that "agartha migrate" has to run, because this version of Agartha needs a newer
	// database.
	Outdated bool `json:"outdated"`
	// Missing are the tables and columns that the database lacks.
	Missing []string `json:"missing" example:"change_freezes"`
	// Salt is empty if salt-api answered, and otherwise why it didn't.
	Salt       string `json:"salt"`
	SaltURL    string `json:"salt_url"`
	Users      int64  `json:"users"`
	Active     int64  `json:"active"`
	Superusers int64  `json:"superusers"`
}

type handler struct {
	database *gorm.DB
	salt     config.SaltOptions
	tables   config.SaltDBTables
	client   *http.Client
}

func newHandler(database *gorm.DB, salt config.SaltOptions, tables config.SaltDBTables) handler {
	return handler{database: database, salt: salt, tables: tables, client: &http.Client{
		// Commands don't follow redirects either, and salt.insecure must not reach another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     saltapi.NewTransport(salt),
		Timeout:       5 * time.Second,
	}}
}

// AddRoutes registers the administration, for superusers only.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, salt config.SaltOptions, tables config.SaltDBTables) {
	h := newHandler(database, salt, tables)
	group := rg.Group("/admin", middleware.AdministrationRequired())
	group.GET("/users", h.users)
	group.PUT("/users/:id", h.update)
	group.DELETE("/users/:id/two_factor", h.resetTwoFactor)
	group.GET("/settings", h.settings)
	group.PUT("/settings/:key", h.changeSetting)
	group.DELETE("/settings/:key", h.resetSetting)
	group.GET("/status", h.status)
	group.GET("/storage", h.storage)
}

// users lists every account.
//
//	@Summary		List users.
//	@Description	Returns every account that has signed in to Agartha, for superusers.
//	@Tags			Administration
//	@Produce		json
//	@Success		200	{array}		User
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/admin/users [get]
//	@Security		Bearer
func (h handler) users(c *gin.Context) {
	var stored []model.AuthUser
	database := h.database.WithContext(c.Request.Context())
	if err := database.Order("lower(username)").Find(&stored).Error; err != nil {
		fail(c, "load users", err)
		return
	}
	var counts []struct {
		UserID uint
		Count  int
	}
	if err := database.Model(&model.TeamMember{}).Select("user_id, count(*) AS count").Group("user_id").Scan(&counts).Error; err != nil {
		fail(c, "load users", err)
		return
	}
	teams := map[uint]int{}
	for _, count := range counts {
		teams[count.UserID] = count.Count
	}
	var enabled []uint
	if err := database.Model(&model.TwoFactor{}).Where("enabled_at IS NOT NULL").Pluck("user_id", &enabled).Error; err != nil {
		fail(c, "load users", err)
		return
	}
	users := make([]User, len(stored))
	for i, user := range stored {
		users[i] = toUser(user, teams[user.ID], slices.Contains(enabled, user.ID))
	}
	c.JSON(http.StatusOK, users)
}

// update changes whether a user is a superuser or may sign in.
//
//	@Summary		Change a user.
//	@Description	Makes a user a superuser or not, or lets them sign in or not, or marks a service account that needs no second factor. A service account can also be limited to API tokens, which ends its sessions. Superusers can't change themselves, and the last active superuser stays one. A user who may not sign in can't use Agartha, its API tokens or webhooks any more; Salt tokens that Salt issued before keep working until they expire.
//	@Tags			Administration
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int			true	"User ID"
//	@Param			user	body		UserInput	true	"What to change"
//	@Success		200		{object}	User
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		409		{object}	httputil.HTTPError
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/admin/users/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	me, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err != nil {
		httputil.NewError(c, http.StatusNotFound, "User not found.")
		return
	}
	var input UserInput
	if err := c.ShouldBindJSON(&input); err != nil || (input.IsSuperuser == nil && input.IsActive == nil && input.TwoFactorExempt == nil && input.TokensOnly == nil) {
		httputil.NewError(c, http.StatusBadRequest, "Send is_superuser, is_active, two_factor_exempt or tokens_only.")
		return
	}
	if uint(id) == me.ID {
		httputil.NewError(c, http.StatusForbidden, "You can't change your own account. Ask another superuser.")
		return
	}
	var user model.AuthUser
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, id).Error; err != nil {
			return err
		}
		changes := map[string]any{}
		var said []string
		if input.IsSuperuser != nil && *input.IsSuperuser != user.IsSuperuser {
			changes["is_superuser"] = *input.IsSuperuser
			said = append(said, map[bool]string{true: "made a superuser", false: "no longer a superuser"}[*input.IsSuperuser])
		}
		if input.IsActive != nil && *input.IsActive != user.IsActive {
			changes["is_active"] = *input.IsActive
			said = append(said, map[bool]string{true: "may sign in", false: "may not sign in"}[*input.IsActive])
		}
		if input.TwoFactorExempt != nil && *input.TwoFactorExempt != user.TwoFactorExempt {
			changes["two_factor_exempt"] = *input.TwoFactorExempt
			said = append(said, map[bool]string{true: "a service account that needs no second factor", false: "no longer a service account"}[*input.TwoFactorExempt])
		}
		if input.TokensOnly != nil && *input.TokensOnly != user.TokensOnly {
			changes["tokens_only"] = *input.TokensOnly
			said = append(said, map[bool]string{true: "can only use API tokens", false: "may sign in without an API token"}[*input.TokensOnly])
		}
		superuser, exempt, tokensOnly := user.IsSuperuser, user.TwoFactorExempt, user.TokensOnly
		if input.TokensOnly != nil {
			tokensOnly = *input.TokensOnly
		}
		if input.IsSuperuser != nil {
			superuser = *input.IsSuperuser
		}
		if input.TwoFactorExempt != nil {
			exempt = *input.TwoFactorExempt
		}
		if exempt && (superuser || user.IsStaff) && len(changes) > 0 {
			audit.From(c).Describe("%s: %s", user.Username, strings.Join(said, ", "))
			return errPowerful
		}
		if tokensOnly && !exempt && len(changes) > 0 {
			audit.From(c).Describe("%s: %s", user.Username, strings.Join(said, ", "))
			return errNoService
		}
		if len(changes) == 0 {
			audit.From(c).Describe("%s: no change", user.Username)
			return nil
		}
		audit.From(c).Describe("%s: %s", user.Username, strings.Join(said, ", "))
		losing := user.IsSuperuser && user.IsActive &&
			((input.IsSuperuser != nil && !*input.IsSuperuser) || (input.IsActive != nil && !*input.IsActive))
		if losing {
			var others int64
			// Lock the superusers, so that two requests can't remove the last two at once.
			if err := tx.Raw("SELECT count(*) FROM (SELECT id FROM auth_user WHERE is_superuser AND is_active AND id <> ? FOR UPDATE) s", user.ID).
				Scan(&others).Error; err != nil {
				return err
			}
			if others == 0 {
				return errLast
			}
		}
		if err := tx.Model(&user).Updates(changes).Error; err != nil {
			return err
		}
		if changes["tokens_only"] == true {
			if err := twofactor.EndSessions(tx, user.ID, time.Now()); err != nil {
				return err
			}
		}
		return tx.First(&user, id).Error
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "User not found.")
		return
	case errors.Is(err, errNoService):
		httputil.NewError(c, http.StatusConflict, "Only service accounts can be limited to API tokens.")
		return
	case errors.Is(err, errLast):
		httputil.NewError(c, http.StatusConflict, "This is the last active superuser. Make someone else a superuser first.")
		return
	case errors.Is(err, errPowerful):
		httputil.NewError(c, http.StatusConflict, "A service account that needs no second factor can't be a superuser or staff.")
		return
	case err != nil:
		fail(c, "change the user", err)
		return
	}
	var teams int64
	h.database.WithContext(c.Request.Context()).Model(&model.TeamMember{}).Where("user_id = ?", user.ID).Count(&teams)
	enabled, err := twofactor.Store{Database: h.database}.Get(c.Request.Context(), user.ID)
	if err != nil {
		fail(c, "load the user", err)
		return
	}
	c.JSON(http.StatusOK, toUser(user, int(teams), enabled != nil))
}

var (
	errLast      = errors.New("last superuser")
	errPowerful  = errors.New("superusers and staff need a second factor")
	errNoService = errors.New("not a service account")
)

// resetTwoFactor is for users who lost their authenticator app and their recovery codes.
//
//	@Summary		Reset a user's second factor.
//	@Description	Removes the authenticator app and the recovery codes of a user, and ends all their sessions. They sign in with their password alone then, or set up a new app if they need one. Superusers can't reset their own. Salt tokens that Salt issued before keep working until they expire.
//	@Tags			Administration
//	@Produce		json
//	@Param			id	path	int	true	"User ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		409	{object}	httputil.HTTPError
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/admin/users/{id}/two_factor [delete]
//	@Security		Bearer
func (h handler) resetTwoFactor(c *gin.Context) {
	me, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err != nil {
		httputil.NewError(c, http.StatusNotFound, "User not found.")
		return
	}
	if uint(id) == me.ID {
		// Otherwise a session that someone left open would be enough to get rid of it.
		httputil.NewError(c, http.StatusForbidden, "You can't reset your own second factor. Turn it off in your preferences, or ask another superuser.")
		return
	}
	var user model.AuthUser
	reset := false
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&user, id).Error; err != nil {
			return err
		}
		audit.From(c).Describe("%s: second factor reset", user.Username)
		var err error
		reset, err = twofactor.Store{Database: h.database}.Reset(tx, user.ID)
		return err
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "User not found.")
	case err != nil:
		fail(c, "reset the second factor", err)
	case !reset:
		httputil.NewError(c, http.StatusConflict, "This user has no second factor.")
	default:
		c.Status(http.StatusNoContent)
	}
}

// settings returns the configuration that Agartha runs with.
//
//	@Summary		Show the settings.
//	@Description	Returns every setting that Agartha runs with, and whether it came from an environment variable, the configuration file, the administration page or the defaults. Secrets only tell whether they are set. Editable settings can be changed on the administration page unless the configuration file or an environment variable sets them; the others change in the configuration and take effect after a restart.
//	@Tags			Administration
//	@Produce		json
//	@Success		200	{array}		config.Setting
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/admin/settings [get]
//	@Security		Bearer
func (h handler) settings(c *gin.Context) {
	settings := config.CurrentSettings()
	if settings == nil {
		settings = []config.Setting{}
	}
	c.JSON(http.StatusOK, settings)
}

// status checks the database and salt-api.
//
//	@Summary		Show the state of Agartha.
//	@Description	Tells the version of the database migrations, whether the database has to be updated for this version of Agartha, how many users there are, and whether salt-api answers.
//	@Tags			Administration
//	@Produce		json
//	@Success		200	{object}	Status
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/admin/status [get]
//	@Security		Bearer
func (h handler) status(c *gin.Context) {
	status := Status{SaltURL: h.salt.URL}
	database := h.database.WithContext(c.Request.Context())
	schema, err := db.CheckSchema(c.Request.Context(), h.database)
	if err != nil {
		fail(c, "check the database", err)
		return
	}
	status.Migration, status.Dirty = schema.Migration, schema.Dirty
	status.Outdated, status.Missing = schema.Outdated(), schema.Missing
	// Scan clears what it scans into, so the counts get their own struct.
	var counts struct{ Users, Active, Superusers int64 }
	err = database.Raw(`SELECT count(*) AS users, count(*) FILTER (WHERE is_active) AS active,
		count(*) FILTER (WHERE is_active AND is_superuser) AS superusers FROM auth_user`).Scan(&counts).Error
	if err != nil {
		fail(c, "check the database", err)
		return
	}
	status.Users, status.Active, status.Superusers = counts.Users, counts.Active, counts.Superusers
	status.Salt = h.checkSalt(c.Request.Context())
	c.JSON(http.StatusOK, status)
}

// checkSalt asks salt-api for its index, which answers without signing in.
func (h handler) checkSalt(ctx context.Context) string {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(h.salt.URL, "/")+"/", nil)
	if err != nil {
		return "salt.url is not a valid address."
	}
	request.Header.Set("Accept", "application/json")
	response, err := h.client.Do(request)
	if err != nil {
		return "salt-api doesn't answer: " + err.Error()
	}
	_ = response.Body.Close()
	if response.StatusCode >= http.StatusMultipleChoices {
		return "salt-api answered with " + response.Status + "."
	}
	return ""
}

func toUser(user model.AuthUser, teams int, twoFactor bool) User {
	return User{
		ID: user.ID, Username: user.Username, Name: strings.TrimSpace(user.FirstName + " " + user.LastName),
		Email: user.Email, IsSuperuser: user.IsSuperuser, IsActive: user.IsActive,
		LastLogin: user.LastLogin, DateJoined: user.DateJoined, Teams: teams,
		TwoFactor: twoFactor, TwoFactorExempt: user.TwoFactorExempt, TokensOnly: user.TokensOnly,
	}
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action, zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+".")
}
