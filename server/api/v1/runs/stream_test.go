package runs

import (
	"errors"
	"io"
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

func TestStreamRun(t *testing.T) {
	gin.SetMode(gin.TestMode)
	before := lookAgain
	lookAgain = 100 * time.Millisecond
	t.Cleanup(func() { lookAgain = before })
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	load := func(state string, finished any) {
		mock.ExpectQuery(`SELECT \* FROM "job_runs"`).WillReturnRows(
			sqlmock.NewRows([]string{"id", "user_id", "state", "finished_at"}).AddRow(9, 7, state, finished))
		mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	}
	// It is sent only when it changed. The timeouts are shorter than the run.
	for range 5 {
		load("running", nil)
	}
	// A failed read doesn't end it.
	mock.ExpectQuery(`SELECT \* FROM "job_runs"`).WillReturnError(errors.New("the database is briefly unavailable"))
	load("succeeded", time.Now())
	router := gin.New()
	AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7}) }), database,
		runs.New(database, config.SaltDBTables{}, config.SaltOptions{}, nil, zap.NewNop(), nil))
	server := httptest.NewUnstartedServer(router)
	server.Config.ReadTimeout, server.Config.WriteTimeout = 200*time.Millisecond, 200*time.Millisecond
	server.Start()
	defer server.Close()
	response, err := http.Get(server.URL + "/runs/9/stream")
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, "text/event-stream", response.Header.Get("Content-Type"))
	require.Equal(t, 2, strings.Count(string(body), "event: run\ndata: {"), string(body))
	require.Contains(t, string(body), `"state":"running"`)
	require.Contains(t, string(body), `"state":"succeeded"`)
	require.NoError(t, mock.ExpectationsWereMet())
}
