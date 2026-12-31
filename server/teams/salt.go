package teams

import (
	"context"
	"fmt"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

// SaltPrefix starts the names of the groups in Salt's external_auth whose members Agartha chooses.
// It sets them apart from LDAP groups, so that no team can take the place of one.
const SaltPrefix = "agartha/"

const maxSaltGroup = 255

// IsSaltGroup tells whether a team can get the permissions of a group in external_auth.
func IsSaltGroup(name string) bool {
	return len(name) > len(SaltPrefix) && len(name) <= maxSaltGroup && strings.HasPrefix(name, SaltPrefix) &&
		strings.TrimSpace(name) == name && !strings.ContainsAny(name, "%\r\n\x00")
}

// grant is what a user gets in Salt through a team.
type grant struct {
	UserID uint
	Name   string
}

func grants(tx *gorm.DB, team uint) ([]grant, error) {
	var found []grant
	err := tx.Raw(`
		SELECT m.user_id, s.name FROM team_salt_groups s JOIN (
			SELECT team_id, user_id FROM team_members
			UNION SELECT g.team_id, d.user_id FROM `+ByGroup+`
		) m ON m.team_id = s.team_id
		WHERE s.team_id = ?`, team).Scan(&found).Error
	return found, err
}

// Change changes a team, its members or its groups. Those who lose permissions in Salt by that are
// signed out: their Salt token and what Agartha knows about their permissions are from before.
func Change(ctx context.Context, database *gorm.DB, team uint, change func(tx *gorm.DB) error) error {
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := grants(tx, team)
		if err != nil {
			return fmt.Errorf("find the Salt permissions of the team: %w", err)
		}
		if err := change(tx); err != nil || len(before) == 0 {
			return err
		}
		after, err := grants(tx, team)
		if err != nil {
			return fmt.Errorf("find the Salt permissions of the team: %w", err)
		}
		var lost []uint
		for _, item := range before {
			if !slices.Contains(after, item) && !slices.Contains(lost, item.UserID) {
				lost = append(lost, item.UserID)
			}
		}
		if len(lost) == 0 {
			return nil
		}
		sessions := tx.Model(&model.SessionUserMap{}).Select("session_id").Where("user_id IN ?", lost)
		if err := tx.Where("id IN (?)", sessions).Delete(&model.Session{}).Error; err != nil {
			return fmt.Errorf("sign out who lost permissions: %w", err)
		}
		return nil
	})
}
