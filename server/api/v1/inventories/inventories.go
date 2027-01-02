package inventories

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/api/v1/saltTrees"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/devices"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/smartlists"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// saltSSHOnly refuses a change that only superusers may make. A device list that salt-ssh uses decides
// where the Salt master connects with its SSH key, for everyone's commands.
const saltSSHOnly = "Only superusers can offer a device list to salt-ssh, and change one that is offered."

// maxBodySize has room for the largest list of devices.
const maxBodySize = 2 << 20

// maxRuns is the highest limit for a runner. Nobody needs a higher one.
const maxRuns = 1000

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
	// DeviceCount is how many devices it lists. The list of inventories leaves out the devices.
	DeviceCount int `json:"device_count"`
	// UsedBy is how many saved jobs of all users run on it.
	UsedBy int `json:"used_by"`
	// UsedByTrees is how many states and pillar written in Agartha choose their minions with it.
	UsedByTrees int `json:"used_by_trees"`
	// Source is the Git repository that the devices come from, or null.
	Source *Source `json:"source"`
	// Warnings tell what a smart list left out.
	Warnings  []string  `json:"warnings,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Input is what a client sends to create or replace an inventory.
type Input struct {
	Name        string `json:"name" example:"Web servers"`
	Description string `json:"description"`
	// Tgt is a Salt target or, for the type devices, the ID of the minion that reaches the devices.
	Tgt string `json:"tgt" example:"web*"`
	// TgtType is one of Salt's target types, or devices.
	TgtType string `json:"tgtType" example:"glob"`
	// Devices are what Ansible manages without a minion, for the type devices.
	Devices *model.DeviceList `json:"devices,omitempty"`
	// Ansible is what playbooks get to know about the minions, for Salt targets.
	Ansible *model.InventoryAnsible `json:"ansible,omitempty"`
	// Smart chooses the devices from other device lists, for the type devices. The devices that it
	// finds for the caller come back in devices, and aren't stored.
	Smart  *model.SmartFilter `json:"smart,omitempty"`
	Shared bool               `json:"shared"`
	// SaltSSH offers the devices of a device list to salt-ssh on the Salt master. Only superusers
	// may switch it on, and change the list while it is on.
	SaltSSH bool `json:"saltSsh"`
	// MaxRuns limits how many playbooks the runner of a device list works on at once, whatever lists
	// they are for. A playbook on this list waits for its turn while there are that many. 0 means that
	// there is no limit. Without it, that stays as it is.
	MaxRuns *int `json:"max_runs" example:"2"`
	// Teams that may use or edit it. Without this list, they stay as they are.
	Teams *[]teams.Share `json:"teams"`
}

type handler struct {
	database *gorm.DB
	syncer   *Syncer
}

// AddRoutes registers the inventories with the caller's Salt authorization middleware, including
// SaltMasterCommands.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, syncer *Syncer) {
	h := handler{database: database, syncer: syncer}
	rg.GET("/inventories", h.list)
	rg.POST("/inventories", h.create)
	rg.POST("/inventories/parse", h.parse)
	rg.POST("/inventories/git", h.look)
	rg.POST("/inventories/lookup", h.startLookup)
	rg.GET("/inventories/lookup/:lookup", h.readLookup)
	rg.PUT("/inventories/:id/source", h.setSource)
	rg.DELETE("/inventories/:id/source", h.removeSource)
	rg.POST("/inventories/:id/sync", h.syncSource)
	rg.GET("/inventories/:id", h.get)
	rg.GET("/inventories/:id/statuses", h.statuses)
	rg.POST("/inventories/smart", h.preview)
	rg.PUT("/inventories/:id", h.update)
	rg.DELETE("/inventories/:id", h.remove)
}

// list retrieves the caller's inventories and the shared ones.
//
//	@Summary		List inventories.
//	@Description	Returns the caller's own named targets and those that are shared with everyone or the caller's teams, ordered by name, without the devices that they list. Commands, playbooks and steps use one with the target type "inventory" and its ID as the target.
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
	err := h.database.WithContext(c.Request.Context()).Preload("User").Preload("EditedBy").Preload("Source.User").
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
	trees, err := saltTrees.CountByInventory(h.database.WithContext(c.Request.Context()))
	if err != nil {
		fail(c, "list", err)
		return
	}
	used := uses(jobs)
	shown := make([]Inventory, len(stored))
	for i, inventory := range stored {
		shown[i] = toInventory(inventory, access)
		shown[i].Devices = nil
		shown[i].UsedBy = used[strconv.FormatUint(uint64(inventory.ID), 10)]
		shown[i].UsedByTrees = trees[inventory.ID]
	}
	c.JSON(http.StatusOK, shown)
}

// get retrieves an inventory with its devices.
//
//	@Summary		Get an inventory.
//	@Description	Returns an inventory that the caller may use, with the devices that it lists. How many jobs use it is only in the list.
//	@Tags			Inventories
//	@Produce		json
//	@Param			id	path		int	true	"Inventory ID"
//	@Success		200	{object}	Inventory
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/{id} [get]
//	@Security		Bearer
func (h handler) get(c *gin.Context) {
	user, inventory, access, ok := h.find(c)
	if !ok {
		return
	}
	var warnings []string
	if inventory.Smart != nil {
		found, err := smartlists.Resolve(c.Request.Context(), h.database, user.ID, *inventory.Smart, nil)
		if err != nil {
			fail(c, "find the devices of", err)
			return
		}
		inventory.Devices, warnings = &found.List, found.Warnings
	}
	shown := toInventory(inventory, access)
	shown.Warnings = warnings
	c.JSON(http.StatusOK, shown)
}

// Found is what a filter finds.
type Found struct {
	Devices model.DeviceList `json:"devices"`
	// Sources tell for each device the list that it came from.
	Sources  map[string]uint `json:"sources"`
	Warnings []string        `json:"warnings"`
}

// preview finds the devices that a filter chooses.
//
//	@Summary		Try a filter for a smart list.
//	@Description	Returns the devices that a filter chooses among the device lists that the caller may use, as a smart list would list them for the caller, without storing anything. Each list that devices come from becomes a group, named list_ and the name of the list, with the variables that the list sets for all of its devices.
//	@Tags			Inventories
//	@Accept			json
//	@Produce		json
//	@Param			filter	body		model.SmartFilter	true	"Filter"
//	@Success		200		{object}	Found
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/smart [post]
//	@Security		Bearer
func (h handler) preview(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	audit.From(c).Skip()
	var filter model.SmartFilter
	if err := c.ShouldBindJSON(&filter); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The filter is not valid JSON.")
		return
	}
	if problem := smartlists.Validate(filter); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	found, err := smartlists.Resolve(c.Request.Context(), h.database, user.ID, filter, nil)
	if err != nil {
		fail(c, "find the devices of", err)
		return
	}
	if found.Warnings == nil {
		found.Warnings = []string{}
	}
	c.JSON(http.StatusOK, Found{Devices: found.List, Sources: found.Sources, Warnings: found.Warnings})
}

// DeviceStatus is what the last playbook on a device found: how it went, and the facts that Ansible
// gathered there.
type DeviceStatus struct {
	Host    string          `json:"host" example:"pi-lobby"`
	RunID   uint            `json:"run_id" example:"42"`
	RunName string          `json:"run_name" example:"Update displays"`
	Recap   model.HostRecap `json:"recap"`
	// Facts are missing until a playbook gathered them.
	Facts     map[string]any `json:"facts" swaggertype:"object"`
	FactsAt   *time.Time     `json:"facts_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// statuses retrieves what the last playbooks found on the devices of an inventory.
//
//	@Summary		Get the status of devices.
//	@Description	Returns, for each device that the inventory still lists, how the last playbook from a runner went there and the facts that Ansible last gathered, without the environment of the shell. Devices that no playbook reached yet are left out.
//	@Tags			Inventories
//	@Produce		json
//	@Param			id	path		int	true	"Inventory ID"
//	@Success		200	{array}		DeviceStatus
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/{id}/statuses [get]
//	@Security		Bearer
func (h handler) statuses(c *gin.Context) {
	user, inventory, _, ok := h.find(c)
	if !ok {
		return
	}
	audit.From(c).Skip()
	shown := []DeviceStatus{}
	// A smart list shows what is known about the devices in the lists that they come from.
	sources := map[string]uint{}
	if inventory.Smart != nil {
		found, err := smartlists.Resolve(c.Request.Context(), h.database, user.ID, *inventory.Smart, nil)
		if err != nil {
			fail(c, "find the devices of", err)
			return
		}
		sources = found.Sources
	} else if inventory.Devices != nil {
		for _, device := range inventory.Devices.Devices {
			sources[device.Name] = inventory.ID
		}
	}
	if len(sources) == 0 {
		c.JSON(http.StatusOK, shown)
		return
	}
	pairs := make([][]any, 0, len(sources))
	for host, list := range sources {
		pairs = append(pairs, []any{list, host})
	}
	var stored []model.DeviceStatus
	err := h.database.WithContext(c.Request.Context()).
		Where("(inventory_id, host) IN ?", pairs).Order("host").Find(&stored).Error
	if err != nil {
		fail(c, "load the status of the devices of", err)
		return
	}
	for _, status := range stored {
		shown = append(shown, DeviceStatus{
			Host: status.Host, RunID: status.RunID, RunName: status.RunName, Recap: status.Recap,
			Facts: status.Facts, FactsAt: status.FactsAt, UpdatedAt: status.UpdatedAt,
		})
	}
	c.JSON(http.StatusOK, shown)
}

// Text is an Ansible inventory file.
type Text struct {
	Content string `json:"content"`
}

// Parsed is what an Ansible inventory file lists.
type Parsed struct {
	model.DeviceList
	// Warnings tell what was left out or changed.
	Warnings []string `json:"warnings"`
}

// parse reads an Ansible inventory.
//
//	@Summary		Read an Ansible inventory.
//	@Description	Turns an Ansible inventory into the devices of an inventory, without storing anything. It reads INI and YAML files and the output of "ansible-inventory --list", and leaves out passwords.
//	@Tags			Inventories
//	@Accept			json
//	@Produce		json
//	@Param			text	body		Text	true	"Contents of the file"
//	@Success		200		{object}	Parsed
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Router			/api/v1/inventories/parse [post]
//	@Security		Bearer
func (h handler) parse(c *gin.Context) {
	var text Text
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&text); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The file is larger than 2 MB or can't be read.")
		return
	}
	list, warnings, err := devices.Parse(text.Content)
	if err != nil {
		message := err.Error()
		httputil.NewError(c, http.StatusBadRequest, strings.ToUpper(message[:1])+message[1:]+".")
		return
	}
	c.JSON(http.StatusOK, Parsed{DeviceList: list, Warnings: warnings})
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
		if err := tx.Omit("User", "EditedBy", "Source").Create(&inventory).Error; err != nil {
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
//	@Description	The jobs that use it run on the new target from then on. States and pillar written in Agartha follow too if the Salt permissions of the caller cover the new target, and otherwise keep the old one. The owner can change an inventory, and so can teams with the edit role. Superusers can also change shared ones. Only the owner and superusers can change with whom it is shared. If someone other than the owner changes the target, the variables or the groups, schedules, webhooks and API tokens can't use it until the owner saves it.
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
	before := inventory
	sharing, ok := bind(c, access, &inventory)
	if !ok {
		return
	}
	switch {
	case inventory.UserID == user.ID:
		inventory.EditedByID, inventory.EditedBy = nil, nil
	case inventory.Tgt != before.Tgt || inventory.TgtType != before.TgtType || !same(inventory.Devices, before.Devices) || !same(inventory.Ansible, before.Ansible) || !same(inventory.Smart, before.Smart):
		inventory.EditedByID, inventory.EditedBy = &user.ID, &user
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := CheckFollowed(tx, inventory); err != nil {
			return err
		}
		err := tx.Omit("User", "EditedBy", "Source").
			Select("Name", "Description", "Tgt", "TgtType", "Devices", "Ansible", "Smart", "Shared", "SaltSSH", "MaxRuns", "EditedByID", "UpdatedAt").Updates(&inventory).Error
		if err != nil {
			return err
		}
		if err := saltTrees.FollowInventory(tx, inventory, saltaccess.From(c)); err != nil || sharing.Note == "" {
			return err
		}
		return teams.Save(tx, model.SharedInventory, inventory.ID, sharing.Teams)
	})
	if errors.Is(err, ErrFollows) {
		httputil.NewError(c, http.StatusBadRequest, "The devices come from what the inventory follows, so change them there. If they just changed, reload the page.")
		return
	}
	if err != nil {
		fail(c, "update", err)
		return
	}
	h.answer(c, http.StatusOK, user, inventory)
}

func same(a, b any) bool {
	first, errFirst := json.Marshal(a)
	second, errSecond := json.Marshal(b)
	return errFirst == nil && errSecond == nil && bytes.Equal(first, second)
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
//	@Description	Jobs that use it don't run until they get another target. States and pillar written in Agartha keep its last target. Only the owner can delete an inventory, not teams with the edit role. Superusers can also delete shared ones.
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

// findEditable loads the requested inventory if the caller may change it.
func (h handler) findEditable(c *gin.Context) (model.AuthUser, model.Inventory, teams.Access, bool) {
	user, inventory, access, ok := h.find(c)
	switch {
	case !ok:
	case !access.CanEdit(inventory.ID, inventory.UserID):
		httputil.NewError(c, http.StatusForbidden, "Only the owner and teams with the edit role can change this inventory.")
		ok = false
	case inventory.SaltSSH && !access.Superuser():
		httputil.NewError(c, http.StatusForbidden, saltSSHOnly)
		ok = false
	}
	return user, inventory, access, ok
}

// find loads the requested inventory. One that the caller can't see looks like a missing one.
func (h handler) find(c *gin.Context) (model.AuthUser, model.Inventory, teams.Access, bool) {
	var inventory model.Inventory
	var access teams.Access
	user, ok := currentUser(c)
	if !ok {
		return user, inventory, access, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).Preload("User").Preload("EditedBy").Preload("Source.User").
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
	case input.MaxRuns != nil && (*input.MaxRuns < 0 || *input.MaxRuns > maxRuns):
		return fmt.Sprintf("The limit of runs must be between 1 and %d, or 0 for none.", maxRuns)
	case input.MaxRuns != nil && *input.MaxRuns > 0 && input.TgtType != model.TargetDevices:
		return "Only device lists have a runner whose runs can be limited."
	case input.Name == "" || utf8.RuneCountInString(input.Name) > 255:
		return "A name with at most 255 characters is required."
	case input.TgtType == model.TargetDevices && !input.Ansible.Empty():
		return "The variables and groups of devices belong to the list of devices."
	case input.Smart != nil && input.TgtType != model.TargetDevices:
		return "Only device lists can choose their devices with a filter."
	case input.Smart != nil && input.SaltSSH:
		return "A smart list can't be offered to salt-ssh. Offer the lists that it looks in."
	case input.Smart != nil:
		if !devices.ValidRunner(input.Tgt) {
			return "The runner must be the ID of one minion."
		}
		input.Devices = nil
		smartlists.Normalize(input.Smart)
		return smartlists.Validate(*input.Smart)
	case input.TgtType == model.TargetDevices:
		return input.validateDevices()
	case input.SaltSSH:
		return "Only device lists can be offered to salt-ssh."
	case input.Devices != nil:
		return "Only inventories of the type devices can list devices."
	case input.Tgt == "":
		return "A target is required."
	case !runs.SaltTarget(input.TgtType):
		return "The target type is not known."
	}
	if input.Ansible.Empty() {
		input.Ansible = nil
		return ""
	}
	return devices.ValidateMinions(*input.Ansible)
}

func (input *Input) validateDevices() string {
	if !devices.ValidRunner(input.Tgt) {
		return "The runner must be the ID of one minion."
	}
	if input.Devices == nil {
		return "The devices are missing."
	}
	return devices.Validate(input.Devices)
}

// ApplyLimit puts the limit of the runner into a stored inventory.
func (input *Input) ApplyLimit(inventory *model.Inventory) {
	if input.MaxRuns != nil {
		inventory.MaxRuns = *input.MaxRuns
	}
	if inventory.TgtType != model.TargetDevices {
		inventory.MaxRuns = 0
	}
}

// bind reads an inventory from the request into the stored one.
func bind(c *gin.Context, access teams.Access, inventory *model.Inventory) (teams.Sharing, bool) {
	var input Input
	var sharing teams.Sharing
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The inventory is not valid JSON or is larger than 2 MB.")
		return sharing, false
	}
	if message := input.Validate(); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return sharing, false
	}
	if input.SaltSSH != inventory.SaltSSH && !access.Superuser() {
		httputil.NewError(c, http.StatusForbidden, saltSSHOnly)
		return sharing, false
	}
	sharing, ok := access.ShareFrom(c, inventory.ID, inventory.UserID, inventory.Shared, input.Shared, input.Teams)
	if !ok {
		return sharing, false
	}
	if input.Smart != nil {
		audit.From(c).Describe("%s: smart list from %s%s", input.Name, input.Tgt, sharing.Note)
	} else if input.Devices != nil {
		offered := ""
		if input.SaltSSH {
			offered = ", offered to salt-ssh"
		}
		audit.From(c).Describe("%s: %d devices from %s%s%s", input.Name, len(input.Devices.Devices), input.Tgt, offered, sharing.Note)
	} else {
		audit.From(c).Describe("%s: %s %s%s", input.Name, input.TgtType, input.Tgt, sharing.Note)
	}
	inventory.Name, inventory.Description = input.Name, input.Description
	inventory.Tgt, inventory.TgtType, inventory.Shared = input.Tgt, input.TgtType, input.Shared
	inventory.Devices, inventory.Ansible, inventory.SaltSSH = input.Devices, input.Ansible, input.SaltSSH
	inventory.Smart = input.Smart
	input.ApplyLimit(inventory)
	return sharing, true
}

func toInventory(inventory model.Inventory, access teams.Access) Inventory {
	editedBy := ""
	if inventory.EditedBy != nil {
		editedBy = inventory.EditedBy.Username
	}
	count := 0
	if inventory.Devices != nil {
		count = len(inventory.Devices.Devices)
	}
	return Inventory{
		DeviceCount: count, Source: toSource(inventory.Source), Devices: inventory.Devices, Ansible: inventory.Ansible, Smart: inventory.Smart,
		Name: inventory.Name, Description: inventory.Description,
		Tgt: inventory.Tgt, TgtType: inventory.TgtType, Shared: inventory.Shared, SaltSSH: inventory.SaltSSH, MaxRuns: &inventory.MaxRuns,
		ID: inventory.ID, Teams: access.Shares(inventory.ID), Owner: inventory.User.Username, EditedBy: editedBy,
		Editable:   access.CanEdit(inventory.ID, inventory.UserID) && (!inventory.SaltSSH || access.Superuser()),
		Manageable: access.CanManage(inventory.UserID) && (!inventory.SaltSSH || access.Superuser()),
		CreatedAt:  inventory.CreatedAt, UpdatedAt: inventory.UpdatedAt,
	}
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" inventories", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" inventories.")
}
