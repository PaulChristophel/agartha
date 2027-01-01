package alerts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type finder map[string][]string

func (f finder) QuietDays() int { return 3 }

func (f finder) Problems(_ context.Context, kind string) ([]string, bool, error) {
	return append([]string{}, f[kind]...), true, nil
}

func TestAlerts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	problems := finder{"quiet": {"db1", "web1"}, "conformity": {"db1"}, "key": {"new1"}, "failures": {"state.apply"}}
	for name, test := range map[string]struct {
		query string
		user  model.AuthUser
		scope saltaccess.Scope
		// permissions are read for users who aren't staff.
		permissions string
		status      int
		want        string
	}{
		"everything": {
			"", model.AuthUser{ID: 7, IsSuperuser: true}, saltaccess.Everything(), "", http.StatusOK,
			`{"counts":{"quiet":2,"conformity":1,"key":1,"failures":1},"quiet_days":3,"alerts":[
				{"kind":"quiet","subject":"db1","since":null},{"kind":"quiet","subject":"web1","since":"2026-12-01T00:00:00Z"},
				{"kind":"conformity","subject":"db1","since":null},{"kind":"key","subject":"new1","since":null},
				{"kind":"failures","subject":"state.apply","since":null}]}`,
		},
		"some minions": {
			"", model.AuthUser{ID: 7}, saltaccess.Parse([]any{map[string]any{"web*": []any{"test.*"}}}), `[{"web*":["test.*"]}]`, http.StatusOK,
			`{"counts":{"quiet":1,"conformity":0},"quiet_days":3,"alerts":[{"kind":"quiet","subject":"web1","since":"2026-12-01T00:00:00Z"}]}`,
		},
		"one kind": {
			"?kind=failures", model.AuthUser{ID: 7}, saltaccess.Everything(), "", http.StatusOK,
			`{"counts":{"failures":1},"quiet_days":3,"alerts":[{"kind":"failures","subject":"state.apply","since":null}]}`,
		},
		"unknown kind": {"?kind=x", model.AuthUser{ID: 7}, saltaccess.Everything(), "", http.StatusBadRequest, ""},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			if test.permissions != "" {
				mock.ExpectQuery(`FROM "user_settings"`).WillReturnRows(sqlmock.NewRows([]string{"salt_permissions"}).AddRow(test.permissions))
			}
			if test.status == http.StatusOK {
				mock.ExpectQuery(`FROM "agartha_alerts" WHERE kind IN`).WillReturnRows(sqlmock.NewRows([]string{"kind", "subject", "since"}).
					AddRow("quiet", "web1", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)))
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) {
				c.Set("auth_user", test.user)
				saltaccess.Set(c, test.scope)
			}), database, problems)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/alerts"+test.query, nil))
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.want != "" {
				require.JSONEq(t, test.want, response.Body.String())
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
