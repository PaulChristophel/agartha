package upkeep

import (
	"errors"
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
}
