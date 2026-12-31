package saltReturn

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// TestReturnsWithPillar checks that all three handlers read what JobReturns leaves, and say so.
func TestReturnsWithPillar(t *testing.T) {
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	permissions := []any{"test.ping"}
	scope := saltaccess.Parse(permissions)
	for _, path := range []string{"/?load_return=true", "/1?load_return=true", "/1/web1?load_return=true"} {
		for hidden, scope := range map[bool]saltaccess.Scope{false: scope, true: scope.RestrictPillar(permissions)} {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			previousDB, previousTable := db.DB, table
			db.DB, table = database, "salt_returns"
			from := `FROM "salt_returns"`
			var output any = `{"a":1}`
			if hidden {
				from, output = `FROM \(SELECT .+ FROM "salt_returns"\) AS stored\) AS salt_returns`, nil
			}
			if path == "/?load_return=true" {
				mock.ExpectQuery(`count\(\*\) ` + from).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			}
			mock.ExpectQuery(from).WillReturnRows(sqlmock.NewRows([]string{"fun", "jid", "id", "success", "return"}).AddRow("pillar.items", "1", "web1", "true", output))

			router := gin.New()
			router.Use(func(c *gin.Context) { saltaccess.Set(c, scope) })
			router.GET("/", GetSaltReturns)
			router.GET("/:jid", GetSaltReturnJID)
			router.GET("/:jid/:id", GetSaltReturnID)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			db.DB, table = previousDB, previousTable
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			if hidden {
				require.Contains(t, response.Body.String(), `"pillar_hidden":true`)
				require.Contains(t, response.Body.String(), `"return":null`)
			} else {
				require.NotContains(t, response.Body.String(), "pillar_hidden")
				require.Contains(t, response.Body.String(), `"return":{"a":1}`)
			}
			require.NoError(t, mock.ExpectationsWereMet())
			_ = sqlDB.Close()
		}
	}
}
