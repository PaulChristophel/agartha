package upkeep

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// cleanupBatch is how many rows one transaction deletes, so that none of them takes long.
	cleanupBatch = 1000
	// cleanupTime limits a round. The next one goes on where it stopped.
	cleanupTime = time.Minute
)

// cleanup deletes what is older than the settings allow.
func (s *Service) cleanup(ctx context.Context) error {
	options := s.Options().Cleanup
	if options == (config.CleanupOptions{}) || time.Since(s.cleanupFailed) < retryAfter {
		return nil
	}
	// Trouble or a backlog in the tables of Salt doesn't hold up the audit log, nor the other way round.
	err := errors.Join(s.cleanupSalt(ctx, options), s.cleanupAudit(ctx, options.AuditDays))
	if err != nil {
		// Without the right to delete, for example, trying all the time only fills the log.
		s.cleanupFailed = time.Now()
	}
	return err
}

func (s *Service) cleanupSalt(ctx context.Context, options config.CleanupOptions) error {
	end := time.Now().Add(cleanupTime)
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
		if _, err := s.deleteOld(ctx, s.Tables.SaltReturns, oldReturns(s.Tables.SaltReturns), before, end, nil); err != nil {
			return err
		}
		if _, err := s.deleteOld(ctx, s.Tables.JIDs, oldJobs(s.Tables.JIDs, s.Tables.SaltReturns), before, end, nil); err != nil {
			return err
		}
	}
	if options.EventsDays > 0 {
		_, err := s.deleteOld(ctx, s.Tables.SaltEvents, oldEvents(s.Tables.SaltEvents), time.Now().AddDate(0, 0, -options.EventsDays), end, nil)
		return err
	}
	return nil
}

// cleanupAudit deletes old entries of the audit log and records that there. An entry about it comes
// in the same transactions as the deletions. Forwarding takes nothing from the table, and an entry
// that is this old isn't going to change any more, so nothing that is still to be sent gets lost.
func (s *Service) cleanupAudit(ctx context.Context, days int) error {
	if days == 0 {
		return nil
	}
	// The limit only moves at midnight, the same for all servers. Otherwise, every round would find a
	// few more entries and fill the log with entries about itself.
	before := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -days)
	entry := audit.NewCleanup(before)
	deleted, err := s.deleteOld(ctx, model.AuditEntry{}.TableName(), oldAuditEntries, before, time.Now().Add(cleanupTime), entry.Save)
	entry.Forward(deleted)
	return err
}

// deleteOld runs a statement that deletes a batch of old rows until there are none left, and returns
// how many it deleted. If record isn't nil, it stores the number so far with each batch.
func (s *Service) deleteOld(ctx context.Context, table, statement string, before, end time.Time, record func(tx *gorm.DB, deleted int64) error) (int64, error) {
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
			if result.Error != nil || batch == 0 || record == nil {
				return result.Error
			}
			return record(tx, deleted+batch)
		})
		if err != nil {
			return deleted, fmt.Errorf("%s: %w", table, err)
		}
		deleted += batch
		if batch < cleanupBatch {
			break
		}
	}
	return deleted, nil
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

const oldAuditEntries = `DELETE FROM audit_log WHERE id IN (
	SELECT id FROM audit_log WHERE created_at < @before ORDER BY created_at LIMIT @limit)`
