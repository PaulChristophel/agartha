package teams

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

func TestGetTeam(t *testing.T) {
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
			rows := sqlmock.NewRows([]string{"id", "name"})
			if test.found {
				rows.AddRow(5, "Web")
			}
			if !test.superuser {
				mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"team_id"}).AddRow(5))
			}
			mock.ExpectQuery(`FROM "teams"`).WillReturnRows(rows)
			if test.found {
				if !test.superuser {
					mock.ExpectQuery(`FROM "team_members"`).WillReturnRows(sqlmock.NewRows([]string{"team_id", "user_id", "admin"}).AddRow(5, 7, false))
				}
				mock.ExpectQuery(`FROM "team_groups"`).WillReturnRows(sqlmock.NewRows([]string{"team_id", "name"}))
				mock.ExpectQuery(`FROM "team_salt_groups"`).WillReturnRows(sqlmock.NewRows([]string{"team_id", "name"}).AddRow(5, "agartha/web"))
				mock.ExpectQuery(`FROM team_members`).WillReturnRows(sqlmock.NewRows([]string{"team_id", "username"}).AddRow(5, "alice"))
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7, IsSuperuser: test.superuser}) }), database)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/teams/5", nil))
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.found {
				require.Contains(t, response.Body.String(), `"name":"Web"`)
				require.Contains(t, response.Body.String(), `"salt_groups":["agartha/web"]`)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
