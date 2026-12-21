// Package credentials lets users store secrets for playbooks. Nobody can read a secret back.
package credentials

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/audit"
	store "github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const maxCredentials = 100

// Credential is a credential as the API shows it, without its secret.
type Credential struct {
	ID          uint   `json:"id"`
	Name        string `json:"name" example:"Web vault"`
	Kind        string `json:"kind" example:"vault_password" enums:"secret_variables,vault_password,ssh_key,device_login,git_token"`
	Description string `json:"description"`
	Username    string `json:"username"`
	// Variables are the names of the variables that the credential sets.
	Variables []string `json:"variables"`
	Owner     string   `json:"owner"`
	Shared    bool     `json:"shared"`
	// Teams that may use it. Only the owner and superusers can edit it.
	Teams     []teams.Share `json:"teams"`
	Editable  bool          `json:"editable"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// Input creates or changes a credential. Without a secret, a change keeps the stored one.
type Input struct {
	Name        string `json:"name"`
	Kind        string `json:"kind" enums:"secret_variables,vault_password,ssh_key,device_login,git_token"`
	Description string `json:"description"`
	// Username goes with SSH keys, for Ansible's SSH connections, with device logins and with Git tokens.
	Username string `json:"username"`
	// Variable names the variable that a Git token sets. Its username goes in <variable>_username.
	Variable string `json:"variable" example:"git_token"`
	Shared   bool   `json:"shared"`
	// Teams that may use it, with the role use. Without this list, they stay as they are.
	Teams  *[]teams.Share `json:"teams"`
	Secret *store.Secret  `json:"secret"`
}

// Status tells whether the store is on.
type Status struct {
	Enabled bool `json:"enabled"`
}

type handler struct {
	database *gorm.DB
	box      *store.Box
}

// AddRoutes registers the credential routes.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, box *store.Box) {
	h := handler{database: database, box: box}
	rg.GET("/credentials/status", h.status)
	rg.GET("/credentials", h.list)
	rg.POST("/credentials", h.create)
	rg.PUT("/credentials/:id", h.update)
	rg.DELETE("/credentials/:id", h.remove)
}

// status tells whether the credential store is on.
//
//	@Summary		Tell whether the credential store is on.
//	@Description	The store needs credentials.key in the configuration.
//	@Tags			Credentials
//	@Produce		json
//	@Success		200	{object}	Status
//	@Failure		401	{object}	httputil.HTTPError401
//	@Router			/api/v1/credentials/status [get]
//	@Security		Bearer
func (h handler) status(c *gin.Context) {
	c.JSON(http.StatusOK, Status{Enabled: h.box != nil})
}

// list retrieves credentials without their secrets.
//
//	@Summary		List credentials.
//	@Description	Returns the caller's credentials and those shared with everyone or the caller's teams, without secrets. Superusers get all with all=true.
//	@Tags			Credentials
//	@Produce		json
//	@Param			all	query		bool	false	"The credentials of all users, for superusers"
//	@Success		200	{array}		Credential
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/credentials [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	query := h.database.WithContext(c.Request.Context()).Preload("User").Order("lower(name), id")
	if c.Query("all") == "true" {
		if !user.IsSuperuser {
			httputil.NewError(c, http.StatusForbidden, "Only superusers can see the credentials of others.")
			return
		}
	} else {
		query = query.Where(teams.Visible(model.SharedCredential, user.ID))
	}
	var stored []model.Credential
	if err := query.Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	ids := make([]uint, len(stored))
	for i, credential := range stored {
		ids[i] = credential.ID
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedCredential, ids...)
	if err != nil {
		fail(c, "list", err)
		return
	}
	listed := make([]Credential, len(stored))
	for i, credential := range stored {
		listed[i] = toCredential(credential, access)
	}
	c.JSON(http.StatusOK, listed)
}

// create stores a credential.
//
//	@Summary		Store a credential.
//	@Description	Encrypts the secret and stores it. It can't be read back, only used by playbooks.
//	@Tags			Credentials
//	@Accept			json
//	@Produce		json
//	@Param			credential	body		Input	true	"The credential"
//	@Success		201			{object}	Credential
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		503			{object}	httputil.HTTPError
//	@Router			/api/v1/credentials [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, input, ok := h.read(c)
	if !ok {
		return
	}
	if input.Secret == nil {
		httputil.NewError(c, http.StatusBadRequest, "A secret is required.")
		return
	}
	var count int64
	if err := h.database.WithContext(c.Request.Context()).Model(&model.Credential{}).Where("user_id = ?", user.ID).Count(&count).Error; err != nil {
		fail(c, "store", err)
		return
	}
	if count >= maxCredentials {
		httputil.NewError(c, http.StatusBadRequest, "You have 100 credentials already. Delete some first.")
		return
	}
	credential := model.Credential{UserID: user.ID, User: user}
	sharing, ok := h.share(c, user, credential, input)
	if !ok || !h.apply(c, &credential, input) {
		return
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("User").Create(&credential).Error; err != nil {
			return err
		}
		return teams.Save(tx, model.SharedCredential, credential.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "store", err)
		return
	}
	h.answer(c, http.StatusCreated, user, credential)
}

// update changes a credential.
//
//	@Summary		Change a credential.
//	@Description	Changes a credential of the caller, or any for superusers. Without a secret, the stored one stays; changing the kind needs a new secret.
//	@Tags			Credentials
//	@Accept			json
//	@Produce		json
//	@Param			id			path		int		true	"Credential ID"
//	@Param			credential	body		Input	true	"The credential"
//	@Success		200			{object}	Credential
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		404			{object}	httputil.HTTPError404
//	@Failure		503			{object}	httputil.HTTPError
//	@Router			/api/v1/credentials/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, input, ok := h.read(c)
	if !ok {
		return
	}
	credential, ok := h.find(c, user)
	if !ok {
		return
	}
	if input.Secret == nil && input.Kind != credential.Kind {
		httputil.NewError(c, http.StatusBadRequest, "A new kind needs a new secret.")
		return
	}
	sharing, ok := h.share(c, user, credential, input)
	if !ok || !h.apply(c, &credential, input) {
		return
	}
	credential.UpdatedAt = time.Now()
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		err := tx.Model(&credential).
			Select("Name", "Kind", "Description", "Username", "Names", "Secret", "Shared", "UpdatedAt").Updates(&credential).Error
		if err != nil || sharing.Note == "" {
			return err
		}
		return teams.Save(tx, model.SharedCredential, credential.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "change", err)
		return
	}
	h.answer(c, http.StatusOK, user, credential)
}

// share checks with whom the credential is shared after a change, and answers if that isn't allowed.
func (h handler) share(c *gin.Context, user model.AuthUser, credential model.Credential, input Input) (teams.Sharing, bool) {
	ids := []uint{}
	if credential.ID != 0 {
		ids = append(ids, credential.ID)
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedCredential, ids...)
	if err != nil {
		fail(c, "load", err)
		return teams.Sharing{}, false
	}
	sharing, ok := access.ShareFrom(c, credential.ID, credential.UserID, credential.Shared, input.Shared, input.Teams)
	if ok {
		audit.From(c).Describe("%s%s", input.Name, sharing.Note)
	}
	return sharing, ok
}

func (h handler) answer(c *gin.Context, status int, user model.AuthUser, credential model.Credential) {
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedCredential, credential.ID)
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(status, toCredential(credential, access))
}

// remove deletes a credential.
//
//	@Summary		Delete a credential.
//	@Description	Deletes a credential of the caller, or any for superusers. Saved jobs and schedules that use it fail until they are changed.
//	@Tags			Credentials
//	@Param			id	path	int	true	"Credential ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Router			/api/v1/credentials/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	credential, ok := h.find(c, user)
	if !ok {
		return
	}
	audit.From(c).Describe("%s of %s", credential.Name, credential.User.Username)
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := teams.Remove(tx, model.SharedCredential, credential.ID); err != nil {
			return err
		}
		return tx.Delete(&model.Credential{}, credential.ID).Error
	})
	if err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h handler) read(c *gin.Context) (model.AuthUser, Input, bool) {
	var input Input
	user, ok := currentUser(c)
	if !ok {
		return user, input, false
	}
	if h.box == nil {
		httputil.NewError(c, http.StatusServiceUnavailable, "The credential store is off. Set credentials.key in the configuration of Agartha.")
		return user, input, false
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The credential is not valid JSON.")
		return user, input, false
	}
	input.Name, input.Username, input.Variable = strings.TrimSpace(input.Name), strings.TrimSpace(input.Username), strings.TrimSpace(input.Variable)
	switch {
	case input.Name == "" || utf8.RuneCountInString(input.Name) > 100:
		httputil.NewError(c, http.StatusBadRequest, "A name with at most 100 characters is required.")
		return user, input, false
	case !slices.Contains(store.Kinds, input.Kind):
		httputil.NewError(c, http.StatusBadRequest, "The kind of credential is not known.")
		return user, input, false
	case utf8.RuneCountInString(input.Description) > 1000:
		httputil.NewError(c, http.StatusBadRequest, "The description has at most 1000 characters.")
		return user, input, false
	}
	audit.From(c).Describe("%s", input.Name)
	return user, input, true
}

// apply checks the input and puts it in the credential, with the secret encrypted.
func (h handler) apply(c *gin.Context, credential *model.Credential, input Input) bool {
	if !slices.Contains([]string{model.CredentialSSHKey, model.CredentialDeviceLogin, model.CredentialGitToken}, input.Kind) {
		input.Username = ""
	}
	if input.Kind == model.CredentialGitToken && input.Variable == "" {
		input.Variable = "git_token"
	}
	if input.Secret != nil {
		names, problem := store.Check(input.Kind, input.Variable, input.Username, *input.Secret)
		if problem != "" {
			httputil.NewError(c, http.StatusBadRequest, problem)
			return false
		}
		sealed, err := h.box.Seal(input.Kind, *input.Secret)
		if err != nil {
			fail(c, "store", err)
			return false
		}
		credential.Secret, credential.Names = sealed, names
	} else if input.Kind == model.CredentialGitToken {
		// The variable can change without the token.
		names, problem := store.Check(input.Kind, input.Variable, input.Username, store.Secret{Token: "unchanged"})
		if problem != "" {
			httputil.NewError(c, http.StatusBadRequest, problem)
			return false
		}
		credential.Names = names
	}
	credential.Name, credential.Kind, credential.Description = input.Name, input.Kind, input.Description
	credential.Username, credential.Shared = input.Username, input.Shared
	return true
}

func (h handler) find(c *gin.Context, user model.AuthUser) (model.Credential, bool) {
	var credential model.Credential
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		query := h.database.WithContext(c.Request.Context()).Preload("User")
		if !user.IsSuperuser {
			query = query.Where("user_id = ?", user.ID)
		}
		err = query.First(&credential, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Credential not found.")
		return credential, false
	case err != nil:
		fail(c, "load", err)
		return credential, false
	}
	return credential, true
}

func toCredential(credential model.Credential, access teams.Access) Credential {
	names := credential.Names
	if names == nil {
		names = []string{}
	}
	return Credential{
		ID: credential.ID, Name: credential.Name, Kind: credential.Kind, Description: credential.Description,
		Username: credential.Username, Variables: names, Owner: credential.User.Username, Shared: credential.Shared,
		Teams:     access.Shares(credential.ID),
		Editable:  access.CanManage(credential.UserID),
		CreatedAt: credential.CreatedAt, UpdatedAt: credential.UpdatedAt,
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
	logger.GetLogger().Error("Failed to "+action+" credentials", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" credentials.")
}
