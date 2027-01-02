package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
)

// The migration lock keeps servers that share a database from migrating it at the same time. A
// transaction holds it, and stays open on its own connection while the migration runs on others.
//
// A session-level lock isn't safe behind a connection pooler such as PgBouncer in transaction mode: the
// pooler runs each transaction on whichever server connection is free, so the lock stays on a server
// connection after Agartha has stopped, and every later migration waits for it. A transaction keeps its
// server connection until it ends, and it ends when Agartha's connection goes away.
//
// Older versions of Agartha take a session-level lock with the same keys. The two kinds of lock keep
// each other out, so old and new servers still don't migrate at once.
const (
	migrationAdvisoryLockKey1 = 1828852296
	migrationAdvisoryLockKey2 = 1752396916
)

// tryMigrationLock takes the migration lock if no other session holds it.
var tryMigrationLock = fmt.Sprintf("SELECT pg_try_advisory_xact_lock(%d, %d)", migrationAdvisoryLockKey1, migrationAdvisoryLockKey2)

// migrationApplication names the connections of a migration in pg_stat_activity, so that whoever looks
// for the holder of the lock can tell them apart.
const migrationApplication = "agartha-migrate"

var (
	// migrationLockPoll is how often a server that waits for the lock tries again.
	migrationLockPoll = 2 * time.Second
	// migrationLockReport is how often a waiting server logs who holds the lock.
	migrationLockReport = time.Minute
	// migrationLockKeepAlive is how often the transaction that holds the lock runs a statement, so that a
	// pooler doesn't end it for being idle while the migration runs.
	migrationLockKeepAlive = 30 * time.Second
)

// withMigrationLock runs fn while this server holds the migration lock. It waits as long as another
// server holds it, and logs meanwhile who that is.
func withMigrationLock(fn func() error) (err error) {
	if config.AgarthaConfig == nil {
		return errors.New("config not initialized")
	}

	dbOptions := config.AgarthaConfig.DB
	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s application_name=%s",
		dbOptions.Host,
		dbOptions.Port,
		dbOptions.User,
		dbOptions.Password,
		dbOptions.DBName,
		dbOptions.SSLMode,
		migrationApplication,
	)

	sqlDB, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := sqlDB.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	release, err := holdMigrationLock(context.Background(), sqlDB, log.Printf)
	if err != nil {
		return err
	}
	defer func() {
		if releaseErr := release(); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
	}()

	return fn()
}

// holdMigrationLock waits until it holds the migration lock, and returns the function that releases
// it. It uses two connections of database: one for the transaction that holds the lock, and another to
// find out who holds it while it waits.
func holdMigrationLock(ctx context.Context, database *sql.DB, logf func(string, ...any)) (func() error, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin the transaction of the migration lock: %w", err)
	}
	// The transaction is idle while the migration runs. The database mustn't end it for that.
	if _, err := tx.ExecContext(ctx, "SET LOCAL idle_in_transaction_session_timeout = 0"); err != nil {
		return nil, errors.Join(fmt.Errorf("prepare the transaction of the migration lock: %w", err), tx.Rollback())
	}
	if err := waitForMigrationLock(ctx, database, tx, logf); err != nil {
		return nil, errors.Join(err, tx.Rollback())
	}

	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		keepMigrationLock(ctx, tx, stop, logf)
	}()
	return func() error {
		close(stop)
		<-done
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			return fmt.Errorf("release the migration lock: %w", err)
		}
		return nil
	}, nil
}

// waitForMigrationLock takes the lock in tx, and tries again as long as another session holds it.
func waitForMigrationLock(ctx context.Context, database *sql.DB, tx *sql.Tx, logf func(string, ...any)) error {
	started := time.Now()
	var reported time.Time
	for {
		var locked bool
		// Without arguments, the statement uses the simple query protocol. A statement with arguments
		// leaves a portal open, whose snapshot would make CREATE INDEX CONCURRENTLY in the migration wait
		// for this transaction, which waits for the migration.
		err := tx.QueryRowContext(ctx, tryMigrationLock).Scan(&locked)
		if err != nil {
			return fmt.Errorf("take the migration lock: %w", err)
		}
		if locked {
			if !reported.IsZero() {
				logf("Took the migration lock after waiting %s", time.Since(started).Round(time.Second))
			}
			return nil
		}
		if reported.IsZero() || time.Since(reported) >= migrationLockReport {
			logf("Waiting for another migration of this database to finish. %s", describeMigrationLockHolder(ctx, database))
			reported = time.Now()
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the migration lock: %w", ctx.Err())
		case <-time.After(migrationLockPoll):
		}
	}
}

// keepMigrationLock runs a statement in tx now and then until stop is closed.
func keepMigrationLock(ctx context.Context, tx *sql.Tx, stop <-chan struct{}, logf func(string, ...any)) {
	ticker := time.NewTicker(migrationLockKeepAlive)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if _, err := tx.ExecContext(ctx, "SELECT 1"); err != nil {
				logf("Lost the migration lock: %v. Another server may start to migrate the database meanwhile.", err)
				return
			}
		}
	}
}

// migrationLockHolder is the session that holds the migration lock.
type migrationLockHolder struct {
	PID         int
	User        string
	Application string
	Client      string
	State       string
	// Held is how long its transaction has been open. It is zero for a session-level lock that no
	// transaction holds.
	Held time.Duration
}

func (h migrationLockHolder) String() string {
	text := fmt.Sprintf("Server process %d holds the lock (user %q, application %q, client %q, %s",
		h.PID, h.User, h.Application, h.Client, h.State)
	if h.Held >= time.Second {
		text += fmt.Sprintf(" for %s", h.Held.Round(time.Second))
	}
	text += ")."
	if h.State == "idle" {
		text += " It is idle, so it may be a lock that an older version of Agartha left behind on a" +
			" connection of a pooler such as PgBouncer. pg_terminate_backend releases it."
	}
	return text
}

// describeMigrationLockHolder tells who holds the migration lock, as far as the database shows it to
// this user.
func describeMigrationLockHolder(ctx context.Context, database *sql.DB) string {
	var holder migrationLockHolder
	var held float64
	err := database.QueryRowContext(ctx, `
		SELECT l.pid,
			coalesce(a.usename, ''), coalesce(a.application_name, ''), coalesce(host(a.client_addr), ''),
			coalesce(a.state, 'unknown state'), coalesce(extract(epoch FROM now() - a.xact_start), 0)
		FROM pg_locks l LEFT JOIN pg_stat_activity a ON a.pid = l.pid
		WHERE l.locktype = 'advisory' AND l.granted
			AND l.classid = $1 AND l.objid = $2 AND l.objsubid = 2
		LIMIT 1`,
		migrationAdvisoryLockKey1, migrationAdvisoryLockKey2,
	).Scan(&holder.PID, &holder.User, &holder.Application, &holder.Client, &holder.State, &held)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "The lock has just been released."
	case err != nil:
		return fmt.Sprintf("Can't tell who holds the lock: %v.", err)
	}
	holder.Held = time.Duration(held * float64(time.Second))
	return holder.String()
}
