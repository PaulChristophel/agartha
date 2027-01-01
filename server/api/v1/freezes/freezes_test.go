package freezes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestFreezes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const nights = `{"name":"Work hours","enabled":true,"cron":"0  6 * * 1-5","duration":960,"time_zone":"UTC","exempt_jobs":[5,3,5]}`
	for name, test := range map[string]struct {
		method, path, body string
		superuser          bool
		expect             func(sqlmock.Sqlmock)
		status             int
		contains, without  string
	}{
		"plan": {method: http.MethodPost, path: "/freezes", body: nights, superuser: true, status: http.StatusCreated, contains: `"exempt_jobs":[3,5]`, expect: func(mock sqlmock.Sqlmock) {
			mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			mock.ExpectQuery(`INSERT INTO "change_freezes"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		}},
		"only superusers plan":         {method: http.MethodPost, path: "/freezes", body: nights, status: http.StatusForbidden},
		"only superusers delete":       {method: http.MethodDelete, path: "/freezes/1", status: http.StatusForbidden},
		"only superusers see all jobs": {method: http.MethodGet, path: "/freezes/jobs", status: http.StatusForbidden},
		"without a name":               {method: http.MethodPost, path: "/freezes", body: `{"cron":"0 6 * * *","duration":60,"time_zone":"UTC"}`, superuser: true, status: http.StatusBadRequest, contains: "name"},
		"without a time":               {method: http.MethodPost, path: "/freezes", body: `{"name":"x","time_zone":"UTC"}`, superuser: true, status: http.StatusBadRequest, contains: "start"},
		"unknown": {method: http.MethodPut, path: "/freezes/9", body: nights, superuser: true, status: http.StatusNotFound, expect: func(mock sqlmock.Sqlmock) {
			mock.ExpectQuery(`SELECT \* FROM "change_freezes"`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
		}},
		"everyone sees them, but not which jobs are exempt": {method: http.MethodGet, path: "/freezes", status: http.StatusOK, contains: `"active":true`, without: "42", expect: func(mock sqlmock.Sqlmock) {
			mock.ExpectQuery(`SELECT \* FROM "change_freezes"`).WillReturnRows(sqlmock.NewRows([]string{"id", "name", "enabled", "cron", "duration", "time_zone", "exempt_jobs"}).
				AddRow(1, "Always", true, "0 0 * * *", 1440, "UTC", "[42]"))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true})
			require.NoError(t, err)
			if test.expect != nil {
				test.expect(mock)
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) {
				c.Set("auth_user", model.AuthUser{ID: 7, Username: "ann", IsSuperuser: test.superuser})
			}), database)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, strings.NewReader(test.body)))
			require.Equal(t, test.status, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), test.contains)
			if test.without != "" {
				require.NotContains(t, strings.Split(response.Body.String(), "exempt_jobs")[1], test.without)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
