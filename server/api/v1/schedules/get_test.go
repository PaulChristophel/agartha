package schedules

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestGetSchedule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, test := range map[string]struct {
		superuser, found bool
		status           int
	}{
		"own":                 {false, true, http.StatusOK},
		"someone else's":      {false, false, http.StatusNotFound},
		"any, for superusers": {true, true, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			rows := sqlmock.NewRows([]string{"id", "user_id", "job_id"})
			if test.found {
				rows.AddRow(5, 7, 3)
			}
			if test.superuser {
				mock.ExpectQuery(`FROM "job_schedules" WHERE "job_schedules"."id" = \$1`).WithArgs(5, 1).WillReturnRows(rows)
			} else {
				mock.ExpectQuery(`FROM "job_schedules" WHERE user_id = \$1 AND "job_schedules"."id" = \$2`).WithArgs(7, 5, 1).WillReturnRows(rows)
			}
			if test.found {
				mock.ExpectQuery(`FROM "job_templates"`).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(3, "Patch"))
				mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(7, "alice"))
				mock.ExpectQuery(`FROM "job_runs" WHERE schedule_id = \$1 ORDER BY id DESC LIMIT \$2`).WithArgs(5, 1).
					WillReturnRows(sqlmock.NewRows([]string{"id", "state"}).AddRow(9, "failed"))
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7, IsSuperuser: test.superuser}) }), database, nil, nil, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/schedules/5", nil))
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.found {
				require.Contains(t, response.Body.String(), `"state":"failed"`)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
