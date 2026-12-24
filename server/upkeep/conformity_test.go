package upkeep

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func newService(t *testing.T, options config.Config) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	return &Service{Database: database, Options: func() config.Config { return options }, Log: zap.NewNop()}, mock
}

func expectRefreshCheck(mock sqlmock.Sqlmock, refreshed any) {
	mock.ExpectBegin()
	mock.ExpectQuery("pg_try_advisory_xact_lock").WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
	mock.ExpectQuery("MAX\\(refreshed_at\\)").WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(refreshed))
}

func TestRefreshConformity(t *testing.T) {
	service, mock := newService(t, config.Config{Conformity: config.ConformityOptions{RefreshHours: 24}})
	expectRefreshCheck(mock, time.Now().Add(-23*time.Hour))
	mock.ExpectCommit()
	require.NoError(t, service.refreshConformity(t.Context()))

	expectRefreshCheck(mock, time.Now().Add(-25*time.Hour))
	mock.ExpectExec("REFRESH MATERIALIZED VIEW").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	require.NoError(t, service.refreshConformity(t.Context()))
	// Without any minions the data has no age, which must not refresh it every time.
	require.NoError(t, service.refreshConformity(t.Context()))
	require.NoError(t, mock.ExpectationsWereMet())

	service, mock = newService(t, config.Config{Conformity: config.ConformityOptions{RefreshHours: 24}})
	expectRefreshCheck(mock, nil)
	mock.ExpectExec("REFRESH MATERIALIZED VIEW").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	require.NoError(t, service.refreshConformity(t.Context()))
	require.NoError(t, service.refreshConformity(t.Context()))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRefreshConformityIsLeftToPeople(t *testing.T) {
	service, mock := newService(t, config.Config{})
	require.NoError(t, service.refreshConformity(t.Context()))
	require.NoError(t, mock.ExpectationsWereMet())
}
