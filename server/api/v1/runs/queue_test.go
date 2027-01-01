package runs

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func mocked(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	return database, mock
}

func TestRefusedRequests(t *testing.T) {
	busy := fmt.Errorf("store the run: %w", runs.ErrBusy)
	for name, test := range map[string]struct {
		request *runs.Request
		err     error
		// known tells that the same request started a run before.
		known  bool
		status int
	}{
		"busy":                        {nil, busy, false, http.StatusConflict},
		"busy with something else":    {&runs.Request{Key: "a", Hash: "x"}, busy, false, http.StatusConflict},
		"busy with this very request": {&runs.Request{Key: "a", Hash: "x"}, busy, true, http.StatusOK},
		"the same request was faster": {&runs.Request{Key: "a", Hash: "x"}, runs.ErrRepeated, true, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			database, mock := mocked(t)
			if test.request != nil {
				rows := sqlmock.NewRows([]string{"id", "user_id", "state", "request_hash"})
				if test.known {
					rows.AddRow(9, 7, model.RunQueued, "x")
				}
				mock.ExpectQuery(`FROM "job_runs"`).WillReturnRows(rows)
				if test.known {
					mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
				}
			}
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodPost, "/runs", nil)
			handler{database: database}.refuse(c, model.AuthUser{ID: 7}, test.request, test.err)
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.known {
				require.Contains(t, response.Body.String(), `"state":"queued"`)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestStopRun(t *testing.T) {
	for name, test := range map[string]struct {
		state  string
		status int
	}{
		"queued":          {model.RunQueued, http.StatusOK},
		"already started": {model.RunRunning, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			database, mock := mocked(t)
			mock.ExpectQuery(`FROM "job_runs"`).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "state"}).AddRow(9, 7, "Ping", test.state))
			mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
			if test.state == model.RunQueued {
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "job_runs"`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			service := runs.New(database, config.SaltDBTables{}, config.SaltOptions{}, notify.New(config.NotificationOptions{}), zap.NewNop(), nil)
			router := gin.New()
			router.Use(func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7, Username: "alice"}) })
			AddRoutes(router.Group("/"), database, service)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/runs/9/stop", nil))
			require.Equal(t, test.status, response.Code, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
