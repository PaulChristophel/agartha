package upkeep

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"gorm.io/gorm"
)

// The kinds of alerts.
const (
	AlertQuiet      = "quiet"
	AlertConformity = "conformity"
	AlertKey        = "key"
	AlertFailures   = "failures"
)

const (
	// quietEvery is how often to look for quiet minions, which reads the returns of days.
	quietEvery = time.Hour
	// maxNamed limits the minions that a message names.
	maxNamed = 20
)

const (
	keysBank = "pki/master/keys"
	keyState = "data ->> 'state' = ?"
)

// tellProblems looks for problems with minions and tells about the new ones.
func (s *Service) tellProblems(ctx context.Context) error {
	options := s.Options().Alerts
	if options.Channel == "" {
		return nil
	}
	return s.alone(ctx, alertLock, func(tx *gorm.DB) error {
		if options.Conformity {
			minions, err := notConforming(tx)
			if err == nil {
				err = s.tell(ctx, tx, options, AlertConformity, minions)
			}
			if err != nil {
				return fmt.Errorf("conformity: %w", err)
			}
		}
		hasKeys := tx.Migrator().HasTable(s.Tables.SaltKeys)
		if options.NewKeys && hasKeys {
			minions, err := s.waitingKeys(tx)
			if err == nil {
				err = s.tell(ctx, tx, options, AlertKey, minions)
			}
			if err != nil {
				return fmt.Errorf("waiting keys: %w", err)
			}
		}
		if options.Failures {
			functions, err := failing(tx, time.Now())
			if err == nil {
				err = s.tell(ctx, tx, options, AlertFailures, functions)
			}
			if err != nil {
				return fmt.Errorf("failures: %w", err)
			}
		}
		if options.QuietDays > 0 && time.Since(s.quietChecked) >= quietEvery {
			minions, err := s.quiet(tx, options.QuietDays, hasKeys)
			if err == nil {
				err = s.tell(ctx, tx, options, AlertQuiet, minions)
			}
			if err != nil {
				return fmt.Errorf("quiet minions: %w", err)
			}
			s.quietChecked = time.Now()
		}
		return nil
	})
}

func notConforming(tx *gorm.DB) ([]string, error) {
	var minions []string
	err := tx.Table("mat_conformity").Where("status IN ?", []string{"non_conforming", "failed_to_run"}).Pluck("id", &minions).Error
	return minions, err
}

func (s *Service) waitingKeys(tx *gorm.DB) ([]string, error) {
	var minions []string
	err := tx.Table(s.Tables.SaltKeys).Where("bank = ? AND "+keyState, keysBank, "pending").Pluck("psql_key", &minions).Error
	return minions, err
}

// quiet finds the accepted minions that returned nothing for some days. Those that were only
// accepted since then had no chance to.
func (s *Service) quiet(tx *gorm.DB, days int, hasKeys bool) ([]string, error) {
	since := time.Now().AddDate(0, 0, -days)
	var minions []string
	accepted := tx.Table("vw_salt_minions").Select("DISTINCT split_part(minion_id, ':', 1)")
	if hasKeys {
		accepted = tx.Table(s.Tables.SaltKeys).Select("psql_key").Where("bank = ? AND "+keyState, keysBank, "accepted")
	}
	if err := accepted.Where("alter_time < ?", since).Scan(&minions).Error; err != nil || len(minions) == 0 {
		return nil, err
	}
	var recent []string
	if err := tx.Table(s.Tables.SaltReturns).Distinct("id").Where("alter_time >= ?", since).Pluck("id", &recent).Error; err != nil {
		return nil, err
	}
	answered := make(map[string]bool, len(recent))
	for _, id := range recent {
		answered[id] = true
	}
	return slices.DeleteFunc(minions, func(id string) bool { return answered[id] }), nil
}

// tell sends one message about the minions that weren't told about before, and forgets those whose
// problem is gone. If the message can't be sent, it is tried again the next time.
func (s *Service) tell(ctx context.Context, tx *gorm.DB, options config.AlertOptions, kind string, minions []string) error {
	var known []string
	if err := tx.Model(&model.Alert{}).Where("kind = ?", kind).Pluck("subject", &known).Error; err != nil {
		return err
	}
	fresh, gone := difference(minions, known), difference(known, minions)
	for some := range slices.Chunk(gone, 1000) {
		if err := tx.Delete(&model.Alert{}, "kind = ? AND subject IN ?", kind, some).Error; err != nil {
			return err
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	alerts := make([]model.Alert, len(fresh))
	for i, id := range fresh {
		alerts[i] = model.Alert{Kind: kind, Subject: id, Since: time.Now()}
	}
	// A failure to send must only undo this kind, or the others would be told about again.
	return tx.Transaction(func(tx *gorm.DB) error {
		if err := tx.CreateInBatches(alerts, 1000).Error; err != nil {
			return err
		}
		return s.Notifier.Send(ctx, options.Channel, "", describe(kind, fresh, len(minions), options.QuietDays))
	})
}

// difference returns what is only in a, sorted.
func difference(a, b []string) []string {
	known := make(map[string]bool, len(b))
	for _, id := range b {
		known[id] = true
	}
	var only []string
	for _, id := range a {
		if !known[id] {
			known[id] = true
			only = append(only, id)
		}
	}
	slices.Sort(only)
	return only
}

func describe(kind string, fresh []string, total, quietDays int) notify.Message {
	things := "minions"
	if kind == AlertFailures {
		things = "functions"
	}
	count, one := fmt.Sprintf("%d %s", len(fresh), things), len(fresh) == 1
	if one {
		count = fresh[0]
	}
	choose := func(single, several string) string {
		if one {
			return single
		}
		return several
	}
	message := notify.Message{Event: "alert", Lines: []string{}}
	switch kind {
	case AlertQuiet:
		message.Title = fmt.Sprintf("%s returned nothing for %d days", count, quietDays)
		if quietDays == 1 {
			message.Title = count + " returned nothing for a day"
		}
		message.Path = "/"
	case AlertConformity:
		message.Title = count + choose(" doesn't conform", " don't conform") + " with the highstate"
		message.Path = "/conformity"
	case AlertKey:
		message.Title = choose("The key of "+count+" waits", "The keys of "+count+" wait") + " to be accepted"
		message.Path = "/keys"
	case AlertFailures:
		message.Title = count + choose(" fails", " fail") + " far more often than usual"
		message.Path = "/functions"
		if one {
			message.Path += "?" + url.Values{"fun": fresh}.Encode()
		}
	}
	if !one {
		names := strings.Join(fresh[:min(len(fresh), maxNamed)], ", ")
		if len(fresh) > maxNamed {
			names += ", …"
		}
		message.Lines = append(message.Lines, names)
	}
	if total > len(fresh) {
		message.Lines = append(message.Lines, fmt.Sprintf("In all, this affects %d %s now.", total, things))
	}
	return message
}
