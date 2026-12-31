//go:build integration

package db

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
)

// connectWithLimit sets DB as the server does, but with few connections.
func connectWithLimit(t *testing.T, limit int) (config.DBOptions, *sql.DB) {
	databaseURL := os.Getenv(migrationTestDatabaseURL)
	if databaseURL == "" {
		t.Skipf("%s is not set", migrationTestDatabaseURL)
	}
	requireTestDatabase(t, databaseURL)
	parsed, err := url.Parse(databaseURL)
	require.NoError(t, err)
	options := config.NewConfig().DB
	options.Host, options.User, options.DBName = parsed.Hostname(), parsed.User.Username(), "agartha_migration_test"
	options.Password, _ = parsed.User.Password()
	options.Port, err = strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	options.MaxOpenConnections = limit

	originalDB, originalProbe, originalConfig := DB, probe, config.AgarthaConfig
	config.AgarthaConfig = &config.Config{DB: options}
	require.NoError(t, ConnectToDatabase(options))
	pool, err := DB.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = pool.Close()
		_ = probe.Close()
		DB, probe, config.AgarthaConfig = originalDB, originalProbe, originalConfig
	})
	return options, pool
}

func occupy(t *testing.T, pool *sql.DB, count int) {
	for range count {
		connection, err := pool.Conn(t.Context())
		require.NoError(t, err)
		t.Cleanup(func() { _ = connection.Close() })
	}
}

func TestSmallPoolIsReadyWhileBusy(t *testing.T) {
	_, pool := connectWithLimit(t, 2)
	require.NoError(t, Ready(t.Context()))
	occupy(t, pool, 2)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	require.NoError(t, Ready(ctx))
	require.Zero(t, probe.Stats().OpenConnections, "the check keeps a connection")

	// The database being away still counts.
	require.NoError(t, probe.Close())
	require.Error(t, Ready(ctx))
}

func TestSmallPoolStopsWaitingWithTheRequest(t *testing.T) {
	_, pool := connectWithLimit(t, 2)
	occupy(t, pool, 2)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	require.ErrorIs(t, DB.WithContext(ctx).Exec("SELECT 1").Error, context.DeadlineExceeded)
	require.Less(t, time.Since(started), 5*time.Second)
}

// A single connection is less than the configuration allows, so nothing in the migrations can hold one
// while it waits for another.
func TestSmallPoolMigrates(t *testing.T) {
	for _, jsonb := range []bool{false, true} {
		options, pool := connectWithLimit(t, 1)
		resetMigrationSchema(t, pool)
		t.Cleanup(func() {
			cleaner, err := sql.Open("pgx", os.Getenv(migrationTestDatabaseURL))
			require.NoError(t, err)
			defer func() { _ = cleaner.Close() }()
			resetMigrationSchema(t, cleaner)
		})
		options.Tables.UseJSONB = jsonb
		// The second time, there are tables to compare with.
		for range 2 {
			done := make(chan error, 1)
			go func() { done <- RunMigrations(options) }()
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(time.Minute):
				t.Fatal("the migration waits for a second connection")
			}
		}
	}
}
