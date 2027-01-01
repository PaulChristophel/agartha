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

func TestRepeatedRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Of {"saved_job_id":3,"answers":{"a":1,"b":2},"name":"","playbook":null}.
	const hash = "b9ad2727d88aeab47f840214f53e8f00518356d1bdc7856eb0571f06a91d7bf9"
	for name, test := range map[string]struct {
		key, body, stored string
		status            int
	}{
		"same request":          {"k1", `{"answers":{"b":2,"a":1},"saved_job_id":3}`, hash, http.StatusOK},
		"different request":     {"k1", `{"saved_job_id":4}`, hash, http.StatusUnprocessableEntity},
		"key that is too long":  {strings.Repeat("k", 256), `{"saved_job_id":3}`, "", http.StatusBadRequest},
		"new key goes on":       {"k2", `{"saved_job_id":3}`, "", http.StatusNotFound},
		"without a key goes on": {"", `{"saved_job_id":3}`, "", http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true})
			require.NoError(t, err)
			mock.ExpectQuery(`FROM "api_tokens"`).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "access"}).AddRow(4, 7, "CI", "run"))
			mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(7, "alice"))
			mock.ExpectExec(`UPDATE "api_tokens"`).WillReturnResult(sqlmock.NewResult(0, 1))
			if test.key != "" && test.status != http.StatusBadRequest {
				rows := sqlmock.NewRows([]string{"id", "user_id", "state", "request_hash"})
				if test.stored != "" {
					rows.AddRow(9, 7, "running", test.stored)
				}
				mock.ExpectQuery(`FROM "job_runs" WHERE user_id = \$1 AND request_key = \$2`).WithArgs(7, test.key, 1).WillReturnRows(rows)
				if test.stored != "" {
					mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
				}
			}
			if test.status == http.StatusNotFound {
				mock.ExpectQuery(`FROM "job_templates"`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			}
			router := gin.New()
			AddRoutes(router.Group("/api/v1", middleware.APITokenAuth(database, func() int { return 0 }), func(c *gin.Context) {
				c.Set("auth_user", model.AuthUser{ID: 7})
			}), database, nil)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader(test.body))
			request.Header.Set("Authorization", "Bearer agt_abc")
			request.Header.Set("Idempotency-Key", test.key)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.status == http.StatusOK {
				require.Contains(t, response.Body.String(), `"id":9`)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
