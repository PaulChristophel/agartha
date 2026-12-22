// Package overrides keeps the settings that superusers change on the administration page in the
// database, and makes them take effect on every server.
package overrides

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// lockKey serializes changes of the settings, so that two superusers can't make a combination
// that neither of them checked, such as a default lifetime of tokens above the maximum.
const lockKey = 0x61676172_73657474 // "agarsett"

// ErrLocked is returned for a setting that the configuration file or the environment sets.
var ErrLocked = errors.New("locked")

// Load reads the stored overrides. Before the table exists, there are none.
func Load(ctx context.Context, database *gorm.DB) (map[string]any, error) {
	var exists bool
	if err := database.WithContext(ctx).Raw("SELECT to_regclass('agartha_settings') IS NOT NULL").Scan(&exists).Error; err != nil {
		return nil, err
	}
	overrides := map[string]any{}
	if !exists {
		return overrides, nil
	}
	var stored []model.Setting
	if err := database.WithContext(ctx).Find(&stored).Error; err != nil {
		return nil, err
	}
	for _, setting := range stored {
		overrides[setting.Key] = setting.Value
	}
	return overrides, nil
}

// Start applies the stored overrides and keeps following them, so that changes on another
// server take effect here too.
func Start(ctx context.Context, database *gorm.DB, every time.Duration, log *zap.Logger) error {
	if err := reload(ctx, database, log); err != nil {
		return err
	}
	last, _ := fingerprint(ctx, database)
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			now, err := fingerprint(ctx, database)
			if err != nil || now == last {
				continue
			}
			if err := reload(ctx, database, log); err != nil {
				log.Error("Failed to apply the stored settings", zap.Error(err))
				continue
			}
			last = now
		}
	}()
	return nil
}

func reload(ctx context.Context, database *gorm.DB, log *zap.Logger) error {
	stored, err := Load(ctx, database)
	if err != nil {
		return fmt.Errorf("read the stored settings: %w", err)
	}
	ignored, err := config.Apply(stored)
	for _, item := range ignored {
		log.Warn("Ignoring a stored setting", zap.String("key", item.Key), zap.String("reason", item.Reason))
	}
	return err
}

// fingerprint changes whenever a setting is stored or removed.
func fingerprint(ctx context.Context, database *gorm.DB) (string, error) {
	var row struct {
		Count  int64
		Latest *time.Time
	}
	err := database.WithContext(ctx).
		Raw("SELECT count(*) AS count, max(updated_at) AS latest FROM agartha_settings").Scan(&row).Error
	if err != nil {
		return "", err
	}
	latest := ""
	if row.Latest != nil {
		latest = row.Latest.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%d/%s", row.Count, latest), nil
}

// Change stores a value for a setting, or removes the stored value if value is nil, after
// checking that the result is a valid configuration. prepare may turn the value into what is
// stored, given the configuration before the change. It is applied here at once; other servers
// follow within the interval of Start.
func Change(ctx context.Context, database *gorm.DB, key string, value any, username string,
	prepare func(value any, before config.Config) (any, error)) error {
	if !config.IsEditable(key) {
		return fmt.Errorf("%s can only be changed in the configuration", key)
	}
	if config.Locked(key) != "" {
		return ErrLocked
	}
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", lockKey).Error; err != nil {
			return err
		}
		stored, err := Load(ctx, tx)
		if err != nil {
			return err
		}
		if value != nil && prepare != nil {
			if value, err = prepare(value, config.Current()); err != nil {
				return err
			}
		}
		if value == nil {
			delete(stored, key)
		} else {
			stored[key] = value
		}
		used := map[string]any{}
		for storedKey, storedValue := range stored {
			if config.IsEditable(storedKey) && config.Locked(storedKey) == "" {
				used[storedKey] = storedValue
			}
		}
		if _, err := config.Preview(used); err != nil {
			return &InvalidError{err}
		}
		if value == nil {
			return tx.Delete(&model.Setting{}, "key = ?", key).Error
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).
			Create(&model.Setting{Key: key, Value: value, UpdatedAt: time.Now(), UpdatedBy: username}).Error
	})
	if err != nil {
		return err
	}
	stored, err := Load(ctx, database)
	if err != nil {
		return err
	}
	_, err = config.Apply(stored)
	return err
}

// InvalidError tells why a change would make the configuration invalid.
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }
