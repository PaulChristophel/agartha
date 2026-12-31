package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type finder map[string][]string

func (f finder) Problems(_ context.Context, kind string) ([]string, bool, error) {
	return f[kind], true, nil
}

func TestMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	token := strings.Repeat("t", 32)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(20)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	get := func(configured, header string) *httptest.ResponseRecorder {
		router := gin.New()
		AddRoute(router.Group("/"), database, finder{"quiet": {"a", "b"}, "key": {"c"}}, configured, zap.NewNop())
		request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		if header != "" {
			request.Header.Set("Authorization", header)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	require.Equal(t, http.StatusNotFound, get("", "Bearer ").Code)
	for _, header := range []string{"", "Bearer ", "Bearer x", token, "Basic " + token} {
		require.Equal(t, http.StatusUnauthorized, get(token, header).Code, header)
	}
	mock.ExpectQuery(`FROM "mat_conformity" GROUP BY "status"`).WillReturnRows(sqlmock.NewRows([]string{"status", "minions", "refreshed_at"}).
		AddRow("conforming", 10, time.Unix(1700000000, 0)))
	mock.ExpectQuery(`FROM "function_days" WHERE day = \$1`).WillReturnRows(sqlmock.NewRows([]string{"fun", "succeeded", "failed"}).AddRow(`a"b\`, 5, 1))
	mock.ExpectQuery(`FROM "job_runs" WHERE state IN .* GROUP BY "state"`).WillReturnRows(sqlmock.NewRows([]string{"state", "runs"}).AddRow("running", 3))
	response := get(token, "Bearer "+token)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	for _, line := range []string{
		`agartha_minions{status="conforming"} 10`, `agartha_minions{status="no_highstate"} 0`,
		"agartha_conformity_refreshed_timestamp_seconds 1700000000", "agartha_quiet_minions 2", "agartha_waiting_keys 1",
		"agartha_unusually_failing_functions 0", `agartha_function_returns_today{function="a\"b\\",result="failed"} 1`,
		`agartha_runs{state="queued"} 0`, `agartha_runs{state="starting"} 0`, `agartha_runs{state="running"} 3`,
		`agartha_database_connections{state="in_use"} 0`, "agartha_database_connections_limit 20",
		"agartha_database_connection_waits_total 0", "agartha_database_connection_wait_seconds_total 0.000",
	} {
		require.Contains(t, response.Body.String(), "\n"+line+"\n")
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestKeepsAnswers(t *testing.T) {
	c := &collector{text: []byte("x"), at: time.Unix(100, 0)}
	text, err := c.collect(t.Context(), time.Unix(110, 0))
	require.NoError(t, err)
	require.Equal(t, "x", string(text))
}
