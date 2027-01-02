package saltTrees

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/teams"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// maxTarget is the longest target. Lists of minions can be long.
const maxTarget = 4096

// Inventory is a saved inventory whose minions get states or pillar.
type Inventory struct {
	ID   uint   `json:"id"`
	Name string `json:"name" example:"Web servers"`
	// Tgt and TgtType are the target that Salt uses.
	Tgt     string `json:"tgt" example:"web*"`
	TgtType string `json:"tgtType" example:"glob"`
	// State tells whether that is the target of the inventory. It isn't if the inventory was deleted, or
	// if it changed and whoever did that may not use the new target here.
	State string `json:"state" enums:"current,changed,deleted"`
}

// may reports whether the user may give states or pillar to all minions of a target.
func may(kind string, target saltaccess.Target, scope saltaccess.Scope) bool {
	if kind == model.TreeStates {
		return scope.AppliesStatesToTarget(target)
	}
	return scope.SeesTarget(target)
}

// refusal tells that the user may not use a target.
func refusal(kind, name string, scope saltaccess.Scope) string {
	targets, problem := scope.Targets, fmt.Sprintf("Your Salt permissions don't cover %s.", name)
	if kind == model.TreeStates {
		targets = scope.StateTargets
		problem = fmt.Sprintf("Your Salt permissions don't let you run state.apply on %s, where these states are part of the highstate.", name)
	}
	if len(targets) > 0 {
		problem += " Use single minions, or a target from your permissions, which you can narrow down with \"and\": " + strings.Join(targets, ", ") + "."
	}
	return problem
}

// checkMinions returns what is wrong with the targets, or an empty text. Users can only add minions that
// Salt lets them see to pillar, so that they can't put data into the pillar of everyone. States run on
// the minions, so for those Salt must let them apply states.
func checkMinions(kind string, minions, before []string, scope saltaccess.Scope) string {
	if len(minions) > maxPatterns {
		return fmt.Sprintf("Choose at most %d targets.", maxPatterns)
	}
	for _, expression := range minions {
		if len(expression) > maxTarget || strings.ContainsFunc(expression, unicode.IsControl) {
			return fmt.Sprintf("A target can have at most %d characters, and no control characters.", maxTarget)
		}
		target, err := saltaccess.ReadTarget(expression, "compound")
		if err != nil {
			return fmt.Sprintf("%q is not a valid target: %s.", expression, err)
		}
		if !slices.Contains(before, expression) && !may(kind, target, scope) {
			return refusal(kind, expression, scope)
		}
	}
	return ""
}

// useInventories finds the targets of the chosen inventories, or returns what is wrong with them. Those
// that were chosen before keep the target that they had if the user can't see the inventory, or may not
// use its new target. With all, the user needs permissions for these too.
func useInventories(ctx context.Context, database *gorm.DB, user model.AuthUser, kind string, ids []uint, before []model.TreeInventory, all bool, scope saltaccess.Scope) ([]model.TreeInventory, string, error) {
	chosen := []model.TreeInventory{}
	if len(ids) == 0 {
		return chosen, "", nil
	}
	if len(ids) > maxPatterns {
		return nil, fmt.Sprintf("Choose at most %d inventories.", maxPatterns), nil
	}
	var visible []model.Inventory
	err := database.WithContext(ctx).Select("id", "name", "tgt", "tgt_type").
		Where(teams.Visible(model.SharedInventory, user.ID)).Where("id IN ?", ids).Find(&visible).Error
	if err != nil {
		return nil, "", err
	}
	for _, id := range ids {
		if slices.ContainsFunc(chosen, func(other model.TreeInventory) bool { return other.ID == id }) {
			continue
		}
		had := slices.IndexFunc(before, func(other model.TreeInventory) bool { return other.ID == id })
		found := slices.IndexFunc(visible, func(inventory model.Inventory) bool { return inventory.ID == id })
		problem := "An inventory was deleted or isn't shared with you."
		if found >= 0 {
			var use model.TreeInventory
			if use, problem = snapshot(kind, visible[found], scope); problem == "" {
				chosen = append(chosen, use)
				continue
			}
		}
		if had < 0 {
			return nil, problem, nil
		}
		if all {
			old := before[had]
			target, err := saltaccess.ReadTarget(old.Tgt, old.TgtType)
			if err != nil || !may(kind, target, scope) {
				return nil, refusal(kind, "the inventory "+old.Name, scope), nil
			}
		}
		chosen = append(chosen, before[had])
	}
	return chosen, "", nil
}

// snapshot returns the target of an inventory, or why the user can't use it here.
func snapshot(kind string, inventory model.Inventory, scope saltaccess.Scope) (model.TreeInventory, string) {
	use := model.TreeInventory{ID: inventory.ID, Name: inventory.Name, Tgt: inventory.Tgt, TgtType: inventory.TgtType}
	if inventory.TgtType == model.TargetDevices {
		return use, "The inventory " + inventory.Name + " lists devices without a minion, so Salt can't give them states or pillar."
	}
	target, err := saltaccess.ReadTarget(inventory.Tgt, inventory.TgtType)
	if err != nil {
		return use, fmt.Sprintf("The inventory %s can't be used: %s.", inventory.Name, err)
	}
	if !may(kind, target, scope) {
		return use, refusal(kind, "the inventory "+inventory.Name, scope)
	}
	return use, ""
}

// FollowInventory gives states and pillar the new target of an inventory that a user changes. Where the
// permissions of that user don't cover it, the old target stays until someone else saves them again.
func FollowInventory(tx *gorm.DB, inventory model.Inventory, scope saltaccess.Scope) error {
	var trees []model.SaltTree
	// This waits for others who change the same ones now, so that neither change gets lost.
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "kind", "inventories").Scopes(using(inventory.ID)).Order("id").Find(&trees).Error
	if err != nil {
		return err
	}
	for _, tree := range trees {
		use, problem := snapshot(tree.Kind, inventory, scope)
		index := slices.IndexFunc(tree.Inventories, func(other model.TreeInventory) bool { return other.ID == inventory.ID })
		if problem != "" || index < 0 || tree.Inventories[index] == use {
			continue
		}
		tree.Inventories[index] = use
		if err := tx.Model(&tree).Select("Inventories").UpdateColumns(&tree).Error; err != nil {
			return err
		}
	}
	return nil
}

func using(inventory uint) func(*gorm.DB) *gorm.DB {
	return func(query *gorm.DB) *gorm.DB {
		return query.Where("inventories @> jsonb_build_array(jsonb_build_object('id', ?::bigint))", inventory)
	}
}

// CountByInventory returns how many states and pillar of all users use each inventory.
func CountByInventory(database *gorm.DB) (map[uint]int, error) {
	var trees []model.SaltTree
	if err := database.Select("id", "inventories").Where("inventories <> '[]'").Find(&trees).Error; err != nil {
		return nil, err
	}
	count := map[uint]int{}
	for _, tree := range trees {
		for _, inventory := range tree.Inventories {
			count[inventory.ID]++
		}
	}
	return count, nil
}

// inventoriesOf tells for the inventories of each tree whether their target is still the same.
func inventoriesOf(database *gorm.DB, trees ...model.SaltTree) (map[uint][]Inventory, error) {
	var ids []uint
	for _, tree := range trees {
		for _, inventory := range tree.Inventories {
			ids = append(ids, inventory.ID)
		}
	}
	current := map[uint]model.Inventory{}
	if len(ids) > 0 {
		var stored []model.Inventory
		if err := database.Select("id", "tgt", "tgt_type").Where("id IN ?", ids).Find(&stored).Error; err != nil {
			return nil, err
		}
		for _, inventory := range stored {
			current[inventory.ID] = inventory
		}
	}
	shown := make(map[uint][]Inventory, len(trees))
	for _, tree := range trees {
		shown[tree.ID] = []Inventory{}
		for _, use := range tree.Inventories {
			state := "current"
			if inventory, exists := current[use.ID]; !exists {
				state = "deleted"
			} else if inventory.Tgt != use.Tgt || inventory.TgtType != use.TgtType {
				state = "changed"
			}
			shown[tree.ID] = append(shown[tree.ID], Inventory{ID: use.ID, Name: use.Name, Tgt: use.Tgt, TgtType: use.TgtType, State: state})
		}
	}
	return shown, nil
}
