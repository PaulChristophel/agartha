package inventories

import (
	"errors"
	"net/http"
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
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const maxBodySize = 1 << 20

// Inventory is a named target as the API returns it.
type Inventory struct {
	Input
	ID uint `json:"id"`
	// Teams that may use or edit it.
	Teams    []teams.Share `json:"teams"`
	Owner    string        `json:"owner"`
	Editable bool          `json:"editable"`
	// Manageable tells whether the caller may delete and share it.
	Manageable bool `json:"manageable"`
	// EditedBy is who changed the target, if that wasn't the owner. Until the owner saves the
	// inventory, schedules, webhooks and API tokens can't use it.
	EditedBy string `json:"edited_by"`
	// UsedBy is how many saved jobs of all users run on it.
	UsedBy    int       `json:"used_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Input is what a client sends to create or replace an inventory.
type Input struct {
	Name        string `json:"name" example:"Web servers"`
	Description string `json:"description"`
	Tgt         string `json:"tgt" example:"web*"`
	TgtType     string `json:"tgtType" example:"glob"`
	Shared      bool   `json:"shared"`
	// Teams that may use or edit it. Without this list, they stay as they are.
	Teams *[]teams.Share `json:"teams"`
}

type handler struct {
	database *gorm.DB
}

// AddRoutes registers the inventories with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	h := handler{database: database}
	rg.GET("/inventories", h.list)
	rg.POST("/inventories", h.create)
	rg.PUT("/inventories/:id", h.update)
	rg.DELETE("/inventories/:id", h.remove)
}

// list retrieves the caller's inventories and the shared ones.
//
//	@Summary		List inventories.
//	@Description	Returns the caller's own named targets and those that are shared with everyone or the caller's teams, ordered by name. Commands, playbooks and steps use one with the target type "inventory" and its ID as the target.
//	@Tags			Inventories
//	@Produce		json
//	@Success		200	{array}		Inventory
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var stored []model.Inventory
	err := h.database.WithContext(c.Request.Context()).Preload("User").Preload("EditedBy").
		Where(teams.Visible(model.SharedInventory, user.ID)).Order("lower(name), id").Find(&stored).Error
	if err != nil {
		fail(c, "list", err)
		return
	}
	var jobs []model.JobTemplate
	if len(stored) > 0 {
		if err := h.database.WithContext(c.Request.Context()).Select("id", "job", "playbook", "steps").Find(&jobs).Error; err != nil {
			fail(c, "list", err)
			return
		}
	}
	ids := make([]uint, len(stored))
	for i, inventory := range stored {
		ids[i] = inventory.ID
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedInventory, ids...)
	if err != nil {
		fail(c, "list", err)
		return
	}
	used := uses(jobs)
	shown := make([]Inventory, len(stored))
	for i, inventory := range stored {
		shown[i] = toInventory(inventory, access)
		shown[i].UsedBy = used[strconv.FormatUint(uint64(inventory.ID), 10)]
	}
	c.JSON(http.StatusOK, shown)
}

// uses counts the jobs that run on each inventory.
func uses(jobs []model.JobTemplate) map[string]int {
	count := map[string]int{}
	for _, job := range jobs {
		named := map[string]bool{}
		note := func(tgt, tgtType string) {
			if tgtType == model.TargetInventory {
				named[tgt] = true
			}
		}
		note(job.Job.Tgt, job.Job.TgtType)
		if job.Playbook != nil {
			note(job.Playbook.Tgt, job.Playbook.TgtType)
		}
		for _, step := range job.Steps {
			note(step.Tgt, step.TgtType)
		}
		for id := range named {
			count[id]++
		}
	}
	return count
}

// create saves an inventory.
//
//	@Summary		Save an inventory.
//	@Description	Stores a Salt target under a name. It grants no access: jobs still need the Salt permission to run there.
//	@Tags			Inventories
//	@Accept			json
//	@Produce		json
//	@Param			inventory	body		Input	true	"Inventory to save"
//	@Success		201			{object}	Inventory
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	inventory := model.Inventory{UserID: user.ID}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedInventory)
	if err != nil {
		fail(c, "create", err)
		return
	}
	sharing, ok := bind(c, access, &inventory)
	if !ok {
		return
	}
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("User", "EditedBy").Create(&inventory).Error; err != nil {
			return err
		}
		return teams.Save(tx, model.SharedInventory, inventory.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "create", err)
		return
	}
	inventory.User = user
	h.answer(c, http.StatusCreated, user, inventory)
}

// update replaces an inventory.
//
//	@Summary		Replace an inventory.
//	@Description	The jobs that use it run on the new target from then on. The owner can change an inventory, and so can teams with the edit role. Superusers can also change shared ones. Only the owner and superusers can change with whom it is shared. If someone other than the owner changes the target, schedules, webhooks and API tokens can't use it until the owner saves it.
//	@Tags			Inventories
//	@Accept			json
//	@Produce		json
//	@Param			id			path		int		true	"Inventory ID"
//	@Param			inventory	body		Input	true	"New contents"
//	@Success		200			{object}	Inventory
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		404			{object}	httputil.HTTPError404
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, inventory, access, ok := h.findEditable(c)
	if !ok {
		return
	}
	tgt, tgtType := inventory.Tgt, inventory.TgtType
	sharing, ok := bind(c, access, &inventory)
	if !ok {
		return
	}
	switch {
	case inventory.UserID == user.ID:
		inventory.EditedByID, inventory.EditedBy = nil, nil
	case inventory.Tgt != tgt || inventory.TgtType != tgtType:
		inventory.EditedByID, inventory.EditedBy = &user.ID, &user
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		err := tx.Omit("User", "EditedBy").
			Select("Name", "Description", "Tgt", "TgtType", "Shared", "EditedByID", "UpdatedAt").Updates(&inventory).Error
		if err != nil || sharing.Note == "" {
			return err
		}
		return teams.Save(tx, model.SharedInventory, inventory.ID, sharing.Teams)
	})
	if err != nil {
		fail(c, "update", err)
		return
	}
	h.answer(c, http.StatusOK, user, inventory)
}

func (h handler) answer(c *gin.Context, status int, user model.AuthUser, inventory model.Inventory) {
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedInventory, inventory.ID)
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(status, toInventory(inventory, access))
}

// remove deletes an inventory.
//
//	@Summary		Delete an inventory.
//	@Description	Jobs that use it don't run until they get another target. Only the owner can delete an inventory, not teams with the edit role. Superusers can also delete shared ones.
//	@Tags			Inventories
//	@Param			id	path	int	true	"Inventory ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	_, inventory, access, ok := h.findEditable(c)
	if !ok {
		return
	}
	if !access.CanManage(inventory.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner can delete this inventory.")
		return
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := teams.Remove(tx, model.SharedInventory, inventory.ID); err != nil {
			return err
		}
		return tx.Delete(&model.Inventory{}, inventory.ID).Error
	})
	if err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// findEditable loads the requested inventory. One that the caller can't see looks like a missing one.
func (h handler) findEditable(c *gin.Context) (model.AuthUser, model.Inventory, teams.Access, bool) {
	var inventory model.Inventory
	var access teams.Access
	user, ok := currentUser(c)
	if !ok {
		return user, inventory, access, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).Preload("User").Preload("EditedBy").
			Where(teams.Visible(model.SharedInventory, user.ID)).First(&inventory, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if err == nil {
		audit.From(c).Describe("%s", inventory.Name)
		access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedInventory, inventory.ID)
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httputil.NewError(c, http.StatusNotFound, "Inventory not found.")
	case err != nil:
		fail(c, "load", err)
	case !access.CanEdit(inventory.ID, inventory.UserID):
		httputil.NewError(c, http.StatusForbidden, "Only the owner and teams with the edit role can change this inventory.")
	default:
		return user, inventory, access, true
	}
	return user, inventory, access, false
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

// Validate trims the texts and returns what is wrong with the inventory, or an empty text.
func (input *Input) Validate() string {
	input.Name, input.Tgt = strings.TrimSpace(input.Name), strings.TrimSpace(input.Tgt)
	input.Description = strings.TrimSpace(input.Description)
	switch {
	case input.Name == "" || utf8.RuneCountInString(input.Name) > 255:
		return "A name with at most 255 characters is required."
	case input.Tgt == "":
		return "A target is required."
	case !runs.SaltTarget(input.TgtType):
		return "The target type is not known."
	}
	return ""
}

// bind reads an inventory from the request into the stored one.
func bind(c *gin.Context, access teams.Access, inventory *model.Inventory) (teams.Sharing, bool) {
	var input Input
	var sharing teams.Sharing
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The inventory is not valid JSON or is larger than 1 MB.")
		return sharing, false
	}
	if message := input.Validate(); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return sharing, false
	}
	sharing, ok := access.ShareFrom(c, inventory.ID, inventory.UserID, inventory.Shared, input.Shared, input.Teams)
	if !ok {
		return sharing, false
	}
	audit.From(c).Describe("%s: %s %s%s", input.Name, input.TgtType, input.Tgt, sharing.Note)
	inventory.Name, inventory.Description = input.Name, input.Description
	inventory.Tgt, inventory.TgtType, inventory.Shared = input.Tgt, input.TgtType, input.Shared
	return sharing, true
}

func toInventory(inventory model.Inventory, access teams.Access) Inventory {
	editedBy := ""
	if inventory.EditedBy != nil {
		editedBy = inventory.EditedBy.Username
	}
	return Inventory{
		Name: inventory.Name, Description: inventory.Description,
		Tgt: inventory.Tgt, TgtType: inventory.TgtType, Shared: inventory.Shared,
		ID: inventory.ID, Teams: access.Shares(inventory.ID), Owner: inventory.User.Username, EditedBy: editedBy,
		Editable: access.CanEdit(inventory.ID, inventory.UserID), Manageable: access.CanManage(inventory.UserID),
		CreatedAt: inventory.CreatedAt, UpdatedAt: inventory.UpdatedAt,
	}
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" inventories", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" inventories.")
}
