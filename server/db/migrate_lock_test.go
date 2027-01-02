package db

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMigrationLockHolderString(t *testing.T) {
	busy := migrationLockHolder{PID: 42, User: "salt-oitstg", Application: migrationApplication, Client: "10.0.0.5", State: "idle in transaction", Held: 90*time.Second + 400*time.Millisecond}
	require.Equal(t, `Server process 42 holds the lock (user "salt-oitstg", application "agartha-migrate", client "10.0.0.5", idle in transaction for 1m30s).`, busy.String())

	left := migrationLockHolder{PID: 7, User: "salt-oitdev", State: "idle"}
	require.Contains(t, left.String(), `Server process 7 holds the lock (user "salt-oitdev", application "", client "", idle).`)
	require.Contains(t, left.String(), "pg_terminate_backend releases it")
}

func TestLockedDriverLeavesLockingOut(t *testing.T) {
	var driver lockedDriver
	require.NoError(t, driver.Lock())
	require.NoError(t, driver.Unlock())
}
