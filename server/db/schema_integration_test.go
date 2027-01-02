//go:build integration

package db

import (
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
)

func TestCheckSchema(t *testing.T) {
	options, pool := connectWithLimit(t, 5)
	resetMigrationSchema(t, pool)
	t.Cleanup(func() { resetMigrationSchema(t, pool) })
	check := func() SchemaState {
		state, err := CheckSchema(t.Context(), DB)
		require.NoError(t, err)
		return state
	}

	empty := check()
	require.True(t, empty.Outdated())
	require.Zero(t, empty.Migration)
	require.Contains(t, empty.Missing, "auth_user")

	options.Tables = config.NewConfig().DB.Tables
	require.NoError(t, RunMigrations(options))
	// Every column of the models has to be found, or Agartha would complain forever.
	current := check()
	require.Empty(t, current.Missing)
	require.Equal(t, current.Needed, current.Migration)
	require.False(t, current.Outdated())
	require.False(t, current.Dirty)

	// As before a release that added these, which have no SQL migration.
	_, err := pool.Exec(`DROP TABLE change_freezes; ALTER TABLE job_runs DROP COLUMN jid`)
	require.NoError(t, err)
	old := check()
	require.True(t, old.Outdated())
	require.Equal(t, []string{"change_freezes", "job_runs.jid"}, old.Missing)
	require.NoError(t, RunMigrations(options))
	require.False(t, check().Outdated())

	_, err = pool.Exec(`UPDATE schema_migrations SET version = version - 1, dirty = true`)
	require.NoError(t, err)
	halfway := check()
	require.True(t, halfway.Outdated())
	require.True(t, halfway.Dirty)
	// Another server has a newer version already.
	_, err = pool.Exec(`UPDATE schema_migrations SET version = version + 2, dirty = false`)
	require.NoError(t, err)
	require.False(t, check().Outdated())
}
