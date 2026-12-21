package runs

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"gorm.io/gorm"
)

// SaltTarget tells whether Salt knows the type of target.
func SaltTarget(tgtType string) bool {
	return tgtType != model.TargetInventory && slices.Contains(targetTypes, tgtType)
}

// ResolveTarget replaces an inventory in a command or a playbook with its target. It can return what
// is wrong instead. What may be used depends on how the job starts, because others could
// otherwise choose where it runs with the user's rights.
func ResolveTarget(ctx context.Context, database *gorm.DB, user model.AuthUser, command *model.JobCommand, playbook *model.PlaybookJob, start Start) (string, error) {
	tgt, tgtType := &command.Tgt, &command.TgtType
	if playbook != nil {
		tgt, tgtType = &playbook.Tgt, &playbook.TgtType
	}
	if playbook != nil {
		playbook.Devices = nil
	}
	if *tgtType != model.TargetInventory || (playbook == nil && !targeted(*command)) {
		if playbook != nil && playbook.Place == model.OnRunner {
			return "A run from a runner needs an inventory that lists devices.", nil
		}
		return "", nil
	}
	onRunner := playbook != nil && playbook.Place == model.OnRunner
	missing := "The inventory was deleted or isn't shared any more."
	id, err := strconv.ParseUint(*tgt, 10, 63)
	if err != nil {
		return missing, nil
	}
	var inventory model.Inventory
	err = database.WithContext(ctx).Where(teams.Visible(model.SharedInventory, user.ID)).First(&inventory, id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return missing, nil
	case err != nil:
		return "", err
	}
	if problem := start.refuse(user.ID, inventory.UserID, inventory.EditedByID, "the inventory "+inventory.Name); problem != "" {
		return strings.ToUpper(problem[:1]) + problem[1:], nil
	}
	switch {
	case inventory.TgtType != model.TargetDevices && onRunner:
		return "The inventory " + inventory.Name + " lists no devices, so it can't be used from a runner.", nil
	case inventory.TgtType != model.TargetDevices:
	case !onRunner:
		return "The inventory " + inventory.Name + " lists devices without a minion. Only playbooks from a runner can use it.", nil
	case inventory.Devices == nil:
		return "The inventory " + inventory.Name + " is empty.", nil
	default:
		// The target stays, so that the history shows it and the job can be started again.
		playbook.Devices = &model.DeviceTarget{Runner: inventory.Tgt, List: *inventory.Devices}
		return "", nil
	}
	*tgt, *tgtType = inventory.Tgt, inventory.TgtType
	return "", nil
}

// CheckTarget returns what is wrong with the inventory that a command or a playbook names, if any.
func CheckTarget(ctx context.Context, database *gorm.DB, user model.AuthUser, command model.JobCommand, playbook *model.PlaybookJob, start Start) (string, error) {
	if playbook != nil {
		copied := *playbook
		playbook = &copied
	}
	return ResolveTarget(ctx, database, user, &command, playbook, start)
}
