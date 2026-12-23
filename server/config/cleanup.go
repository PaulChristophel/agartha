package config

import (
	"errors"
	"fmt"
)

const (
	// minKeepDays keeps a typing error from deleting nearly everything.
	minKeepDays = 7
	maxKeepDays = 3650
)

// CleanupOptions set how long Agartha keeps what Salt stores in the database. 0 keeps it for good, or
// until Salt deletes it.
type CleanupOptions struct {
	// JobsDays is for jobs and their returns. The latest highstate of each minion stays.
	JobsDays int `mapstructure:"jobs_days" yaml:"jobs_days"`
	// EventsDays is for the events of the Salt master.
	EventsDays int `mapstructure:"events_days" yaml:"events_days"`
}

func (o CleanupOptions) validate(alerts AlertOptions) error {
	var errs []error
	for _, setting := range []struct {
		key  string
		days int
	}{{"cleanup.jobs_days", o.JobsDays}, {"cleanup.events_days", o.EventsDays}} {
		if setting.days != 0 && (setting.days < minKeepDays || setting.days > maxKeepDays) {
			errs = append(errs, fmt.Errorf("%s must be 0, which deletes nothing, or between %d and %d", setting.key, minKeepDays, maxKeepDays))
		}
	}
	if o.JobsDays > 0 && o.JobsDays <= alerts.QuietDays {
		// Otherwise all minions would seem to have returned nothing.
		errs = append(errs, errors.New("cleanup.jobs_days must be more than alerts.quiet_days"))
	}
	return errors.Join(errs...)
}
