package overrides

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func open(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	connection, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{})
	require.NoError(t, err)
	return database, mock
}

func expectLoad(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(`to_regclass`).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT \* FROM "agartha_settings"`).WillReturnRows(rows)
}

func settingRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"key", "value", "updated_at", "updated_by"})
}

func TestLoadBeforeTheTableExists(t *testing.T) {
	database, mock := open(t)
	mock.ExpectQuery(`to_regclass`).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	stored, err := Load(context.Background(), database)
	require.NoError(t, err)
	require.Empty(t, stored)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestChangeRejectsAnInvalidCombination(t *testing.T) {
	database, mock := open(t)
	mock.ExpectBegin()
	mock.ExpectExec(`pg_advisory_xact_lock`).WillReturnResult(sqlmock.NewResult(0, 0))
	expectLoad(mock, settingRows().AddRow("api_tokens.max_days", `30`, nil, "ann"))
	mock.ExpectRollback()
	err := Change(context.Background(), database, "api_tokens.default_days", 90, "bob", nil)
	invalid, ok := errors.AsType[*InvalidError](err)
	require.True(t, ok, err)
	require.ErrorContains(t, invalid, "api_tokens.default_days")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestChangeStoresAndApplies(t *testing.T) {
	database, mock := open(t)
	mock.ExpectBegin()
	mock.ExpectExec(`pg_advisory_xact_lock`).WillReturnResult(sqlmock.NewResult(0, 0))
	expectLoad(mock, settingRows())
	mock.ExpectExec(`INSERT INTO "agartha_settings" .* ON CONFLICT`).
		WithArgs("notifications.url", `"https://agartha.example.org"`, sqlmock.AnyArg(), "bob", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	expectLoad(mock, settingRows().AddRow("notifications.url", `"https://agartha.example.org"`, nil, "bob"))
	require.NoError(t, Change(context.Background(), database, "notifications.url", "https://agartha.example.org", "bob", nil))
	require.Equal(t, "https://agartha.example.org", config.Current().Notifications.URL)
	require.NoError(t, mock.ExpectationsWereMet())

	t.Setenv("AGARTHA_NOTIFICATIONS_URL", "https://env.example.org")
	require.ErrorIs(t, Change(context.Background(), database, "notifications.url", nil, "bob", nil), ErrLocked)
}
