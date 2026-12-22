package credentials

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	store "github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxTypes = 200

// CredentialType is a kind of credential that a superuser defined.
type CredentialType struct {
	ID          uint                      `json:"id"`
	Name        string                    `json:"name" example:"Example API"`
	Description string                    `json:"description"`
	Fields      []model.CredentialField   `json:"fields"`
	Injectors   model.CredentialInjectors `json:"injectors"`
	// Credentials is how many credentials have this type.
	Credentials int64     `json:"credentials"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TypeInput creates or changes a credential type.
type TypeInput struct {
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Fields      []model.CredentialField   `json:"fields"`
	Injectors   model.CredentialInjectors `json:"injectors"`
}

func addTypeRoutes(rg *gin.RouterGroup, h handler) {
	rg.GET("/credential-types", h.listTypes)
	admin := rg.Group("/credential-types", middleware.AdministrationRequired())
	admin.POST("", h.createType)
	admin.PUT("/:id", h.updateType)
	admin.DELETE("/:id", h.removeType)
}

// listTypes lists the credential types.
//
//	@Summary		List credential types.
//	@Description	Returns the kinds of credentials that superusers defined, with their fields and where the values go.
//	@Tags			Credentials
//	@Produce		json
//	@Success		200	{array}		CredentialType
//	@Failure		401	{object}	httputil.HTTPError401
//	@Router			/api/v1/credential-types [get]
//	@Security		Bearer
func (h handler) listTypes(c *gin.Context) {
	var stored []model.CredentialType
	if err := h.database.WithContext(c.Request.Context()).Order("lower(name), id").Find(&stored).Error; err != nil {
		fail(c, "list the types of", err)
		return
	}
	type count struct {
		TypeID uint
		Count  int64
	}
	var counts []count
	if err := h.database.WithContext(c.Request.Context()).Model(&model.Credential{}).Select("type_id, count(*) AS count").
		Where("type_id IS NOT NULL").Group("type_id").Scan(&counts).Error; err != nil {
		fail(c, "list the types of", err)
		return
	}
	used := map[uint]int64{}
	for _, item := range counts {
		used[item.TypeID] = item.Count
	}
	listed := make([]CredentialType, len(stored))
	for i, credentialType := range stored {
		listed[i] = toType(credentialType, used[credentialType.ID])
	}
	c.JSON(http.StatusOK, listed)
}

// createType defines a credential type.
//
//	@Summary		Define a credential type.
//	@Description	For superusers. Each field is a value that credentials of the type hold; the injectors put them in variables, environment variables of ansible-playbook or files, with templates in which the ID of a field between double braces stands for its value.
//	@Tags			Credentials
//	@Accept			json
//	@Produce		json
//	@Param			type	body		TypeInput	true	"The type"
//	@Success		201		{object}	CredentialType
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		409		{object}	httputil.HTTPError
//	@Router			/api/v1/credential-types [post]
//	@Security		Bearer
func (h handler) createType(c *gin.Context) {
	credentialType, ok := h.readType(c, 0)
	if !ok {
		return
	}
	var count int64
	if err := h.database.WithContext(c.Request.Context()).Model(&model.CredentialType{}).Count(&count).Error; err != nil {
		fail(c, "store the types of", err)
		return
	}
	if count >= maxTypes {
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("There are %d credential types already.", maxTypes))
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Create(&credentialType).Error; err != nil {
		fail(c, "store the types of", err)
		return
	}
	c.JSON(http.StatusCreated, toType(credentialType, 0))
}

// updateType changes a credential type.
//
//	@Summary		Change a credential type.
//	@Description	For superusers. Credentials of the type keep their values; a field that becomes required makes runs with those that lack it fail until they are changed.
//	@Tags			Credentials
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int			true	"Type ID"
//	@Param			type	body		TypeInput	true	"The type"
//	@Success		200		{object}	CredentialType
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		409		{object}	httputil.HTTPError
//	@Router			/api/v1/credential-types/{id} [put]
//	@Security		Bearer
func (h handler) updateType(c *gin.Context) {
	before, ok := h.findType(c)
	if !ok {
		return
	}
	credentialType, ok := h.readType(c, before.ID)
	if !ok {
		return
	}
	credentialType.ID, credentialType.CreatedAt, credentialType.UpdatedAt = before.ID, before.CreatedAt, time.Now()
	var count int64
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Select("Name", "Description", "Fields", "Injectors", "UpdatedAt").Updates(&credentialType).Error; err != nil {
			return err
		}
		// The credentials show the variables that they set.
		changed := tx.Model(&model.Credential{}).Where("type_id = ?", credentialType.ID).
			Update("names", gorm.Expr("?::jsonb", store.JSONList(store.TypeNames(credentialType))))
		count = changed.RowsAffected
		return changed.Error
	})
	if err != nil {
		fail(c, "change the types of", err)
		return
	}
	c.JSON(http.StatusOK, toType(credentialType, count))
}

// removeType deletes a credential type.
//
//	@Summary		Delete a credential type.
//	@Description	For superusers, and only while no credential has the type.
//	@Tags			Credentials
//	@Param			id	path	int	true	"Type ID"
//	@Success		204
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Router			/api/v1/credential-types/{id} [delete]
//	@Security		Bearer
func (h handler) removeType(c *gin.Context) {
	credentialType, ok := h.findType(c)
	if !ok {
		return
	}
	audit.From(c).Describe("type %s", credentialType.Name)
	var count int64
	if err := h.database.WithContext(c.Request.Context()).Model(&model.Credential{}).Where("type_id = ?", credentialType.ID).Count(&count).Error; err != nil {
		fail(c, "delete the types of", err)
		return
	}
	if count > 0 {
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("%d credentials have this type. Delete them first.", count))
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Delete(&model.CredentialType{}, credentialType.ID).Error; err != nil {
		fail(c, "delete the types of", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h handler) readType(c *gin.Context, id uint) (model.CredentialType, bool) {
	var input TypeInput
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The type is not valid JSON.")
		return model.CredentialType{}, false
	}
	credentialType := model.CredentialType{Name: input.Name, Description: input.Description, Fields: input.Fields, Injectors: input.Injectors}
	if problem := store.CheckType(&credentialType); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return credentialType, false
	}
	audit.From(c).Describe("type %s", credentialType.Name)
	var taken int64
	if err := h.database.WithContext(c.Request.Context()).Model(&model.CredentialType{}).
		Where("lower(name) = lower(?) AND id <> ?", credentialType.Name, id).Count(&taken).Error; err != nil {
		fail(c, "load the types of", err)
		return credentialType, false
	}
	if taken > 0 {
		httputil.NewError(c, http.StatusConflict, "Another credential type has this name.")
		return credentialType, false
	}
	return credentialType, true
}

func (h handler) findType(c *gin.Context) (model.CredentialType, bool) {
	var credentialType model.CredentialType
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).First(&credentialType, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Credential type not found.")
		return credentialType, false
	case err != nil:
		fail(c, "load the types of", err)
		return credentialType, false
	}
	return credentialType, true
}

func toType(credentialType model.CredentialType, count int64) CredentialType {
	return CredentialType{
		ID: credentialType.ID, Name: credentialType.Name, Description: credentialType.Description,
		Fields: credentialType.Fields, Injectors: credentialType.Injectors, Credentials: count,
		CreatedAt: credentialType.CreatedAt, UpdatedAt: credentialType.UpdatedAt,
	}
}
