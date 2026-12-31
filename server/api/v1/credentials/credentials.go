// Package credentials lets users store secrets for playbooks. Nobody can read a secret back.
package credentials

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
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
	"github.com/PaulChristophel/agartha/server/secretstores"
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
	Kind        string `json:"kind" example:"vault_password" enums:"secret_variables,vault_password,ssh_key,device_login,git_token,hashicorp_vault,onepassword,aws_secrets_manager,azure_key_vault,custom"`
	Description string `json:"description"`
	Username    string `json:"username"`
	// TypeID and TypeName are the type of a custom credential.
	TypeID   *uint  `json:"type_id"`
	TypeName string `json:"type_name,omitempty"`
	// Inputs are the values of a custom credential that aren't secret. Only those who can edit the
	// credential see them.
	Inputs map[string]string `json:"inputs,omitempty"`
	// Variables are the names of the variables that the credential sets.
	Variables []string `json:"variables"`
	Owner     string   `json:"owner"`
	Shared    bool     `json:"shared"`
	// Teams that may use it. Only the owner and superusers can edit it.
	Teams []teams.Share `json:"teams"`
	// Settings say how to reach a secret store. Only those who can edit the credential see them.
	Settings *model.StoreSettings `json:"settings,omitempty"`
	// StoreID is the credential of the secret store that holds the secret, if it isn't in Agartha.
	StoreID *uint `json:"store_id"`
	// References tell where each part of the secret is in the store. Only those who can edit the
	// credential see them.
	References map[string]string `json:"references,omitempty"`
	Editable   bool              `json:"editable"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

// Input creates or changes a credential. Without a secret, a change keeps the stored one.
type Input struct {
	Name        string `json:"name"`
	Kind        string `json:"kind" enums:"secret_variables,vault_password,ssh_key,device_login,git_token,hashicorp_vault,onepassword,aws_secrets_manager,azure_key_vault,custom"`
	Description string `json:"description"`
	// TypeID is the type of a custom credential. Its secret fields go in secret.fields, and the others
	// in inputs. A secret field that is left out keeps its stored value.
	TypeID *uint             `json:"type_id"`
	Inputs map[string]string `json:"inputs"`
	// Username goes with SSH keys, for Ansible's SSH connections, with device logins and with Git tokens.
	Username string `json:"username"`
	// Variable names the variable that a Git token sets. Its username goes in <variable>_username.
	Variable string `json:"variable" example:"git_token"`
	Shared   bool   `json:"shared"`
	// Teams that may use it, with the role use. Without this list, they stay as they are.
	Teams  *[]teams.Share `json:"teams"`
	Secret *store.Secret  `json:"secret"`
	// Settings say how to reach a secret store, for the kinds that sign in to one.
	Settings *model.StoreSettings `json:"settings"`
	// StoreID is the credential of a secret store that holds the secret. Secret must be left out then.
	StoreID *uint `json:"store_id"`
	// References tell where each part of the secret is in the store: password, become_password,
	// private_key, token or the name of a variable. HashiCorp Vault takes path#field, 1Password
	// op://vault/item/field, AWS Secrets Manager name#key and Azure Key Vault name#key, where #key picks a
	// value from a secret in JSON.
	References map[string]string `json:"references"`
}

// Status tells whether the store is on.
type Status struct {
	Enabled bool `json:"enabled"`
	// StoreHosts are the hosts whose secret stores can be used.
	StoreHosts []string `json:"store_hosts"`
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
	addTypeRoutes(rg, h)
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
	c.JSON(http.StatusOK, Status{Enabled: h.box != nil, StoreHosts: h.box.StoreHosts()})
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
	query := h.database.WithContext(c.Request.Context()).Preload("User").Preload("Type").Order("lower(name), id")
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
	if input.Secret == nil && input.StoreID == nil && input.Kind != model.CredentialCustom {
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
//	@Failure		409			{object}	httputil.HTTPError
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
	before := credential.Secret
	if input.Secret == nil && input.StoreID == nil && input.Kind != model.CredentialCustom && (input.Kind != credential.Kind || credential.StoreID != nil) {
		httputil.NewError(c, http.StatusBadRequest, "A new kind or place needs a new secret.")
		return
	}
	sharing, ok := h.share(c, user, credential, input)
	if !ok || !h.apply(c, &credential, input) {
		return
	}
	credential.UpdatedAt = time.Now()
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := save(tx, &credential, before); err != nil || sharing.Note == "" {
			return err
		}
		return teams.Save(tx, model.SharedCredential, credential.ID, sharing.Teams)
	})
	if errors.Is(err, errChanged) {
		httputil.NewError(c, http.StatusConflict, "The credential was changed or deleted meanwhile. Load it again.")
		return
	}
	if err != nil {
		fail(c, "change", err)
		return
	}
	h.answer(c, http.StatusOK, user, credential)
}

var errChanged = errors.New("the credential was changed meanwhile")

// save stores a changed credential. If its secret is still the one from before, that must not have
// changed in the database: writing it back could undo "agartha reencrypt", after which nobody may have
// the old key any more.
func save(tx *gorm.DB, credential *model.Credential, before []byte) error {
	columns := []any{"Kind", "Description", "Username", "Names", "Settings", "StoreID", "References", "Shared", "UpdatedAt", "TypeID", "Inputs"}
	query := tx.Model(credential)
	if bytes.Equal(before, credential.Secret) {
		query = query.Where("secret = ?", before)
	} else {
		columns = append(columns, "Secret")
	}
	result := query.Select("Name", columns...).Updates(credential)
	if result.Error == nil && result.RowsAffected == 0 {
		return errChanged
	}
	return result.Error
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
	var linked int64
	if err := h.database.WithContext(c.Request.Context()).Model(&model.Credential{}).Where("store_id = ?", credential.ID).Count(&linked).Error; err != nil {
		fail(c, "delete", err)
		return
	}
	if linked > 0 {
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("%d credentials take their secret from this store. Change or delete them first.", linked))
		return
	}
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
	before := *credential
	if input.Kind == model.CredentialCustom {
		if !h.custom(c, credential, &input) {
			return false
		}
	} else {
		credential.TypeID, credential.Type, credential.Inputs = nil, nil, nil
	}
	if !h.place(c, credential, &input) {
		return false
	}
	switch {
	case credential.StoreID != nil:
	case input.Kind == model.CredentialCustom:
		if !h.customSecret(c, &before, credential, input) {
			return false
		}
	case input.Secret != nil:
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
	case input.Kind == model.CredentialGitToken:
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
	return h.verify(c, before, *credential)
}

// place checks where the secret is: in Agartha, or in a secret store that the owner may use.
func (h handler) place(c *gin.Context, credential *model.Credential, input *Input) bool {
	refuse := func(problem string) bool {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return false
	}
	isStore := slices.Contains(store.StoreKinds, input.Kind)
	if (isStore || input.StoreID != nil) && len(h.box.StoreHosts()) == 0 {
		return refuse("Secret stores are off. Set credentials.store_hosts in the configuration of Agartha.")
	}
	if isStore {
		if input.StoreID != nil {
			return refuse("The sign-in of a secret store can't come from a secret store.")
		}
		if input.Settings == nil {
			return refuse("The settings of the secret store are required.")
		}
		settings, problem := secretstores.Check(input.Kind, *input.Settings)
		if problem != "" {
			return refuse(problem)
		}
		// Otherwise someone could have the stored token sent elsewhere.
		if input.Secret == nil && (credential.Settings == nil || *credential.Settings != settings) {
			return refuse("Other settings need the token or secret ID again.")
		}
		credential.Settings, credential.StoreID, credential.References = &settings, nil, nil
		return true
	}
	credential.Settings, credential.StoreID, credential.References = nil, input.StoreID, nil
	if input.StoreID == nil {
		return true
	}
	if input.Secret != nil {
		return refuse("The secret is either here or in a secret store, not both.")
	}
	var owner model.AuthUser
	if err := h.database.WithContext(c.Request.Context()).First(&owner, credential.UserID).Error; err != nil {
		fail(c, "load", err)
		return false
	}
	usable, err := store.Usable(c.Request.Context(), h.database, owner, []uint{*input.StoreID})
	if errors.Is(err, store.ErrMissing) || (err == nil && !slices.Contains(store.StoreKinds, usable[0].Kind)) {
		return refuse("The secret store doesn't exist or isn't shared with the owner.")
	}
	if err != nil {
		fail(c, "load", err)
		return false
	}
	var names []string
	var problem string
	if input.Kind == model.CredentialCustom {
		names, problem = store.TypeNames(*credential.Type), store.CheckTypeReferences(*credential.Type, usable[0].Kind, credential.Inputs, input.References)
	} else {
		names, problem = store.CheckReferences(input.Kind, input.Variable, input.Username, usable[0].Kind, input.References)
	}
	if problem != "" {
		return refuse(problem)
	}
	credential.References, credential.Names, credential.Secret = input.References, names, []byte{}
	return true
}

// verify tries out what refers to a secret store, unless that stayed the same.
func (h handler) verify(c *gin.Context, before, credential model.Credential) bool {
	ctx, cancel := context.WithTimeout(c.Request.Context(), secretstores.Timeout)
	defer cancel()
	var err error
	switch {
	case credential.Settings != nil:
		if before.Settings != nil && *before.Settings == *credential.Settings && bytes.Equal(before.Secret, credential.Secret) {
			return true
		}
		var opened secretstores.Store
		if opened, err = h.box.Store(ctx, credential); err == nil {
			err = opened.Verify(ctx)
			opened.Close(context.WithoutCancel(ctx))
		}
	case credential.StoreID != nil:
		if before.StoreID != nil && *before.StoreID == *credential.StoreID && before.Kind == credential.Kind && maps.Equal(before.References, credential.References) {
			return true
		}
		_, err = h.box.Secret(ctx, h.database, credential)
	}
	if err != nil {
		text := strings.TrimSuffix(err.Error(), ".")
		httputil.NewError(c, http.StatusBadRequest, strings.ToUpper(text[:1])+text[1:]+".")
		return false
	}
	return true
}

func (h handler) find(c *gin.Context, user model.AuthUser) (model.Credential, bool) {
	var credential model.Credential
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		query := h.database.WithContext(c.Request.Context()).Preload("User").Preload("Type")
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
	shown := Credential{
		ID: credential.ID, Name: credential.Name, Kind: credential.Kind, Description: credential.Description,
		Username: credential.Username, Variables: names, Owner: credential.User.Username, Shared: credential.Shared,
		Teams:     access.Shares(credential.ID),
		Editable:  access.CanManage(credential.UserID),
		CreatedAt: credential.CreatedAt, UpdatedAt: credential.UpdatedAt, StoreID: credential.StoreID,
		TypeID: credential.TypeID,
	}
	if credential.Type != nil {
		shown.TypeName = credential.Type.Name
	}
	if shown.Editable {
		shown.Settings, shown.References, shown.Inputs = credential.Settings, credential.References, credential.Inputs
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

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" credentials", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" credentials.")
}

// custom loads the type of a custom credential and keeps the inputs that aren't secret.
func (h handler) custom(c *gin.Context, credential *model.Credential, input *Input) bool {
	if input.TypeID == nil {
		httputil.NewError(c, http.StatusBadRequest, "A custom credential needs a type.")
		return false
	}
	var credentialType model.CredentialType
	err := h.database.WithContext(c.Request.Context()).First(&credentialType, *input.TypeID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusBadRequest, "The credential type doesn't exist.")
		return false
	}
	if err != nil {
		fail(c, "load", err)
		return false
	}
	input.Username = ""
	inputs := map[string]string{}
	for name, value := range input.Inputs {
		if value != "" {
			inputs[name] = value
		}
	}
	credential.TypeID, credential.Type, credential.Inputs = &credentialType.ID, &credentialType, inputs
	return true
}

// customSecret merges the secret fields with those that are stored, checks all values and encrypts them.
func (h handler) customSecret(c *gin.Context, before, credential *model.Credential, input Input) bool {
	fields := map[string]string{}
	// The values stay with the same type, unless they came from a store.
	if before.Kind == model.CredentialCustom && before.StoreID == nil && before.TypeID != nil && *before.TypeID == *credential.TypeID && len(before.Secret) > 0 {
		stored, err := h.box.Open(before.Kind, before.Secret)
		if err != nil {
			fail(c, "open", err)
			return false
		}
		for _, field := range credential.Type.Fields {
			if value, ok := stored.Fields[field.ID]; ok && field.Secret {
				fields[field.ID] = value
			}
		}
	}
	if input.Secret != nil {
		for name, value := range input.Secret.Fields {
			if value != "" {
				fields[name] = value
			}
		}
	}
	if problem := store.CheckValues(*credential.Type, credential.Inputs, fields, false); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return false
	}
	sealed, err := h.box.Seal(model.CredentialCustom, store.Secret{Fields: fields})
	if err != nil {
		fail(c, "store", err)
		return false
	}
	credential.Secret, credential.Names = sealed, store.TypeNames(*credential.Type)
	return true
}
