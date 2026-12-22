package dashboard

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
)

// listedDevices limits the devices that are named for each list. Its count covers all of them.
const listedDevices = 20

// TroubledDevice is a device where the last playbook failed or that it couldn't reach.
type TroubledDevice struct {
	Host        string    `json:"host" example:"pi-lobby"`
	Unreachable bool      `json:"unreachable"`
	Failures    int       `json:"failures"`
	RunID       uint      `json:"run_id" example:"42"`
	RunName     string    `json:"run_name" example:"Update displays"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TroubledList is a device list with such devices.
type TroubledList struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	// Count is how many devices of the list are in trouble. At most 20 are named.
	Count   int              `json:"count"`
	Devices []TroubledDevice `json:"devices"`
}

// SyncProblem is a playbook or a device list whose last look at its source failed.
type SyncProblem struct {
	Kind      string    `json:"kind" enums:"playbook,inventory"`
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	Error     string    `json:"error"`
	CheckedAt time.Time `json:"checked_at"`
}

func addListRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	read := middleware.SaltPermissionRequired(database, middleware.ReadSaltData)
	rg.GET("/dashboard/devices", read, troubledDevices(database))
	rg.GET("/dashboard/sync_problems", read, syncProblems(database))
}

// troubledDevices godoc
//
//	@Summary		Devices in trouble
//	@Description	The device lists that the caller can see, with their devices where the last playbook failed or that it couldn't reach, according to the recaps of Ansible. Lists without such devices are left out, and so are smart lists, whose devices are in other lists.
//	@Tags			Dashboard
//	@Produce		json
//	@Success		200	{array}		TroubledList
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/dashboard/devices [get]
//	@Security		Bearer
func troubledDevices(database *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		audit.From(c).Skip()
		user, ok := middleware.AuthenticatedUser(c)
		if !ok {
			httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
			return
		}
		ctx := c.Request.Context()
		var lists []model.Inventory
		err := database.WithContext(ctx).Select("id", "name", "devices").
			Where(teams.Visible(model.SharedInventory, user.ID)).Where("devices IS NOT NULL").
			Order("lower(name), id").Find(&lists).Error
		if err != nil {
			httputil.NewError(c, http.StatusInternalServerError, "The device lists can't be read.")
			return
		}
		ids := make([]uint, len(lists))
		for i, list := range lists {
			ids[i] = list.ID
		}
		var statuses []model.DeviceStatus
		if len(ids) > 0 {
			err = database.WithContext(ctx).Select("inventory_id", "host", "run_id", "run_name", "recap", "updated_at").
				Where("inventory_id IN ?", ids).
				Where("(recap->>'unreachable')::int > 0 OR (recap->>'failures')::int > 0").
				Order("host").Find(&statuses).Error
			if err != nil {
				httputil.NewError(c, http.StatusInternalServerError, "The status of the devices can't be read.")
				return
			}
		}
		c.JSON(http.StatusOK, troubled(lists, statuses))
	}
}

// troubled groups the statuses in trouble by their lists, leaving out devices the lists no longer have.
func troubled(lists []model.Inventory, statuses []model.DeviceStatus) []TroubledList {
	shown := []TroubledList{}
	for _, list := range lists {
		if list.Devices == nil {
			continue
		}
		listed := map[string]bool{}
		for _, device := range list.Devices.Devices {
			listed[device.Name] = true
		}
		group := TroubledList{ID: list.ID, Name: list.Name, Devices: []TroubledDevice{}}
		for _, status := range statuses {
			recap := status.Recap
			if status.InventoryID != list.ID || !listed[status.Host] || (recap.Unreachable == 0 && recap.Failures == 0) {
				continue
			}
			group.Count++
			if len(group.Devices) < listedDevices {
				group.Devices = append(group.Devices, TroubledDevice{
					Host: status.Host, Unreachable: recap.Unreachable > 0, Failures: recap.Failures,
					RunID: status.RunID, RunName: status.RunName, UpdatedAt: status.UpdatedAt,
				})
			}
		}
		if group.Count > 0 {
			shown = append(shown, group)
		}
	}
	return shown
}

// syncProblems godoc
//
//	@Summary		Sync problems
//	@Description	The playbooks and device lists that the caller can see and whose last look at their Git repository or inventory plugin failed, with the error.
//	@Tags			Dashboard
//	@Produce		json
//	@Success		200	{array}		SyncProblem
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/dashboard/sync_problems [get]
//	@Security		Bearer
func syncProblems(database *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		audit.From(c).Skip()
		user, ok := middleware.AuthenticatedUser(c)
		if !ok {
			httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
			return
		}
		ctx := c.Request.Context()
		var playbooks, inventories []SyncProblem
		err := database.WithContext(ctx).Table("playbooks").
			Select("playbooks.id, playbooks.name, playbook_sources.error, playbook_sources.checked_at").
			Joins("JOIN playbook_sources ON playbook_sources.playbook_id = playbooks.id").
			// Both tables have a user_id, which the condition of teams names alone.
			Where("playbooks.id IN (?)", visible(database, "playbooks", model.SharedPlaybook, user.ID)).
			Where("playbook_sources.error <> ''").
			Scan(&playbooks).Error
		if err == nil {
			err = database.WithContext(ctx).Table("inventories").
				Select("inventories.id, inventories.name, inventory_sources.error, inventory_sources.checked_at").
				Joins("JOIN inventory_sources ON inventory_sources.inventory_id = inventories.id").
				Where("inventories.id IN (?)", visible(database, "inventories", model.SharedInventory, user.ID)).
				Where("inventory_sources.error <> ''").
				Scan(&inventories).Error
		}
		if err != nil {
			httputil.NewError(c, http.StatusInternalServerError, "The sources can't be read.")
			return
		}
		c.JSON(http.StatusOK, problems(playbooks, inventories))
	}
}

// visible selects the IDs of what the user can see in a table.
func visible(database *gorm.DB, table, kind string, user uint) *gorm.DB {
	return database.Table(table).Select("id").Where(teams.Visible(kind, user))
}

// problems lists the failures of both kinds, the latest first.
func problems(playbooks, inventories []SyncProblem) []SyncProblem {
	shown := make([]SyncProblem, 0, len(playbooks)+len(inventories))
	for _, problem := range playbooks {
		problem.Kind = "playbook"
		shown = append(shown, problem)
	}
	for _, problem := range inventories {
		problem.Kind = "inventory"
		shown = append(shown, problem)
	}
	slices.SortStableFunc(shown, func(a, b SyncProblem) int {
		if c := b.CheckedAt.Compare(a.CheckedAt); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return shown
}
