package saltMinion

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestGetSaltMinionLimitsDetailedPages(t *testing.T) {
	for query, limit := range map[string]int{
		"load_pillar=true&per_page=5":  5,
		"load_pillar=true&per_page=50": 10,
		"load_grains=true&per_page=5":  5,
		"load_grains=true&per_page=50": 10,
		"per_page=50":                  50,
	} {
		t.Run(query, func(t *testing.T) {
			_, err := logger.InitLogger(gin.TestMode)
			require.NoError(t, err)
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}),
				&gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			previous := db.DB
			db.DB = database
			t.Cleanup(func() { db.DB = previous; _ = sqlDB.Close() })
			mock.ExpectQuery(`(?i)SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			mock.ExpectQuery(`LIMIT \$1`).WithArgs(limit).WillReturnRows(sqlmock.NewRows([]string{"id"}))

			router := gin.New()
			router.GET("/", GetSaltMinion)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?"+query, nil))
			require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
