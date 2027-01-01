package config

import (
	"errors"
	"fmt"
)

const (
	// minKeepDays keeps a typing error from deleting nearly everything.
	minKeepDays = 7
	maxKeepDays = 3650
	// minKeepAuditDays also leaves time to notice a misuse. It must stay longer than a job can take
	// until its audit entry is complete, which is about a week.
	minKeepAuditDays = 30
)

// CleanupOptions set how long Agartha keeps what Salt stores in the database, and its own audit log. 0
// keeps it for good, or until Salt deletes it.
type CleanupOptions struct {
	// JobsDays is for jobs and their returns. The latest highstate of each minion stays.
	JobsDays int `mapstructure:"jobs_days" yaml:"jobs_days"`
	// EventsDays is for the events of the Salt master.
	EventsDays int `mapstructure:"events_days" yaml:"events_days"`
	// AuditDays is for the audit log. It isn't editable on the administration page, because someone
	// could hide what they did by shortening it there.
	AuditDays int `mapstructure:"audit_days" yaml:"audit_days"`
}

func (o CleanupOptions) validate(alerts AlertOptions) error {
	var errs []error
	for _, setting := range []struct {
		key       string
		days, min int
	}{{"cleanup.jobs_days", o.JobsDays, minKeepDays}, {"cleanup.events_days", o.EventsDays, minKeepDays}, {"cleanup.audit_days", o.AuditDays, minKeepAuditDays}} {
		if setting.days != 0 && (setting.days < setting.min || setting.days > maxKeepDays) {
			errs = append(errs, fmt.Errorf("%s must be 0, which deletes nothing, or between %d and %d", setting.key, setting.min, maxKeepDays))
		}
	}
	if o.JobsDays > 0 && o.JobsDays <= alerts.QuietDays {
		// Otherwise all minions would seem to have returned nothing.
		errs = append(errs, errors.New("cleanup.jobs_days must be more than alerts.quiet_days"))
	}
	return errors.Join(errs...)
}
