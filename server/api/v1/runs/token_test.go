package runs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// A token with chosen saved jobs only lists and starts those.
func TestTokenWithChosenJobs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true})
	require.NoError(t, err)
	signIn := func() {
		mock.ExpectQuery(`FROM "api_tokens"`).WillReturnRows(
			sqlmock.NewRows([]string{"id", "user_id", "name", "access", "saved_job_ids"}).AddRow(4, 7, "CI", "run", []byte("[3]")))
		mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(7, "alice"))
		mock.ExpectExec(`UPDATE "api_tokens"`).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	router := gin.New()
	AddRoutes(router.Group("/api/v1", middleware.APITokenAuth(database, func() int { return 0 }), func(c *gin.Context) {
		c.Set("auth_user", model.AuthUser{ID: 7})
	}), database, nil)
	send := func(method, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "/api/v1/runs", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer agt_abc")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}

	signIn()
	mock.ExpectQuery(`FROM "job_runs" WHERE \(saved_job_id IN \(\$1\) OR parent_id IN .*\) AND parent_id IS NULL AND user_id = \$3`).
		WithArgs(3, 3, 7, maxListed).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	require.Equal(t, http.StatusOK, send(http.MethodGet, "").Code)

	for _, body := range []string{`{"saved_job_id":4}`, `{"name":"x","playbook":{"playbook_id":1}}`, `{}`} {
		signIn()
		require.Equal(t, http.StatusForbidden, send(http.MethodPost, body).Code, body)
	}
	// The chosen one gets past the limit.
	signIn()
	mock.ExpectQuery(`FROM "job_templates"`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	require.Equal(t, http.StatusNotFound, send(http.MethodPost, `{"saved_job_id":3}`).Code)
	require.NoError(t, mock.ExpectationsWereMet())
}
