package conformity

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"
	"time"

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
			mock := installMockDatabase(t)
			mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			mock.ExpectQuery(regexp.QuoteMeta(want)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("web1"))

			response := serve("/conformity?order_by=" + url.QueryEscape(orderBy))
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestGetConformitiesRejectsInvalidFilters(t *testing.T) {
	for _, name := range []string{"status", "changed", "stale"} {
		t.Run(name, func(t *testing.T) {
			installMockDatabase(t)
			response := serve("/conformity?" + name + "=maybe")
			require.Equal(t, http.StatusBadRequest, response.Code)
			require.JSONEq(t, `{"code":400,"message":"invalid `+name+` parameter"}`, response.Body.String())
		})
	}
}

func TestGetSummary(t *testing.T) {
	mock := installMockDatabase(t)
	refreshed := time.Date(2026, time.July, 4, 1, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("INTERVAL '7 days'")).WillReturnRows(
		sqlmock.NewRows([]string{"total", "conforming", "failed_to_run", "stale", "refreshed_at"}).AddRow(3, 2, 1, 1, refreshed))
	response := serve("/conformity/summary")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"total":3,"conforming":2,"non_conforming":0,"failed_to_run":1,"no_highstate":0,
		"changed":0,"stale":1,"stale_days":7,"refreshed_at":"2026-07-04T01:00:00Z"}`, response.Body.String())
	require.NoError(t, mock.ExpectationsWereMet())
}

func installMockDatabase(t *testing.T) sqlmock.Sqlmock {
	t.Helper()
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous; _ = sqlDB.Close() })
	return mock
}

func serve(target string) *httptest.ResponseRecorder {
	router := gin.New()
	router.GET("/conformity", GetConformities)
	router.GET("/conformity/summary", GetSummary)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	return response
}
