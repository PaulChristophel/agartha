package savedJobs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const command = `{"client":"local","tgt":"web*","tgtType":"glob","fun":"test.ping"}`

func TestSavedJobs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)

	const callerID, otherID = 7, 8
	find := `SELECT \* FROM "job_templates" WHERE \(user_id = \$1 OR shared\) AND "job_templates"."id" = \$2`
	for _, test := range []struct {
		name       string
		method     string
		path       string
		body       string
		superuser  bool
		mock       func(sqlmock.Sqlmock)
		wantStatus int
		wantBody   string
	}{
		{
			name: "lists own and shared jobs", method: http.MethodGet, path: "/saved_jobs",
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`SELECT \* FROM "job_templates" WHERE user_id = \$1 OR shared ORDER BY lower\(name\), id`).
					WithArgs(callerID).WillReturnRows(templateRow(otherID, true))
				expectOwner(mock, otherID)
			},
			wantStatus: http.StatusOK, wantBody: `"owner":"owner","editable":false`,
		},
		{
			name: "creates a job", method: http.MethodPost, path: "/saved_jobs",
			body: `{"name":" Ping ","command":` + command + `}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery(`INSERT INTO "job_templates"`).
					WithArgs("Ping", "", sqlmock.AnyArg(), nil, nil, sqlmock.AnyArg(), callerID, false).
					WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(3, time.Now(), time.Now()))
				mock.ExpectCommit()
			},
			wantStatus: http.StatusCreated, wantBody: `"args":[],"kwargs":{}`,
		},
		{
			name: "saves a playbook without the command", method: http.MethodPost, path: "/saved_jobs",
			body: `{"name":"Site","command":` + command + `,"playbook":{"playbook_id":12,"version":3,"place":"minions","tgt":"*","tgtType":"glob"}}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery(`INSERT INTO "job_templates"`).
					WithArgs("Site", "", sqlmock.AnyArg(), sqlmock.AnyArg(), nil, sqlmock.AnyArg(), callerID, false).
					WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(4, time.Now(), time.Now()))
				mock.ExpectCommit()
			},
			wantStatus: http.StatusCreated, wantBody: `"tgt":"","tgtType":"","fun":"","args":[],"kwargs":{}},"playbook":{"playbook_id":12,"version":3`,
		},
		{
			name: "checks playbook options", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":"Site","playbook":{"playbook_id":12,"place":"minions","tgt":"*","tgtType":"glob","tags":"-e"}}`,
			wantStatus: http.StatusBadRequest, wantBody: "Tags may only contain",
		},
		{
			name: "refuses a rollout with a job that the caller can't see", method: http.MethodPost, path: "/saved_jobs",
			body: `{"name":"All","steps":[{"job_id":3,"time_limit":60}]}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, 3, 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			},
			wantStatus: http.StatusBadRequest, wantBody: "Step 1: The saved job was deleted or isn't shared any more.",
		},
		{
			name: "checks the steps of a rollout", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":"All","steps":[{"job_id":3,"time_limit":60},{"job_id":3}]}`,
			wantStatus: http.StatusBadRequest, wantBody: "Step 2: the time limit must be",
		},
		{
			name: "checks the survey", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":"Ping","command":` + command + `,"survey":[{"variable":"x","label":"X","type":"text"},{"variable":"x","label":"Y","type":"text"}]}`,
			wantStatus: http.StatusBadRequest, wantBody: "The variable x is asked twice.",
		},
		{
			name: "requires a target", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":"Ping","command":{"client":"local","fun":"test.ping"}}`,
			wantStatus: http.StatusBadRequest, wantBody: "A target is required.",
		},
		{
			name: "requires a name", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":" ","command":` + command + `}`,
			wantStatus: http.StatusBadRequest, wantBody: "A name is required.",
		},
		{
			name: "hides jobs that the caller can't see", method: http.MethodDelete, path: "/saved_jobs/3",
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, 3, 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "keeps shared jobs of others read-only", method: http.MethodPut, path: "/saved_jobs/3",
			body: `{"name":"Ping","command":` + command + `}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, 3, 1).WillReturnRows(templateRow(otherID, true))
				expectOwner(mock, otherID)
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name: "lets superusers delete shared jobs", method: http.MethodDelete, path: "/saved_jobs/3", superuser: true,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, 3, 1).WillReturnRows(templateRow(otherID, true))
				expectOwner(mock, otherID)
				mock.ExpectBegin()
				mock.ExpectExec(`DELETE FROM "job_templates"`).WithArgs(3).WillReturnResult(sqlmock.NewResult(0, 1))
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
				sqlmock.NewRows([]string{"id", "username", "is_active", "is_superuser"}).AddRow(callerID, "caller", true, test.superuser))
			if test.mock != nil {
				test.mock(mock)
			}

			router := gin.New()
			group := router.Group("", func(c *gin.Context) {
				c.Set("user_id", uint(callerID))
				c.Set("username", "caller")
			}, middleware.ActiveUserRequired(database))
			AddRoutes(group, database)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, strings.NewReader(test.body)))

			require.Equal(t, test.wantStatus, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), test.wantBody)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func templateRow(userID int, shared bool) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{"id", "name", "description", "job", "user_id", "shared", "created_at", "updated_at"}).
		AddRow(3, "Ping", "", command, userID, shared, now, now)
}

func expectOwner(mock sqlmock.Sqlmock, userID int) {
	mock.ExpectQuery(`SELECT \* FROM "auth_user" WHERE "auth_user"."id" = \$1`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(userID, "owner"))
}
