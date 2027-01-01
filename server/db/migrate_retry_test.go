package db

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestRetryTemporary(t *testing.T) {
	originalRetryDelay := retryDelay
	t.Cleanup(func() { retryDelay = originalRetryDelay })
	options := config.DBOptions{
		RetryAttempts: 3, RetryInitialBackoff: time.Second, RetryMaxBackoff: 5 * time.Second, RetryMultiplier: 2,
	}
	lockTimeout := &pgconn.PgError{Code: "55P03"}

	for name, test := range map[string]struct {
		errs   []error
		delays []time.Duration
		fails  bool
	}{
		"succeeds at once":            {errs: []error{nil}},
		"lock timeout":                {errs: []error{lockTimeout, nil}, delays: []time.Duration{time.Second}},
		"statement timeout":           {errs: []error{&pgconn.PgError{Code: "57014"}, nil}, delays: []time.Duration{time.Second}},
		"too many connections":        {errs: []error{fmt.Errorf("lock: %w", &pq.Error{Code: "53300"}), nil}, delays: []time.Duration{time.Second}},
		"network":                     {errs: []error{&net.OpError{Op: "dial", Err: errors.New("refused")}, nil}, delays: []time.Duration{time.Second}},
		"changed by another session":  {errs: []error{&pgconn.PgError{Code: "XX000", Message: "tuple concurrently updated"}, nil}, delays: []time.Duration{time.Second}},
		"internal error":              {errs: []error{&pgconn.PgError{Code: "XX000", Message: "cache lookup failed"}}, fails: true},
		"gives up":                    {errs: []error{lockTimeout, lockTimeout, lockTimeout}, delays: []time.Duration{time.Second, 2 * time.Second}, fails: true},
		"error in the migration":      {errs: []error{&pgconn.PgError{Code: "42601"}}, fails: true},
		"error without a known cause": {errs: []error{errors.New("dirty database")}, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			var delays []time.Duration
			retryDelay = func(delay time.Duration) { delays = append(delays, delay) }
			attempts := 0
			err := retryTemporary(options, func() error {
				attempts++
				return test.errs[attempts-1]
			})
			require.Equal(t, test.fails, err != nil)
			require.Equal(t, len(test.errs), attempts)
			require.Equal(t, test.delays, delays)
		})
	}
}

func TestEnsureAlterTime(t *testing.T) {
	trigger := func() error { return ensureAlterTimeTrigger("salt_cache") }
	for name, test := range map[string]struct {
		ensure  func() error
		args    []driver.Value
		current bool
		creates string
	}{
		"keeps a correct trigger":    {ensure: trigger, args: []driver.Value{"salt_cache"}, current: true},
		"creates a missing trigger":  {ensure: trigger, args: []driver.Value{"salt_cache"}, creates: "DROP TRIGGER IF EXISTS trigger_alter_time ON salt_cache"},
		"keeps a correct function":   {ensure: ensureAlterTimeFunction, current: true},
		"creates a missing function": {ensure: ensureAlterTimeFunction, creates: "CREATE OR REPLACE FUNCTION alter_time"},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			mockDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
			require.NoError(t, err)
			originalDB := DB
			DB = mockDB
			t.Cleanup(func() {
				DB = originalDB
				mock.ExpectClose()
				require.NoError(t, sqlDB.Close())
			})

			mock.ExpectQuery("SELECT EXISTS").WithArgs(test.args...).
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(test.current))
			if !test.current {
				mock.ExpectExec(test.creates).
					WillReturnResult(sqlmock.NewResult(0, 0))
			}
			require.NoError(t, test.ensure())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAgarthaTablesHaveTheirOwnTimeouts(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	mockDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	originalDB := DB
	DB = mockDB
	t.Cleanup(func() { DB = originalDB; _ = sqlDB.Close() })

	mock.ExpectBegin()
	mock.ExpectExec("SET LOCAL lock_timeout = '5s'").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("SET LOCAL statement_timeout = '60s'").WillReturnError(errors.New("stop here"))
	mock.ExpectRollback()
	require.ErrorContains(t, migrateAgarthaTables(), "stop here")
	require.NoError(t, mock.ExpectationsWereMet())
}
