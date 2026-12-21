package inventories

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/gitsource"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func mockDatabase(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	connection, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{})
	require.NoError(t, err)
	return database, mock
}

const stored = `{"devices":[{"name":"a","address":"a1","host_keys":["k"]},{"name":"b"}]}`

func devicesOf(names ...string) *model.DeviceList {
	list := &model.DeviceList{Devices: []model.Device{{Name: "a", Address: "a1"}}}
	for _, name := range names {
		list.Devices = append(list.Devices, model.Device{Name: name})
	}
	return list
}

func TestStore(t *testing.T) {
	for _, test := range []struct {
		name    string
		found   *model.DeviceList
		owner   uint
		matched int64
		changed bool
		edited  any
		problem error
	}{
		{name: "leaves the same devices alone", found: devicesOf("b"), owner: 1, matched: 1},
		{name: "stores other devices and keeps trusted keys", found: devicesOf("c"), owner: 1, matched: 1, changed: true},
		{name: "marks changes of someone else", found: devicesOf("c"), owner: 2, matched: 1, changed: true, edited: 1},
		{name: "ignores a repository that was replaced", found: devicesOf("c"), owner: 1, problem: errSourceChanged},
	} {
		t.Run(test.name, func(t *testing.T) {
			database, mock := mockDatabase(t)
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT \* FROM "inventories" .* FOR UPDATE`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "tgt_type", "devices", "user_id"}).AddRow(3, model.TargetDevices, stored, test.owner))
			mock.ExpectExec(`UPDATE "inventory_sources"`).WillReturnResult(sqlmock.NewResult(0, test.matched))
			if test.changed {
				mock.ExpectExec(`UPDATE "inventories" SET "devices"=\$1,"edited_by_id"=\$2`).
					WithArgs(sqlmock.AnyArg(), test.edited, sqlmock.AnyArg(), 3).WillReturnResult(sqlmock.NewResult(0, 1))
			}
			if test.problem == nil {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			syncer := &Syncer{Follower: &gitsource.Follower{Database: database, Log: zap.NewNop()}}
			changed, err := syncer.store(t.Context(), model.InventorySource{InventoryID: 3, UserID: 1}, contents{list: *test.found, commit: "c"})
			require.ErrorIs(t, err, test.problem)
			require.Equal(t, test.changed, changed)
			if test.changed {
				require.Equal(t, []string{"k"}, test.found.Devices[0].HostKeys)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestCheckFollowed(t *testing.T) {
	trusted := devicesOf("b")
	trusted.Devices[1].HostKeys = []string{"new"}
	for name, test := range map[string]struct {
		next    *model.DeviceList
		sources int
		problem error
	}{
		"anything without a repository": {devicesOf("c"), 0, nil},
		"trusted keys":                  {trusted, 1, nil},
		"other devices":                 {devicesOf("c"), 1, ErrFollows},
	} {
		t.Run(name, func(t *testing.T) {
			database, mock := mockDatabase(t)
			mock.ExpectQuery(`SELECT \* FROM "inventories" .* FOR UPDATE`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "tgt_type", "devices", "updated_at"}).AddRow(3, model.TargetDevices, stored, time.Now()))
			mock.ExpectQuery(`SELECT count\(\*\) FROM "inventory_sources"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(test.sources))
			require.ErrorIs(t, CheckFollowed(database, model.Inventory{ID: 3, TgtType: model.TargetDevices, Devices: test.next}), test.problem)
		})
	}
}
