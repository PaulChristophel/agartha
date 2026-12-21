package runs

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestResolveTarget(t *testing.T) {
	const me, other = 7, 8
	onInventory := model.JobCommand{Client: "local", Tgt: "3", TgtType: model.TargetInventory}
	for name, test := range map[string]struct {
		command    model.JobCommand
		owner      int
		unattended bool
		tgt        string
		problem    string
	}{
		"Salt target":          {command: model.JobCommand{Client: "local", Tgt: "3", TgtType: "glob"}, tgt: "3"},
		"own":                  {command: onInventory, owner: me, unattended: true, tgt: "web*"},
		"shared":               {command: onInventory, owner: other, tgt: "web*"},
		"shared, unattended":   {command: onInventory, owner: other, unattended: true, tgt: "3", problem: "belongs to someone else"},
		"missing":              {command: onInventory, tgt: "3", problem: "was deleted"},
		"no ID":                {command: model.JobCommand{Client: "local", Tgt: "x", TgtType: model.TargetInventory}, tgt: "x", problem: "was deleted"},
		"runner has no target": {command: model.JobCommand{Client: "runner", TgtType: model.TargetInventory}},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = sqlDB.Close() }()
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
			require.NoError(t, err)
			if test.command.TgtType == model.TargetInventory && test.command.Tgt == "3" {
				rows := sqlmock.NewRows([]string{"id", "name", "tgt", "tgt_type", "user_id"})
				if test.owner != 0 {
					rows.AddRow(3, "Web", "web*", "glob", test.owner)
				}
				mock.ExpectQuery(`FROM "inventories" WHERE \(user_id = \$1 OR shared\)`).WithArgs(me, 3, 1).WillReturnRows(rows)
			}
			problem, err := ResolveTarget(t.Context(), database, model.AuthUser{ID: me}, &test.command, nil, test.unattended)
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
			require.Equal(t, test.tgt, test.command.Tgt)
			if test.problem == "" {
				require.Empty(t, problem)
			} else {
				require.Contains(t, problem, test.problem)
			}
		})
	}
}
