package conformity

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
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

func TestGetConformitiesOrder(t *testing.T) {
	for orderBy, want := range map[string]string{
		"":                            "ORDER BY id asc LIMIT",
		"false_count desc":            "ORDER BY false_count desc, id asc LIMIT",
		"alter_time desc":             "ORDER BY alter_time desc NULLS LAST, id asc LIMIT",
		"status asc,false_count desc": "ORDER BY array_position(ARRAY['failed_to_run','non_conforming','no_highstate','conforming'], status) asc, false_count desc, id asc LIMIT",
	} {
		t.Run(orderBy, func(t *testing.T) {
			_, err := logger.InitLogger(gin.TestMode)
			require.NoError(t, err)
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			previous := db.DB
			db.DB = database
			t.Cleanup(func() { db.DB = previous; _ = sqlDB.Close() })

			mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			mock.ExpectQuery(regexp.QuoteMeta(want)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("web1"))

			router := gin.New()
			router.GET("/conformity", GetConformities)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/conformity?order_by="+url.QueryEscape(orderBy), nil))
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
