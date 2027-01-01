package runs

import (
	"fmt"
	"slices"
	"strings"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

// During a change freeze, nothing starts on its own: schedules, webhooks and API tokens have to wait
// or are refused, and rollouts pause before their next step. What someone starts by hand meanwhile goes
// ahead, because that person is there to decide. What is running already isn't stopped.

const (
	// maxFreeze is the longest single freeze, and maxFreezeMinutes the longest one that comes back.
	maxFreeze        = 366 * 24 * time.Hour
	maxFreezeMinutes = 7 * 24 * 60
	// checkedTimes is how many starts of a recurring freeze are looked at for overlaps.
	checkedTimes = 60
	// clockChange is how much closer two starts can be when summer time begins.
	clockChange = time.Hour
)

// FrozenError tells that a change freeze refuses a run. Its text is a sentence to show.
type FrozenError struct{ message string }

func (e *FrozenError) Error() string { return e.message }

// activeFreeze is a freeze that is on, from when to when.
type activeFreeze struct {
	model.ChangeFreeze
	from, until time.Time
}

// FreezePeriod returns from when to when a freeze is on at a time, or false if it isn't.
func FreezePeriod(freeze model.ChangeFreeze, now time.Time) (from, until time.Time, on bool) {
	if !freeze.Enabled {
		return from, until, false
	}
	if freeze.Cron == "" {
		if freeze.StartsAt == nil || freeze.EndsAt == nil {
			return from, until, false
		}
		from, until = *freeze.StartsAt, *freeze.EndsAt
		return from, until, !now.Before(from) && now.Before(until)
	}
	length := time.Duration(freeze.Duration) * time.Minute
	from, err := Next(freeze.Cron, freeze.TimeZone, now.Add(-length))
	if err != nil || from.After(now) {
		return time.Time{}, time.Time{}, false
	}
	return from, from.Add(length), true
}

// NextFreeze returns when a freeze begins next, or nil if it doesn't.
func NextFreeze(freeze model.ChangeFreeze, now time.Time) *time.Time {
	switch {
	case !freeze.Enabled:
		return nil
	case freeze.Cron == "":
		if freeze.StartsAt == nil || !freeze.StartsAt.After(now) {
			return nil
		}
		return freeze.StartsAt
	}
	next, err := Next(freeze.Cron, freeze.TimeZone, now)
	if err != nil {
		return nil
	}
	return &next
}

// ValidateFreeze returns what is wrong with the times of a freeze, or an empty text.
func ValidateFreeze(freeze model.ChangeFreeze, now time.Time) string {
	if freeze.TimeZone == "" || freeze.TimeZone == "Local" {
		return "The time zone is not known."
	}
	if _, err := time.LoadLocation(freeze.TimeZone); err != nil {
		return "The time zone is not known."
	}
	if freeze.Cron == "" {
		switch {
		case freeze.StartsAt == nil || freeze.EndsAt == nil:
			return "A freeze needs a start and an end, or a time at which it comes back."
		case !freeze.EndsAt.After(*freeze.StartsAt):
			return "The freeze has to end after it starts."
		case freeze.EndsAt.Sub(*freeze.StartsAt) > maxFreeze:
			return "A freeze can last a year at most."
		}
		return ""
	}
	switch {
	case freeze.StartsAt != nil || freeze.EndsAt != nil:
		return "A freeze that comes back has no single start or end."
	case freeze.Duration < 1 || freeze.Duration > maxFreezeMinutes:
		return "A freeze that comes back lasts between 1 minute and 7 days."
	}
	last, err := Next(freeze.Cron, freeze.TimeZone, now)
	if err != nil {
		return sentence(err)
	}
	length := time.Duration(freeze.Duration) * time.Minute
	for range checkedTimes {
		next, err := Next(freeze.Cron, freeze.TimeZone, last)
		if err != nil {
			break
		}
		if next.Sub(last) < length-clockChange || (length <= clockChange && next.Sub(last) < length) {
			return "The freeze would start again before it ends. Make it shorter or let it come back less often."
		}
		last = next
	}
	return ""
}

// loadFreezes returns the freezes that are on.
func loadFreezes(tx *gorm.DB, now time.Time) ([]activeFreeze, error) {
	var stored []model.ChangeFreeze
	// Single ones that are over stay in the list on the page, but don't matter here.
	err := tx.Where("enabled AND (cron <> '' OR (starts_at <= ? AND ends_at > ?))", now, now).Order("id").Find(&stored).Error
	if err != nil {
		return nil, fmt.Errorf("load the change freezes: %w", err)
	}
	active := []activeFreeze{}
	for _, freeze := range stored {
		if from, until, on := FreezePeriod(freeze, now); on {
			active = append(active, activeFreeze{freeze, from, until})
		}
	}
	return active, nil
}

// stops tells whether a run may not start during the freeze. For a step, the rollout decides.
func (f activeFreeze) stops(run model.JobRun, rollout *model.JobRun) bool {
	exempt := func(run model.JobRun) bool {
		job := jobOf(run)
		return job != nil && slices.Contains(f.ExemptJobs, *job)
	}
	if exempt(run) || (rollout != nil && exempt(*rollout)) {
		return false
	}
	started := run
	if rollout != nil {
		started = *rollout
	}
	// Who starts something during the freeze knows about it. New runs have no time yet.
	return !started.ByHand || (!started.CreatedAt.IsZero() && started.CreatedAt.Before(f.from))
}

// frozenBy returns the freeze that keeps a run from starting for the longest time, if any.
func (r rules) frozenBy(run model.JobRun, rollout *model.JobRun) *activeFreeze {
	var longest *activeFreeze
	for i, freeze := range r.freezes {
		if freeze.stops(run, rollout) && (longest == nil || freeze.until.After(longest.until)) {
			longest = &r.freezes[i]
		}
	}
	return longest
}

// refusedBy returns a freeze that wants a new run not to start at all, if any.
func (r rules) refusedBy(run model.JobRun) *activeFreeze {
	for i, freeze := range r.freezes {
		if freeze.Skip && freeze.stops(run, nil) {
			return &r.freezes[i]
		}
	}
	return nil
}

func (f activeFreeze) end() string {
	until := f.until
	if location, err := time.LoadLocation(f.TimeZone); err == nil {
		until = until.In(location)
	}
	return until.Format("2006-01-02 15:04") + " (" + f.TimeZone + ")"
}

func (f activeFreeze) waiting() string {
	return "It waits for the end of the change freeze " + strings.TrimSuffix(f.Name, ".") + ", on " + f.end() + "."
}

func (f activeFreeze) refusing() string {
	return "It doesn't start during the change freeze " + strings.TrimSuffix(f.Name, ".") + ", which ends on " + f.end() + "."
}
