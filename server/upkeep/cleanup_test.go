package upkeep

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
)

func expectDelete(mock sqlmock.Sqlmock, table string, rows int64) {
	mock.ExpectBegin()
	mock.ExpectQuery("pg_try_advisory_xact_lock").WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
	mock.ExpectExec("DELETE FROM " + table + " WHERE alter_time < ").WillReturnResult(sqlmock.NewResult(0, rows))
	mock.ExpectCommit()
}

func TestCleanup(t *testing.T) {
	tables := config.SaltDBTables{JIDs: "jids", SaltReturns: "salt_returns", SaltEvents: "salt_events"}

	t.Run("deletes nothing by default", func(t *testing.T) {
		service, mock := newService(t, *config.NewConfig())
		require.NoError(t, service.cleanup(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("goes on until a batch isn't full", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{JobsDays: 90}})
		service.Tables = tables
		mock.ExpectQuery("FROM function_days").WillReturnRows(sqlmock.NewRows([]string{"day"}).AddRow(time.Now().Format(time.DateOnly)))
		expectDelete(mock, "salt_returns", cleanupBatch)
		expectDelete(mock, "salt_returns", 3)
		expectDelete(mock, "jids", 0)
		require.NoError(t, service.cleanup(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("keeps returns until they are counted", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{JobsDays: 7}})
		service.Tables = tables
		day := midnight(time.Now().AddDate(0, 0, -20))
		mock.ExpectQuery("FROM function_days").WillReturnRows(sqlmock.NewRows([]string{"day"}).AddRow(day.Format(time.DateOnly)))
		for _, table := range []string{"salt_returns", "jids"} {
			mock.ExpectBegin()
			mock.ExpectQuery("pg_try_advisory_xact_lock").WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
			mock.ExpectExec("DELETE FROM "+table).WithArgs(day, day, cleanupBatch).WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectCommit()
		}
		require.NoError(t, service.cleanup(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("deletes only events if only they have a limit", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{EventsDays: 7}})
		service.Tables = tables
		expectDelete(mock, "salt_events", 1)
		require.NoError(t, service.cleanup(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("waits after a failure", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{EventsDays: 7}})
		service.Tables = tables
		mock.ExpectBegin()
		mock.ExpectQuery("pg_try_advisory_xact_lock").WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
		mock.ExpectExec("DELETE FROM salt_events").WillReturnError(errors.New("permission denied"))
		mock.ExpectRollback()
		require.ErrorContains(t, service.cleanup(t.Context()), "salt_events: permission denied")
		require.NoError(t, service.cleanup(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("deletes old audit entries and records it with each batch", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{AuditDays: 90}})
		before := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -90)
		summary := func(deleted int) string {
			return fmt.Sprintf("Deleted %d audit entries from before %s", deleted, before.Format(time.RFC3339))
		}
		expectAuditDelete(mock, before, cleanupBatch)
		mock.ExpectQuery(`INSERT INTO "audit_log"`).
			WithArgs(nil, "Agartha", "audit.cleanup", summary(cleanupBatch), 200, "", "", sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))
		mock.ExpectCommit()
		expectAuditDelete(mock, before, 3)
		mock.ExpectExec(`UPDATE "audit_log"`).
			WithArgs(sqlmock.AnyArg(), nil, "Agartha", "audit.cleanup", summary(cleanupBatch+3), 200, "", "", sqlmock.AnyArg(), 5).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		require.NoError(t, service.cleanup(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("records nothing if no audit entry is old", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{AuditDays: 90}})
		expectAuditDelete(mock, sqlmock.AnyArg(), 0)
		mock.ExpectCommit()
		require.NoError(t, service.cleanup(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("deletes no audit entries that it can't record", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{AuditDays: 90}})
		expectAuditDelete(mock, sqlmock.AnyArg(), 3)
		mock.ExpectQuery(`INSERT INTO "audit_log"`).WillReturnError(errors.New("disk full"))
		mock.ExpectRollback()
		require.ErrorContains(t, service.cleanup(t.Context()), "audit_log: disk full")
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("cleans the audit log even if Salt's tables fail", func(t *testing.T) {
		service, mock := newService(t, config.Config{Cleanup: config.CleanupOptions{EventsDays: 7, AuditDays: 90}})
		service.Tables = tables
		mock.ExpectBegin().WillReturnError(errors.New("no connection"))
		expectAuditDelete(mock, sqlmock.AnyArg(), 0)
		mock.ExpectCommit()
		require.ErrorContains(t, service.cleanup(t.Context()), "salt_events: no connection")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func expectAuditDelete(mock sqlmock.Sqlmock, before driver.Value, rows int64) {
	mock.ExpectBegin()
	mock.ExpectQuery("pg_try_advisory_xact_lock").WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
	mock.ExpectExec("DELETE FROM audit_log").WithArgs(before, cleanupBatch).WillReturnResult(sqlmock.NewResult(0, rows))
}
