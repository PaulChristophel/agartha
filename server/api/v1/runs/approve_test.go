package runs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const starter, other = 7, 8

// waitingRun is a rollout of the starter, whose second step waits for an approval.
func waitingRun(byOther bool, schedule any) *sqlmock.Rows {
	steps, _ := json.Marshal([]model.RunStep{{Name: "Canary"}, {Name: "All", Approval: true, ApprovalByOther: byOther}})
	asked, _ := json.Marshal([]model.Asked{{Step: 1, At: time.Now()}})
	return sqlmock.NewRows([]string{"id", "user_id", "schedule_id", "saved_job_id", "name", "state", "steps", "asked", "waiting_since", "deadline"}).
		AddRow(9, starter, schedule, 3, "Update", model.RunRunning, steps, asked, time.Now(), time.Now().Add(time.Hour))
}

func approvals(t *testing.T, user model.AuthUser) (*gin.Engine, sqlmock.Sqlmock) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true})
	require.NoError(t, err)
	router := gin.New()
	service := runs.New(database, config.SaltDBTables{}, config.SaltOptions{}, nil, zap.NewNop(), nil)
	AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", user) }), database, service)
	return router, mock
}

// Everyone here may approve the steps of the rollout, unless a step needs someone else.
func TestWhoMayApprove(t *testing.T) {
	// The query for the run lets the owner of the saved job and team editors through. Both the starter
	// and others can be either of them.
	const reachable = `FROM "job_runs" WHERE \(user_id = \$1 OR saved_job_id IN \(SELECT "id" FROM "job_templates" WHERE \(user_id = \$2 OR id IN \(SELECT object_id FROM team_shares`
	for name, test := range map[string]struct {
		user     model.AuthUser
		byOther  bool
		schedule any
		status   int
	}{
		"starter by default":                 {model.AuthUser{ID: starter}, false, nil, http.StatusNoContent},
		"starter of a schedule by default":   {model.AuthUser{ID: starter}, false, 4, http.StatusNoContent},
		"superuser who started it, default":  {model.AuthUser{ID: starter, IsSuperuser: true}, false, nil, http.StatusNoContent},
		"starter, also as owner or editor":   {model.AuthUser{ID: starter}, true, nil, http.StatusForbidden},
		"superuser who started it":           {model.AuthUser{ID: starter, IsSuperuser: true}, true, nil, http.StatusForbidden},
		"owner of the schedule":              {model.AuthUser{ID: starter}, true, 4, http.StatusForbidden},
		"superuser who owns the schedule":    {model.AuthUser{ID: starter, IsSuperuser: true}, true, 4, http.StatusForbidden},
		"other owner or team editor":         {model.AuthUser{ID: other}, true, nil, http.StatusNoContent},
		"other superuser":                    {model.AuthUser{ID: other, IsSuperuser: true}, true, nil, http.StatusNoContent},
		"other owner or editor of scheduled": {model.AuthUser{ID: other}, true, 4, http.StatusNoContent},
	} {
		t.Run(name, func(t *testing.T) {
			router, mock := approvals(t, test.user)
			query := reachable
			if test.user.IsSuperuser {
				query = `FROM "job_runs" WHERE "job_runs"."id" = \$1`
			}
			mock.ExpectQuery(query).WillReturnRows(waitingRun(test.byOther, test.schedule))
			mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(starter, "ann"))
			mock.ExpectBegin()
			mock.ExpectQuery(`FROM "job_runs" .* FOR UPDATE`).WillReturnRows(waitingRun(test.byOther, test.schedule))
			if test.status == http.StatusNoContent {
				mock.ExpectQuery(`SELECT count\(\*\) FROM "job_runs"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				mock.ExpectExec(`UPDATE "job_runs" SET .*"approvals"`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/runs/9/approve", strings.NewReader(`{"step":1}`)))
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.status == http.StatusForbidden {
				require.Contains(t, response.Body.String(), "needs the approval of someone else")
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestStarterMayStillStop(t *testing.T) {
	router, mock := approvals(t, model.AuthUser{ID: starter})
	mock.ExpectQuery(`FROM "job_runs"`).WillReturnRows(waitingRun(true, nil))
	mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(starter, "ann"))
	mock.ExpectExec(`UPDATE "job_runs"`).WillReturnResult(sqlmock.NewResult(0, 1))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/runs/9/stop", nil))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.JSONEq(t, `{"stopping":true}`, response.Body.String())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestShowsWhoMayApprove(t *testing.T) {
	for name, test := range map[string]struct {
		user                         model.AuthUser
		byOther                      bool
		held                         bool
		listed, manageable, approves bool
	}{
		"starter by default":       {user: model.AuthUser{ID: starter}, listed: true, manageable: true, approves: true},
		"starter":                  {user: model.AuthUser{ID: starter}, byOther: true, manageable: true},
		"superuser who started it": {user: model.AuthUser{ID: starter, IsSuperuser: true}, byOther: true, manageable: true},
		"other superuser":          {user: model.AuthUser{ID: other, IsSuperuser: true}, byOther: true, listed: true, manageable: true, approves: true},
		"other owner or editor":    {user: model.AuthUser{ID: other}, byOther: true, held: true, listed: true, manageable: true, approves: true},
		"other user of the job":    {user: model.AuthUser{ID: other}, byOther: true},
	} {
		t.Run(name, func(t *testing.T) {
			router, mock := approvals(t, test.user)
			ended := time.Now().Add(-time.Minute)
			expect := func() {
				mock.ExpectQuery(`FROM "job_runs"`).WillReturnRows(waitingRun(test.byOther, nil))
				mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(starter, "ann"))
				if test.user.ID != starter && !test.user.IsSuperuser {
					held := sqlmock.NewRows([]string{"id"})
					if test.held {
						held.AddRow(3)
					}
					mock.ExpectQuery(`SELECT "id" FROM "job_templates"`).WillReturnRows(held)
				}
				mock.ExpectQuery(`FROM "job_runs" WHERE parent_id`).WillReturnRows(
					sqlmock.NewRows([]string{"id", "parent_id", "step", "state", "finished_at"}).AddRow(10, 9, 0, model.RunSucceeded, ended))
			}
			get := func(path string, into any) {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), into))
			}
			var run Run
			expect()
			get("/runs/9", &run)
			require.Equal(t, test.manageable, run.Manageable)
			require.False(t, run.Steps[0].Approvable, "needs no approval")
			require.Equal(t, runs.StepApproval, run.Steps[1].State)
			require.Equal(t, test.approves, run.Steps[1].Approvable)

			var waiting []Run
			expect()
			get("/runs?waiting=true", &waiting)
			require.Equal(t, test.listed, len(waiting) == 1)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
