package upkeep

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
)

func TestCountFunctions(t *testing.T) {
	today := midnight(time.Now())
	yesterday := today.AddDate(0, 0, -1)
	lock := func(mock sqlmock.Sqlmock, locked bool) {
		mock.ExpectBegin()
		mock.ExpectQuery("pg_try_advisory_xact_lock").WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(locked))
	}
	expectLast := func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery("FROM function_days").WillReturnRows(sqlmock.NewRows([]string{"day"}).AddRow(yesterday.Format(time.DateOnly)))
	}

	t.Run("goes on from the last day", func(t *testing.T) {
		service, mock := newService(t, config.Config{})
		service.Tables.SaltReturns = "salt_returns"
		expectLast(mock)
		for _, day := range []time.Time{yesterday, today} {
			lock(mock, true)
			mock.ExpectExec("INSERT INTO function_days").WithArgs(day.Format(time.DateOnly), day, day.AddDate(0, 0, 1)).
				WillReturnResult(sqlmock.NewResult(0, 4))
			mock.ExpectCommit()
		}
		mock.ExpectBegin()
		mock.ExpectExec("DELETE FROM \"function_days\"").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectCommit()
		require.NoError(t, service.countFunctions(t.Context()))
		// The next round is too soon.
		require.NoError(t, service.countFunctions(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("leaves it to another server", func(t *testing.T) {
		service, mock := newService(t, config.Config{})
		expectLast(mock)
		lock(mock, false)
		mock.ExpectCommit()
		require.NoError(t, service.countFunctions(t.Context()))
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
