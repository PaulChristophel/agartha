package config

import (
	"errors"
	"fmt"
	"slices"
)

const maxQuietDays = 90

// AlertOptions set which problems Agartha tells about by itself.
type AlertOptions struct {
	// Channel is the name of a notification channel. Without one there are no alerts.
	Channel string `mapstructure:"channel" yaml:"channel"`
	// QuietDays is how long an accepted minion may return nothing. 0 turns this alert off.
	QuietDays int `mapstructure:"quiet_days" yaml:"quiet_days"`
	// Conformity tells about minions that no longer conform with their highstate.
	Conformity bool `mapstructure:"conformity" yaml:"conformity"`
	// NewKeys tells about keys that wait to be accepted.
	NewKeys bool `mapstructure:"new_keys" yaml:"new_keys"`
	// Failures tells about functions that fail far more often than in the two weeks before.
	Failures bool `mapstructure:"failures" yaml:"failures"`
}

func (o AlertOptions) validate(channels []NotificationChannel) error {
	var errs []error
	if o.Channel != "" && !slices.ContainsFunc(channels, func(channel NotificationChannel) bool { return channel.Name == o.Channel }) {
		errs = append(errs, fmt.Errorf("alerts.channel: there is no channel %q in notifications.channels", o.Channel))
	}
	if o.QuietDays < 0 || o.QuietDays > maxQuietDays {
		errs = append(errs, fmt.Errorf("alerts.quiet_days must be between 0 and %d", maxQuietDays))
	}
	return errors.Join(errs...)
}
