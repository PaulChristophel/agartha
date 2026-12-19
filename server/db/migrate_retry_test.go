package db

import (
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
		"too many connections":        {errs: []error{fmt.Errorf("lock: %w", &pq.Error{Code: "53300"}), nil}, delays: []time.Duration{time.Second}},
		"network":                     {errs: []error{&net.OpError{Op: "dial", Err: errors.New("refused")}, nil}, delays: []time.Duration{time.Second}},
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

func TestEnsureAlterTimeTrigger(t *testing.T) {
	for name, current := range map[string]bool{"keeps a correct trigger": true, "creates a missing one": false} {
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

			mock.ExpectQuery("SELECT EXISTS").WithArgs("salt_cache").
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(current))
			if !current {
				mock.ExpectExec("DROP TRIGGER IF EXISTS trigger_alter_time ON salt_cache").
					WillReturnResult(sqlmock.NewResult(0, 0))
			}
			require.NoError(t, ensureAlterTimeTrigger("salt_cache"))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
