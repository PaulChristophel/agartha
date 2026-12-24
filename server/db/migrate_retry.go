package db

import (
	"errors"
	"log"
	"net"
	"strings"

	"github.com/PaulChristophel/agartha/server/config"
)

// RunMigrations updates the database. It tries again after temporary errors, so that the log of a
// successful migration also shows what went wrong before.
func RunMigrations(options config.DBOptions) error {
	migrate := Migrate
	if options.Tables.UseJSONB {
		migrate = MigrateJSONB
	}
	return retryTemporary(options, func() error { return migrate(options.Tables) })
}

func retryTemporary(options config.DBOptions, migrate func() error) error {
	backoff := options.RetryInitialBackoff
	for attempt := 1; ; attempt++ {
		err := migrate()
		if err == nil || attempt >= options.RetryAttempts || !isTemporary(err) {
			return err
		}
		log.Printf("Migration attempt %d/%d failed: %v. Retrying in %s...", attempt, options.RetryAttempts, err, backoff)
		retryDelay(backoff)
		backoff = nextBackoff(backoff, options.RetryMaxBackoff, options.RetryMultiplier)
	}
}

// isTemporary tells whether an error comes from the database's load, connection or other sessions rather than from
// the migration itself.
func isTemporary(err error) bool {
	var state interface{ SQLState() string }
	if errors.As(err, &state) {
		code := state.SQLState()
		return code == "55P03" || // a lock was not available in time
			code == "57014" || // a statement took too long, often because it waited for a lock
			strings.HasPrefix(code, "08") || // connection failure
			strings.HasPrefix(code, "40") || // deadlock or serialization failure
			strings.HasPrefix(code, "53") || // too many connections or other resources
			strings.HasPrefix(code, "57P") || // the server is restarting
			// Another session changed the same function or table. This code has many other causes.
			code == "XX000" && strings.Contains(err.Error(), "tuple concurrently updated")
	}
	var network net.Error
	return errors.As(err, &network)
}
