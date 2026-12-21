package runs

import (
	"context"
	"errors"
	"slices"
	"strconv"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

// SaltTarget tells whether Salt knows the type of target.
func SaltTarget(tgtType string) bool {
	return tgtType != model.TargetInventory && slices.Contains(targetTypes, tgtType)
}

// ResolveTarget replaces an inventory in a command or a playbook with its target. It can return what
// is wrong instead. An unattended job may only use inventories of the user, because others could
// otherwise choose where it runs with the user's rights.
func ResolveTarget(ctx context.Context, database *gorm.DB, user model.AuthUser, command *model.JobCommand, playbook *model.PlaybookJob, unattended bool) (string, error) {
	tgt, tgtType := &command.Tgt, &command.TgtType
	if playbook != nil {
		tgt, tgtType = &playbook.Tgt, &playbook.TgtType
	}
	if *tgtType != model.TargetInventory || (playbook == nil && !targeted(*command)) {
		return "", nil
	}
	missing := "The inventory was deleted or isn't shared any more."
	id, err := strconv.ParseUint(*tgt, 10, 63)
	if err != nil {
		return missing, nil
	}
	var inventory model.Inventory
	err = database.WithContext(ctx).Where("user_id = ? OR shared", user.ID).First(&inventory, id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return missing, nil
	case err != nil:
		return "", err
	case unattended && inventory.UserID != user.ID:
		return "The inventory " + inventory.Name + " belongs to someone else. Save a copy of it for scheduled jobs.", nil
	}
	*tgt, *tgtType = inventory.Tgt, inventory.TgtType
	return "", nil
}

// CheckTarget returns what is wrong with the inventory that a command or a playbook names, if any.
func CheckTarget(ctx context.Context, database *gorm.DB, user model.AuthUser, command model.JobCommand, playbook *model.PlaybookJob, unattended bool) (string, error) {
	if playbook != nil {
		copied := *playbook
		playbook = &copied
	}
	return ResolveTarget(ctx, database, user, &command, playbook, unattended)
}
