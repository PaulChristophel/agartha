package preferences

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestPreferences(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)

	const unset = `{"theme":"light","target":"","target_type":"glob","timeout":0,"rows_per_page":0,"dashboard":{"order":[],"hidden":[]}}`
	const dark = `{"theme":"dark","target":"web*","target_type":"glob","timeout":30,"rows_per_page":50,"dashboard":{"order":["failures","waiting"],"hidden":["status"]}}`
	stored := func(value any) func(sqlmock.Sqlmock) {
		return func(mock sqlmock.Sqlmock) {
			mock.ExpectQuery(`SELECT settings->>'preferences' FROM user_settings WHERE user_id = \$1`).
				WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"preferences"}).AddRow(value))
		}
	}
	saved := func(rows int64) func(sqlmock.Sqlmock) {
		return func(mock sqlmock.Sqlmock) {
			mock.ExpectExec(`UPDATE user_settings`).WithArgs(dark, 7).WillReturnResult(sqlmock.NewResult(0, rows))
		}
	}
	for _, test := range []struct {
		name, body string
		mock       func(sqlmock.Sqlmock)
		status     int
		want       string
	}{
		{name: "nothing stored", mock: stored(nil), status: http.StatusOK, want: unset},
		{name: "stored", mock: stored(dark), status: http.StatusOK, want: dark},
		{name: "stored without newer fields", mock: stored(`{"theme":"dark"}`), status: http.StatusOK, want: strings.Replace(unset, "light", "dark", 1)},
		{name: "stored value no longer valid", mock: stored(`{"theme":"pink","timeout":3}`), status: http.StatusOK, want: unset},
		{name: "save", body: strings.Replace(dark, "web*", " web* ", 1), mock: saved(1), status: http.StatusOK, want: dark},
		{name: "no settings row", body: dark, mock: saved(0), status: http.StatusInternalServerError, want: "Failed to save your preferences."},
		{name: "theme", body: `{"theme":"pink"}`, status: http.StatusBadRequest, want: "The theme must be one of"},
		{name: "target type", body: `{"target_type":"x"}`, status: http.StatusBadRequest, want: "The target type must be one of"},
		{name: "target", body: `{"target":"\u0000"}`, status: http.StatusBadRequest, want: "The target is too long"},
		{name: "timeout", body: `{"timeout":-1}`, status: http.StatusBadRequest, want: "The timeout must be"},
		{name: "rows", body: `{"rows_per_page":7}`, status: http.StatusBadRequest, want: "The rows per page must be"},
		{name: "dashboard null", body: `{"dashboard":null}`, mock: func(mock sqlmock.Sqlmock) {
			mock.ExpectExec(`UPDATE user_settings`).WillReturnResult(sqlmock.NewResult(0, 1))
		}, status: http.StatusOK, want: unset},
		{name: "card twice", body: `{"dashboard":{"order":["keys","keys"]}}`, status: http.StatusBadRequest, want: "The dashboard must name"},
		{name: "card name", body: `{"dashboard":{"hidden":["Keys!"]}}`, status: http.StatusBadRequest, want: "The dashboard must name"},
		{name: "too large", body: `{"target":"` + strings.Repeat("x", maxBodySize) + `"}`, status: http.StatusBadRequest, want: "too large"},
	} {
		t.Run(test.name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
				Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true,
			})
			require.NoError(t, err)
			mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "username", "is_active"}).AddRow(7, "alice", true))
			if test.mock != nil {
				test.mock(mock)
			}

			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) {
				c.Set("user_id", uint(7))
				c.Set("username", "alice")
			}, middleware.ActiveUserRequired(database)), database)
			method := http.MethodGet
			if test.body != "" {
				method = http.MethodPut
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, "/preferences", strings.NewReader(test.body)))
			require.Equal(t, test.status, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), test.want)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
