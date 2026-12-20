package model

import (
	"encoding/json"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestJobsAreReadWithoutCredentials(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	loads := map[string]string{
		`{"fun":"a.b","key":"hunter2","token":"hunter2","kwargs":{"client":"local","token":"hunter2","password":"hunter2"}}`: `{"fun":"a.b","kwargs":{"client":"local"}}`,
		// Arguments of functions stay, so that jobs can be run again.
		`{"arg":[{"__kwarg__":true,"key":"mine"}],"kwargs":null}`: `{"arg":[{"__kwarg__":true,"key":"mine"}],"kwargs":null}`,
		`["key"]`:                                `["key"]`,
		`{"kwargs":{"token":"hunter2"},"x":NaN}`: `"The data of this job isn't valid JSON."`,
	}
	// Rows are read one by one and as a list, in both ways that the table may store them.
	for stored, want := range loads {
		for _, value := range []any{stored, []byte(stored)} {
			rows := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"jid", "load"}).AddRow("1", value) }
			mock.ExpectQuery("SELECT").WillReturnRows(rows())
			mock.ExpectQuery("SELECT").WillReturnRows(rows())
			var one JID
			var list []JID
			require.NoError(t, database.Table("jobs").Find(&one).Error)
			require.NoError(t, database.Table("jobs").Find(&list).Error)
			for _, job := range []JID{one, list[0]} {
				shown, err := json.Marshal(job.Load)
				require.NoError(t, err)
				require.JSONEq(t, want, string(shown))
			}
		}
	}
	require.NoError(t, mock.ExpectationsWereMet())
}
