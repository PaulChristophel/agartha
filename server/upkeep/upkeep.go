// Package upkeep does what Agartha does by itself, without a user or a schedule. With several
// servers, each task runs on one of them at a time.
package upkeep

import (
	"context"
	"errors"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/notify"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// interval is how often the tasks look whether there is something to do.
const interval = 5 * time.Minute

// The keys of the advisory locks, which keep servers from doing the same at once.
const (
	refreshLock = 0x61676172_72656672 // "agarrefr"
	alertLock   = 0x61676172_616c7274 // "agaralrt"
	countLock   = 0x61676172_636f756e // "agarcoun"
	cleanupLock = 0x61676172_636c6561 // "agarclea"
)

// Service runs the tasks.
type Service struct {
	Database *gorm.DB
	Tables   config.SaltDBTables
	Options  func() config.Config
	Notifier *notify.Notifier
	Log      *zap.Logger

	refreshTried  time.Time
	quietChecked  time.Time
	counted       time.Time
	cleanupFailed time.Time
}

// Run does the tasks until the context ends.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		s.report("refresh the conformity data", s.refreshConformity(ctx))
		s.report("store the conformity of the day", s.storeConformity(ctx))
		s.report("tell about problems with minions", s.tellProblems(ctx))
		s.report("count the returns of functions", s.countFunctions(ctx))
		s.report("delete old data", s.cleanup(ctx))
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) report(task string, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		s.Log.Error("Failed to "+task, zap.Error(err))
	}
}

// alone runs fn in a transaction, unless another server is at it.
func (s *Service) alone(ctx context.Context, key int64, fn func(tx *gorm.DB) error) error {
	return s.Database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked bool
		if err := tx.Raw("SELECT pg_try_advisory_xact_lock(?)", key).Scan(&locked).Error; err != nil || !locked {
			return err
		}
		return fn(tx)
	})
}
