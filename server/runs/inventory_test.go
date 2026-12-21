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
		command model.JobCommand
		owner   int
		start   Start
		edited  any
		tgt     string
		problem string
	}{
		"Salt target":          {command: model.JobCommand{Client: "local", Tgt: "3", TgtType: "glob"}, tgt: "3"},
		"own":                  {command: onInventory, owner: me, start: Unattended, tgt: "web*"},
		"shared":               {command: onInventory, owner: other, tgt: "web*"},
		"shared, unattended":   {command: onInventory, owner: other, start: Unattended, tgt: "3", problem: "belongs to someone else"},
		"shared, by token":     {command: onInventory, owner: other, start: ByToken, tgt: "web*"},
		"edited, by hand":      {command: onInventory, owner: me, edited: other, tgt: "web*"},
		"edited, by token":     {command: onInventory, owner: other, edited: 9, start: ByToken, tgt: "3", problem: "Someone other than the owner changed"},
		"edited, unattended":   {command: onInventory, owner: me, edited: other, start: Unattended, tgt: "3", problem: "until the owner saves it"},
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
				rows := sqlmock.NewRows([]string{"id", "name", "tgt", "tgt_type", "user_id", "edited_by_id"})
				if test.owner != 0 {
					rows.AddRow(3, "Web", "web*", "glob", test.owner, test.edited)
				}
				mock.ExpectQuery(`FROM "inventories" WHERE \(+user_id = \$1 OR shared OR id IN `).WithArgs(me, model.SharedInventory, me, me, 3, 1).WillReturnRows(rows)
			}
			problem, err := ResolveTarget(t.Context(), database, model.AuthUser{ID: me}, &test.command, nil, test.start)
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

func TestResolveDevices(t *testing.T) {
	list := `{"devices":[{"name":"pi1"}]}`
	for name, test := range map[string]struct {
		place, tgtType, inventory string
		devices                   any
		problem                   string
	}{
		"devices from a runner":  {model.OnRunner, model.TargetInventory, model.TargetDevices, list, ""},
		"devices on minions":     {model.OnMinions, model.TargetInventory, model.TargetDevices, list, "Only playbooks from a runner"},
		"minions from a runner":  {model.OnRunner, model.TargetInventory, "glob", nil, "lists no devices"},
		"no inventory":           {model.OnRunner, "glob", "", nil, "needs an inventory"},
		"minions of the master":  {model.OnMaster, model.TargetInventory, "glob", nil, ""},
		"devices without a list": {model.OnRunner, model.TargetInventory, model.TargetDevices, nil, "is empty"},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = sqlDB.Close() }()
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
			require.NoError(t, err)
			if test.tgtType == model.TargetInventory {
				mock.ExpectQuery(`FROM "inventories"`).WillReturnRows(sqlmock.NewRows([]string{"id", "name", "tgt", "tgt_type", "user_id", "devices"}).
					AddRow(3, "Lobby", "runner1", test.inventory, 7, test.devices))
			}
			// Nobody can bring their own devices.
			job := model.PlaybookJob{Place: test.place, Tgt: "3", TgtType: test.tgtType, Devices: &model.DeviceTarget{Runner: "other"}}
			problem, err := ResolveTarget(t.Context(), database, model.AuthUser{ID: 7}, &model.JobCommand{}, &job, Unattended)
			require.NoError(t, err)
			if test.problem != "" {
				require.Contains(t, problem, test.problem)
				require.Nil(t, job.Devices)
				return
			}
			require.Empty(t, problem)
			if test.place == model.OnRunner {
				require.Equal(t, &model.DeviceTarget{Runner: "runner1", List: model.DeviceList{Devices: []model.Device{{Name: "pi1"}}}}, job.Devices)
				require.Equal(t, "3", job.Tgt)
			} else {
				require.Nil(t, job.Devices)
			}
		})
	}
}
