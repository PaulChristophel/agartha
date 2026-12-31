package teams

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
)

func TestSetSaltGroups(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, test := range map[string]struct {
		superuser bool
		body      string
		status    int
	}{
		"team admins can't":       {false, `{"salt_groups":["agartha/web"]}`, http.StatusForbidden},
		"an LDAP group's name":    {true, `{"salt_groups":["agartha/web","web-admins"]}`, http.StatusBadRequest},
		"without a list":          {true, `{}`, http.StatusBadRequest},
		"superusers":              {true, `{"salt_groups":["agartha/web","agartha/db","agartha/web"]}`, http.StatusOK},
		"superusers, taking away": {true, `{"salt_groups":[]}`, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
			require.NoError(t, err)
			if test.superuser {
				mock.ExpectQuery(`FROM "teams"`).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(5, "Web"))
			}
			if test.status == http.StatusOK {
				mock.ExpectBegin()
				mock.ExpectQuery(`FROM team_salt_groups`).WillReturnRows(sqlmock.NewRows([]string{"user_id", "name"}))
				mock.ExpectExec(`DELETE FROM "team_salt_groups"`).WillReturnResult(sqlmock.NewResult(0, 1))
				if strings.Contains(test.body, "web") {
					mock.ExpectExec(`INSERT INTO "team_salt_groups"`).WithArgs(5, "agartha/db", 5, "agartha/web").WillReturnResult(sqlmock.NewResult(0, 2))
				}
				mock.ExpectCommit()
				mock.ExpectQuery(`FROM "team_groups"`).WillReturnRows(sqlmock.NewRows([]string{"team_id", "name"}))
				mock.ExpectQuery(`FROM "team_salt_groups"`).WillReturnRows(sqlmock.NewRows([]string{"team_id", "name"}))
				mock.ExpectQuery(`FROM team_members`).WillReturnRows(sqlmock.NewRows([]string{"team_id", "username"}))
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7, IsSuperuser: test.superuser}) }), database)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/teams/5/salt_groups", strings.NewReader(test.body)))
			require.Equal(t, test.status, response.Code, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
