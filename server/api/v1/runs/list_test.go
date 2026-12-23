package runs

import (
	"database/sql/driver"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestListOlderRuns(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, test := range map[string]struct {
		query, where string
		args         []driver.Value
		status       int
	}{
		"latest":  {"", "parent_id IS NULL AND user_id = $1", []driver.Value{7, maxListed}, http.StatusOK},
		"older":   {"?before=51", "id < $1 AND parent_id IS NULL AND user_id = $2", []driver.Value{51, 7, maxListed}, http.StatusOK},
		"invalid": {"?before=x", "", nil, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			if test.where != "" {
				expected := mock.ExpectQuery(regexp.QuoteMeta("WHERE "+test.where) + ` ORDER BY id DESC LIMIT`)
				expected.WithArgs(test.args...)
				expected.WillReturnRows(sqlmock.NewRows([]string{"id"}))
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7}) }), database, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/runs"+test.query, nil))
			require.Equal(t, test.status, response.Code, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
