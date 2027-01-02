//go:build integration

package db

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// lockTestDatabase opens the test database with room for the connections of one holder of the lock.
func lockTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := os.Getenv(migrationTestDatabaseURL)
	if databaseURL == "" {
		t.Skipf("%s is not set", migrationTestDatabaseURL)
	}
	requireTestDatabase(t, databaseURL)
	database, err := sql.Open("postgres", databaseURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	require.NoError(t, database.Ping())
	return database
}

// shortLockIntervals makes waiting for the lock quick.
func shortLockIntervals(t *testing.T) {
	t.Helper()
	poll, report, keepAlive := migrationLockPoll, migrationLockReport, migrationLockKeepAlive
	migrationLockPoll, migrationLockReport, migrationLockKeepAlive = 20*time.Millisecond, time.Hour, 10*time.Millisecond
	t.Cleanup(func() { migrationLockPoll, migrationLockReport, migrationLockKeepAlive = poll, report, keepAlive })
}

// lockLog collects what holdMigrationLock logs.
type lockLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *lockLog) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *lockLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

func TestMigrationLockKeepsOthersWaiting(t *testing.T) {
	shortLockIntervals(t)
	first, second := lockTestDatabase(t), lockTestDatabase(t)
	ctx := context.Background()

	release, err := holdMigrationLock(ctx, first, t.Logf)
	require.NoError(t, err)
	time.Sleep(3 * migrationLockKeepAlive) // The keep-alive runs meanwhile.

	var waiting lockLog
	took := make(chan func() error, 1)
	go func() {
		releaseSecond, err := holdMigrationLock(ctx, second, waiting.logf)
		if err != nil {
			t.Error(err)
		}
		took <- releaseSecond
	}()

	require.Eventually(t, func() bool { return len(waiting.all()) > 0 }, 5*time.Second, 10*time.Millisecond)
	require.Contains(t, waiting.all()[0], "Waiting for another migration of this database to finish. Server process")
	select {
	case <-took:
		t.Fatal("took the lock that another server holds")
	case <-time.After(200 * time.Millisecond):
	}

	require.NoError(t, release())
	select {
	case releaseSecond := <-took:
		require.NotNil(t, releaseSecond)
		require.NoError(t, releaseSecond())
	case <-time.After(5 * time.Second):
		t.Fatal("didn't take the lock after it was released")
	}
	require.Contains(t, waiting.all()[len(waiting.all())-1], "Took the migration lock after waiting")
}

// holdLockEnv makes the test binary a server that takes the migration lock and then hangs.
const holdLockEnv = "AGARTHA_TEST_HOLD_MIGRATION_LOCK"

// A server that is killed while it holds the lock mustn't keep others waiting. Its connection ends the
// transaction, where a session-level lock would stay on a pooler's server connection.
func TestMigrationLockEndsWithItsConnection(t *testing.T) {
	shortLockIntervals(t)
	if os.Getenv(holdLockEnv) != "" {
		_, err := holdMigrationLock(context.Background(), lockTestDatabase(t), t.Logf)
		require.NoError(t, err)
		fmt.Println("migration lock held")
		select {}
	}
	other := lockTestDatabase(t)

	server := exec.Command(os.Args[0], "-test.run=^TestMigrationLockEndsWithItsConnection$")
	server.Env = append(os.Environ(), holdLockEnv+"=1")
	output, err := server.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, server.Start())
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	lines := bufio.NewScanner(output)
	for lines.Scan() && lines.Text() != "migration lock held" {
	}
	require.Equal(t, "migration lock held", lines.Text())

	busyCtx, cancelBusy := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancelBusy()
	_, err = holdMigrationLock(busyCtx, other, t.Logf)
	require.Error(t, err, "took the lock that another server holds")

	require.NoError(t, server.Process.Kill())
	_ = server.Wait()
	waitCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	release, err := holdMigrationLock(waitCtx, other, t.Logf)
	require.NoError(t, err)
	require.NoError(t, release())
}

// Older versions of Agartha hold a session-level lock with the same keys. The new lock must wait for it.
func TestMigrationLockWaitsForOldSessionLock(t *testing.T) {
	shortLockIntervals(t)
	old, current := lockTestDatabase(t), lockTestDatabase(t)
	ctx := context.Background()

	// A session-level lock, taken in an open transaction so that a pooler in transaction mode keeps the
	// server connection for it and doesn't hand it to the new lock.
	tx, err := old.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, "SELECT pg_advisory_lock($1, $2)", migrationAdvisoryLockKey1, migrationAdvisoryLockKey2)
	require.NoError(t, err)

	var waiting lockLog
	waitCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	_, err = holdMigrationLock(waitCtx, current, waiting.logf)
	require.Error(t, err, "took the lock that an older server holds")
	require.NotEmpty(t, waiting.all())
	require.Contains(t, waiting.all()[0], "Waiting for another migration of this database to finish. Server process")

	_, err = tx.ExecContext(ctx, "SELECT pg_advisory_unlock($1, $2)", migrationAdvisoryLockKey1, migrationAdvisoryLockKey2)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	takeCtx, cancelTake := context.WithTimeout(ctx, 10*time.Second)
	defer cancelTake()
	release, err := holdMigrationLock(takeCtx, current, t.Logf)
	require.NoError(t, err)
	require.NoError(t, release())
}

// The transaction that holds the lock mustn't keep a snapshot, or CREATE INDEX CONCURRENTLY in the
// migration waits for it forever.
func TestMigrationLockLetsIndexesBuildConcurrently(t *testing.T) {
	shortLockIntervals(t)
	holder, migration := lockTestDatabase(t), lockTestDatabase(t)
	ctx := context.Background()

	_, err := migration.ExecContext(ctx, "DROP TABLE IF EXISTS migration_lock_test; CREATE TABLE migration_lock_test (id int)")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = migration.ExecContext(ctx, "DROP TABLE IF EXISTS migration_lock_test") })

	// A keep-alive would hide a snapshot left by taking the lock. The migration starts building indexes
	// long before the first one.
	migrationLockKeepAlive = time.Hour
	release, err := holdMigrationLock(ctx, holder, t.Logf)
	require.NoError(t, err)
	defer func() { require.NoError(t, release()) }()
	// The migration writes before it builds indexes. An older snapshot of the holder would then count.
	_, err = migration.ExecContext(ctx, "INSERT INTO migration_lock_test VALUES (1)")
	require.NoError(t, err)

	buildCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err = migration.ExecContext(buildCtx, "CREATE INDEX CONCURRENTLY migration_lock_test_id ON migration_lock_test (id)")
	require.NoError(t, err)
}
