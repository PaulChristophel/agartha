package upkeep

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// cleanupBatch is how many rows one transaction deletes, so that none of them takes long.
	cleanupBatch = 1000
	// cleanupTime limits a round. The next one goes on where it stopped.
	cleanupTime = time.Minute
)

// cleanup deletes what Salt stored longer ago than the settings allow.
func (s *Service) cleanup(ctx context.Context) error {
	options := s.Options().Cleanup
	if (options.JobsDays == 0 && options.EventsDays == 0) || time.Since(s.cleanupFailed) < retryAfter {
		return nil
	}
	end := time.Now().Add(cleanupTime)
	err := func() error {
		if options.JobsDays > 0 {
			before := time.Now().AddDate(0, 0, -options.JobsDays)
			// The counts of functions need the returns first.
			counted, err := s.lastCounted(s.Database.WithContext(ctx))
			if err != nil {
				return err
			}
			if counted == nil {
				before = time.Time{}
			} else if counted.Before(before) {
				before = *counted
			}
			if err := s.deleteOld(ctx, s.Tables.SaltReturns, oldReturns(s.Tables.SaltReturns), before, end); err != nil {
				return err
			}
			if err := s.deleteOld(ctx, s.Tables.JIDs, oldJobs(s.Tables.JIDs, s.Tables.SaltReturns), before, end); err != nil {
				return err
			}
		}
		if options.EventsDays > 0 {
			return s.deleteOld(ctx, s.Tables.SaltEvents, oldEvents(s.Tables.SaltEvents), time.Now().AddDate(0, 0, -options.EventsDays), end)
		}
		return nil
	}()
	if err != nil {
		// Without the right to delete, for example, trying all the time only fills the log.
		s.cleanupFailed = time.Now()
	}
	return err
}

// deleteOld runs a statement that deletes a batch of old rows until there are none left.
func (s *Service) deleteOld(ctx context.Context, table, statement string, before, end time.Time) error {
	var deleted int64
	defer func() {
		if deleted > 0 {
			s.Log.Info("Deleted old data", zap.String("table", table), zap.Int64("rows", deleted), zap.Time("before", before))
		}
	}()
	for time.Now().Before(end) {
		// Another server at it leaves nothing to do here.
		var batch int64
		err := s.alone(ctx, cleanupLock, func(tx *gorm.DB) error {
			result := tx.Exec(statement, map[string]any{"before": before, "limit": cleanupBatch})
			batch = result.RowsAffected
			return result.Error
		})
		if err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
		deleted += batch
		if batch < cleanupBatch {
			return nil
		}
	}
	return nil
}

// oldReturns keeps the latest highstate of each minion, however old it is, because conformity is
// about that one.
func oldReturns(table string) string {
	return fmt.Sprintf(`DELETE FROM %[1]s WHERE alter_time < @before AND (jid, id) IN (
		SELECT r.jid, r.id FROM %[1]s r WHERE r.alter_time < @before
		AND NOT (r.fun IN ('state.highstate', 'state.apply')
			AND EXISTS (SELECT 1 FROM vw_salt_highstates h WHERE h.id = r.id AND h.jid = r.jid))
		ORDER BY r.alter_time LIMIT @limit)`, table)
}

// oldJobs keeps the jobs that still have returns.
func oldJobs(table, returns string) string {
	return fmt.Sprintf(`DELETE FROM %[1]s WHERE alter_time < @before AND jid IN (
		SELECT j.jid FROM %[1]s j WHERE j.alter_time < @before
		AND NOT EXISTS (SELECT 1 FROM %[2]s r WHERE r.jid = j.jid)
		ORDER BY j.alter_time LIMIT @limit)`, table, returns)
}

func oldEvents(table string) string {
	return fmt.Sprintf(`DELETE FROM %[1]s WHERE alter_time < @before AND id IN (
		SELECT id FROM %[1]s WHERE alter_time < @before ORDER BY alter_time LIMIT @limit)`, table)
}
