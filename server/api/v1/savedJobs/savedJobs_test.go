package savedJobs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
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
	find := `SELECT \* FROM "job_templates" WHERE \(+user_id = \$1 OR shared OR id IN .*\) AND "job_templates"."id" = \$5`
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
				mock.ExpectQuery(`SELECT \* FROM "job_templates" WHERE \(+user_id = \$1 OR shared OR id IN .*\) ORDER BY lower\(name\), id`).
					WithArgs(callerID, model.SharedJob, callerID, callerID).WillReturnRows(templateRow(otherID, true))
				expectOwner(mock, otherID)
				expectShares(mock, "")
			},
			wantStatus: http.StatusOK, wantBody: `"teams":[],"owner":"owner","editable":false`,
		},
		{
			name: "creates a job", method: http.MethodPost, path: "/saved_jobs",
			body: `{"name":" Ping ","command":` + command + `}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery(`INSERT INTO "job_templates"`).
					WithArgs("Ping", "", sqlmock.AnyArg(), nil, nil, sqlmock.AnyArg(), "never", nil, "allow", callerID, false, nil).
					WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(3, time.Now(), time.Now()))
				mock.ExpectExec(`DELETE FROM "team_shares"`).WithArgs(model.SharedJob, 3).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
				expectShares(mock, "")
			},
			wantStatus: http.StatusCreated, wantBody: `"args":[],"kwargs":{}`,
		},
		{
			name: "saves a playbook without the command", method: http.MethodPost, path: "/saved_jobs",
			body: `{"name":"Site","command":` + command + `,"playbook":{"playbook_id":12,"version":3,"place":"minions","tgt":"*","tgtType":"glob"}}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery(`INSERT INTO "job_templates"`).
					WithArgs("Site", "", sqlmock.AnyArg(), sqlmock.AnyArg(), nil, sqlmock.AnyArg(), "never", nil, "allow", callerID, false, nil).
					WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(4, time.Now(), time.Now()))
				mock.ExpectExec(`DELETE FROM "team_shares"`).WithArgs(model.SharedJob, 4).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
				expectShares(mock, "")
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
				mock.ExpectQuery(find).WithArgs(callerID, model.SharedJob, callerID, callerID, 3, 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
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
			name: "saves who hears about the runs, and that they wait for each other", method: http.MethodPost, path: "/saved_jobs",
			body: `{"name":"Ping","command":` + command + `,"notify":"failure","channels":["ops"],"overlap":"queue"}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery(`INSERT INTO "job_templates"`).
					WithArgs("Ping", "", sqlmock.AnyArg(), nil, nil, sqlmock.AnyArg(), "failure", `["ops"]`, "queue", callerID, false, nil).
					WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(3, time.Now(), time.Now()))
				mock.ExpectExec(`DELETE FROM "team_shares"`).WithArgs(model.SharedJob, 3).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
				expectShares(mock, "")
			},
			wantStatus: http.StatusCreated, wantBody: `"notify":"failure","channels":["ops"],"overlap":"queue"`,
		},
		{
			name: "checks what happens to overlapping runs", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":"Ping","command":` + command + `,"overlap":"skip"}`,
			wantStatus: http.StatusBadRequest, wantBody: "Overlap must be allow, refuse or queue.",
		},
		{
			name: "refuses an unknown channel", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":"Ping","command":` + command + `,"notify":"always","channels":["gone"]}`,
			wantStatus: http.StatusBadRequest, wantBody: "The notification channel is not known.",
		},
		{
			name: "requires a channel", method: http.MethodPost, path: "/saved_jobs",
			body:       `{"name":"Ping","command":` + command + `,"notify":"always"}`,
			wantStatus: http.StatusBadRequest, wantBody: "Choose where to send notifications.",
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
			name: "gets a job of someone else without editing it", method: http.MethodGet, path: "/saved_jobs/3",
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, model.SharedJob, callerID, callerID, 3, 1).WillReturnRows(templateRow(8, true))
				expectOwner(mock, 8)
				expectShares(mock, "")
			},
			wantStatus: http.StatusOK, wantBody: `"name":"Ping"`,
		},
		{
			name: "gets no hidden job", method: http.MethodGet, path: "/saved_jobs/3",
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, model.SharedJob, callerID, callerID, 3, 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "hides jobs that the caller can't see", method: http.MethodDelete, path: "/saved_jobs/3",
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, model.SharedJob, callerID, callerID, 3, 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "keeps shared jobs of others read-only", method: http.MethodPut, path: "/saved_jobs/3",
			body: `{"name":"Ping","command":` + command + `}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, model.SharedJob, callerID, callerID, 3, 1).WillReturnRows(templateRow(otherID, true))
				expectOwner(mock, otherID)
				expectShares(mock, "")
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name: "marks jobs that a team changed", method: http.MethodPut, path: "/saved_jobs/3",
			body: `{"name":"Ping","command":{"client":"local","tgt":"web*","tgtType":"glob","fun":"cmd.run"}}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WillReturnRows(templateRow(otherID, false))
				expectOwner(mock, otherID)
				expectShares(mock, model.RoleEdit)
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "job_templates" SET .*"edited_by_id"=\$11`).
					WithArgs("Ping", "", sqlmock.AnyArg(), nil, nil, sqlmock.AnyArg(), "failure", `["ops","gone"]`, "allow", false, callerID, sqlmock.AnyArg(), 3).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
				expectShares(mock, model.RoleEdit)
			},
			wantStatus: http.StatusOK, wantBody: `"editable":true,"manageable":false,"edited_by":"caller"`,
		},
		{
			name: "lets a team rename a job", method: http.MethodPut, path: "/saved_jobs/3",
			// Changing who hears about it changes nothing about what runs.
			body: `{"name":"New","command":` + command + `,"notify":"always","channels":["ops","gone"]}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WillReturnRows(templateRow(otherID, false))
				expectOwner(mock, otherID)
				expectShares(mock, model.RoleEdit)
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "job_templates"`).
					WithArgs("New", "", sqlmock.AnyArg(), nil, nil, sqlmock.AnyArg(), "always", `["ops","gone"]`, "allow", false, nil, sqlmock.AnyArg(), 3).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
				expectShares(mock, model.RoleEdit)
			},
			wantStatus: http.StatusOK, wantBody: `"edited_by":""`,
		},
		{
			name: "keeps a team from sharing with everyone", method: http.MethodPut, path: "/saved_jobs/3",
			body: `{"name":"Ping","shared":true,"command":` + command + `}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WillReturnRows(templateRow(otherID, false))
				expectOwner(mock, otherID)
				expectShares(mock, model.RoleEdit)
			},
			wantStatus: http.StatusForbidden, wantBody: "Only the owner can change with whom",
		},
		{
			name: "keeps a team from adding credentials it can't use", method: http.MethodPut, path: "/saved_jobs/3",
			body: `{"name":"Site","playbook":{"playbook_id":12,"version":3,"place":"minions","tgt":"web*","tgtType":"glob","credentials":[5]}}`,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WillReturnRows(templateRow(otherID, false))
				expectOwner(mock, otherID)
				expectShares(mock, model.RoleEdit)
				mock.ExpectQuery(`FROM "credentials"`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			},
			wantStatus: http.StatusBadRequest, wantBody: "Credentials: ",
		},
		{
			name: "keeps a team from deleting", method: http.MethodDelete, path: "/saved_jobs/3",
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WillReturnRows(templateRow(otherID, false))
				expectOwner(mock, otherID)
				expectShares(mock, model.RoleEdit)
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name: "lets superusers delete shared jobs", method: http.MethodDelete, path: "/saved_jobs/3", superuser: true,
			mock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(find).WithArgs(callerID, model.SharedJob, callerID, callerID, 3, 1).WillReturnRows(templateRow(otherID, true))
				expectOwner(mock, otherID)
				expectShares(mock, "")
				mock.ExpectBegin()
				mock.ExpectExec(`DELETE FROM "team_shares"`).WithArgs(model.SharedJob, 3).WillReturnResult(sqlmock.NewResult(0, 0))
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
			AddRoutes(group, database, notify.New(config.NotificationOptions{Channels: []config.NotificationChannel{{Name: "ops", Type: config.ChannelWebhook}}}))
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
	return sqlmock.NewRows([]string{"id", "name", "description", "job", "notify", "channels", "user_id", "shared", "created_at", "updated_at"}).
		AddRow(3, "Ping", "", command, "failure", `["ops","gone"]`, userID, shared, now, now)
}

func expectOwner(mock sqlmock.Sqlmock, userID int) {
	mock.ExpectQuery(`SELECT \* FROM "auth_user" WHERE "auth_user"."id" = \$1`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(userID, "owner"))
}

// expectShares expects a look at the teams of a job. With a role, the caller is in one that has it.
func expectShares(mock sqlmock.Sqlmock, role string) {
	rows := sqlmock.NewRows([]string{"object_id", "team_id", "team", "role", "mine"})
	if role != "" {
		rows.AddRow(3, 4, "Web team", role, true)
	}
	mock.ExpectQuery(`FROM team_shares s JOIN teams`).WillReturnRows(rows)
}
