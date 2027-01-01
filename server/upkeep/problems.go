package upkeep

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// usualQuietDays applies if the alert for quiet minions is off.
const usualQuietDays = 3

// QuietDays is how long a minion returns nothing before it counts as quiet.
func (s *Service) QuietDays() int {
	if days := s.Options().Alerts.QuietDays; days > 0 {
		return days
	}
	return usualQuietDays
}

// Problems finds the minions or functions that have a problem of a kind now, sorted, whether or not
// anyone is told about it. It returns false if nothing is known, because Salt keeps its keys
// elsewhere.
func (s *Service) Problems(ctx context.Context, kind string) (subjects []string, known bool, err error) {
	database := s.Database.WithContext(ctx)
	hasKeys := (kind == AlertKey || kind == AlertQuiet) && database.Migrator().HasTable(s.Tables.SaltKeys)
	switch kind {
	case AlertQuiet:
		subjects, err = s.quiet(database, s.QuietDays(), hasKeys)
	case AlertConformity:
		subjects, err = notConforming(database)
	case AlertKey:
		if !hasKeys {
			return nil, false, nil
		}
		subjects, err = s.waitingKeys(database)
	case AlertFailures:
		subjects, err = failing(database, time.Now())
	default:
		return nil, false, fmt.Errorf("unknown kind of problem %q", kind)
	}
	slices.Sort(subjects)
	return slices.Compact(subjects), err == nil, err
}
