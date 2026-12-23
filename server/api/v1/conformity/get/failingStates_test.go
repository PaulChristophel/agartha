package conformity

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestFailingStates(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	// Callers only get the minions that they can read.
	mock.ExpectQuery(`FROM vw_salt_highstates AS highstate .*highstate.id .*GROUP BY state, state_id, sls ORDER BY minions DESC.* LIMIT`).
		WillReturnRows(sqlmock.NewRows([]string{"state", "state_id", "sls", "minions", "examples"}).
			AddRow("pkg.installed", "nginx", "web", 7, []byte(`["web1","web2"]`)))
	found, err := failingStates(database, saltaccess.Parse([]any{map[string]any{"web*": []any{"test.*"}}}), 20)
	require.NoError(t, err)
	require.Equal(t, []FailingState{{State: "pkg.installed", StateID: "nginx", SLS: "web", Minions: 7, Examples: []string{"web1", "web2"}}}, found)
	require.NoError(t, mock.ExpectationsWereMet())
}
