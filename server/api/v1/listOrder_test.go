package v1_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	highState "github.com/PaulChristophel/agartha/server/api/v1/highState/get"
	saltCache "github.com/PaulChristophel/agartha/server/api/v1/saltCache/get"
	saltKeys "github.com/PaulChristophel/agartha/server/api/v1/saltKeys/get"
	saltMinion "github.com/PaulChristophel/agartha/server/api/v1/saltMinion/get"
	saltReturn "github.com/PaulChristophel/agartha/server/api/v1/saltReturn/get"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Without a complete order, rows can repeat or go missing between pages.
func TestListsHaveACompleteOrder(t *testing.T) {
	tables := config.SaltDBTables{SaltReturns: "salt_returns", SaltCache: "salt_cache", SaltKeys: "salt_keys", UseJSONB: true}
	saltReturn.SetOptions(tables)
	saltCache.SetOptions(tables)
	saltKeys.SetOptions(tables)

	for _, tt := range []struct {
		name    string
		handler gin.HandlerFunc
		orderBy string
		want    string
	}{
		{"cache", saltCache.GetSaltCache, "", "bank, psql_key"},
		{"sorted cache", saltCache.GetSaltCache, "alter_time", "alter_time asc, bank, psql_key"},
		{"cache data keys", saltCache.ListSaltCacheDataKeys, "", "path"},
		{"keys", saltKeys.GetSaltKeys, "", "bank,psql_key"},
		{"sorted keys", saltKeys.GetSaltKeys, "alter_time", "alter_time asc, bank, psql_key"},
		{"highstates", highState.GetHighStates, "", "id"},
		{"sorted highstates", highState.GetHighStates, "fun", "fun asc, id"},
		{"return functions", saltReturn.ListSaltReturnFuns, "", "fun"},
		{"grains keys", saltMinion.ListSaltMinionGrainsKeys, "", "path"},
		{"pillar keys", saltMinion.ListSaltMinionPillarKeys, "", "path"},
	} {
		t.Run(tt.name, func(t *testing.T) {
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

			count := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"count"}).AddRow(1) }
			if tt.name == "keys" || tt.name == "sorted keys" {
				mock.ExpectQuery(`information_schema`).WillReturnRows(count())
			}
			mock.ExpectQuery(`(?i)SELECT count`).WillReturnRows(count())
			mock.ExpectQuery(regexp.QuoteMeta("ORDER BY " + tt.want + " LIMIT")).
				WillReturnRows(sqlmock.NewRows([]string{"id"}))

			router := gin.New()
			router.GET("/", tt.handler)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?order_by="+tt.orderBy, nil))
			require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
