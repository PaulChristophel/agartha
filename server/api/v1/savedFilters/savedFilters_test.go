package savedFilters

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestSavedFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)

	const callerID, otherID = 7, 8
	expectFilter := func(mock sqlmock.Sqlmock, owner int, role string) {
		mock.ExpectQuery(`SELECT \* FROM "saved_filters" WHERE \(+user_id = \$1 OR shared OR id IN .*\) AND "saved_filters"."id" = \$5`).
			WithArgs(callerID, model.SharedFilter, callerID, callerID, 3, 1).WillReturnRows(filterRow(owner))
		expectOwner(mock, owner)
		expectShares(mock, role)
	}
	for _, test := range []struct {
		name       string
		method     string
		path       string
		body       string
		mock       func(sqlmock.Sqlmock)
		wantStatus int
		wantBody   string
	}{
		{
			name: "lists the filters of a page", method: http.MethodGet, path: "/saved_filters?page=returns",
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`SELECT \* FROM "saved_filters" WHERE \(+user_id = \$1 OR shared OR id IN .*\) AND page = \$5 ORDER BY lower\(name\), id`).
					WithArgs(callerID, model.SharedFilter, callerID, callerID, "returns").WillReturnRows(filterRow(otherID))
				expectOwner(mock, otherID)
				expectShares(mock, model.RoleUse)
			},
			wantStatus: http.StatusOK, wantBody: `"owner":"owner","editable":false,"manageable":false`,
		},
		{
			name: "saves filters", method: http.MethodPost, path: "/saved_filters",
			body: `{"page":"returns","name":" Failures ","query":"?success=false"}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery(`INSERT INTO "saved_filters"`).WithArgs(callerID, "returns", "Failures", "success=false", false).
					WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(3, time.Now(), time.Now()))
				mock.ExpectExec(`DELETE FROM "team_shares"`).WithArgs(model.SharedFilter, 3).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
				expectShares(mock, "")
			},
			wantStatus: http.StatusCreated, wantBody: `"query":"success=false"`,
		},
		{
			name: "refuses unknown pages", method: http.MethodPost, path: "/saved_filters",
			body:       `{"page":"keys","name":"Waiting","query":"a=b"}`,
			wantStatus: http.StatusBadRequest, wantBody: "The page must be one of",
		},
		{
			name: "refuses to save nothing", method: http.MethodPost, path: "/saved_filters",
			body:       `{"page":"returns","name":"All","query":""}`,
			wantStatus: http.StatusBadRequest, wantBody: "no filters to save",
		},
		{
			name: "lets teams with the edit role change it", method: http.MethodPut, path: "/saved_filters/3",
			body: `{"name":"Failures","query":"success=false"}`,
			mock: func(mock sqlmock.Sqlmock) {
				expectFilter(mock, otherID, model.RoleEdit)
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "saved_filters" SET "name"=\$1,"query"=\$2,"shared"=\$3,"updated_at"=\$4 WHERE "id" = \$5`).
					WithArgs("Failures", "success=false", false, sqlmock.AnyArg(), 3).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
				expectShares(mock, model.RoleEdit)
			},
			wantStatus: http.StatusOK, wantBody: `"name":"Failures"`,
		},
		{
			name: "doesn't let others change it", method: http.MethodPut, path: "/saved_filters/3",
			body:       `{"name":"Failures","query":"success=false"}`,
			mock:       func(mock sqlmock.Sqlmock) { expectFilter(mock, otherID, model.RoleUse) },
			wantStatus: http.StatusForbidden, wantBody: "Only the owner and teams",
		},
		{
			name: "only lets the owner delete it", method: http.MethodDelete, path: "/saved_filters/3",
			mock:       func(mock sqlmock.Sqlmock) { expectFilter(mock, otherID, model.RoleEdit) },
			wantStatus: http.StatusForbidden, wantBody: "Only the owner can delete",
		},
		{
			name: "deletes a filter with its shares", method: http.MethodDelete, path: "/saved_filters/3",
			mock: func(mock sqlmock.Sqlmock) {
				expectFilter(mock, callerID, "")
				mock.ExpectBegin()
				mock.ExpectExec(`DELETE FROM "team_shares"`).WithArgs(model.SharedFilter, 3).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec(`DELETE FROM "saved_filters"`).WithArgs(3).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantStatus: http.StatusNoContent,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "username", "is_active"}).AddRow(callerID, "caller", true))
			if test.mock != nil {
				test.mock(mock)
			}

			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) {
				c.Set("user_id", uint(callerID))
				c.Set("username", "caller")
			}, middleware.ActiveUserRequired(database)), database)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, strings.NewReader(test.body)))

			require.Equal(t, test.wantStatus, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), test.wantBody)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func filterRow(owner int) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{"id", "user_id", "page", "name", "query", "shared", "created_at", "updated_at"}).
		AddRow(3, owner, "returns", "Failed gtad runs", "args=gtad&success=false", false, now, now)
}

func expectOwner(mock sqlmock.Sqlmock, owner int) {
	mock.ExpectQuery(`SELECT \* FROM "auth_user" WHERE "auth_user"."id" = \$1`).WithArgs(owner).
		WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(owner, "owner"))
}

// expectShares expects a look at the teams of a filter. With a role, the caller is in one that has it.
func expectShares(mock sqlmock.Sqlmock, role string) {
	rows := sqlmock.NewRows([]string{"object_id", "team_id", "team", "role", "mine"})
	if role != "" {
		rows.AddRow(3, 4, "Web team", role, true)
	}
	mock.ExpectQuery(`FROM team_shares s JOIN teams`).WillReturnRows(rows)
}
