package v1_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	conformity "github.com/PaulChristophel/agartha/server/api/v1/conformity/get"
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

// A broken database must not look like an empty list.
func TestListsReportDatabaseErrors(t *testing.T) {
	saltReturn.SetOptions(config.SaltDBTables{SaltReturns: "salt_returns", UseJSONB: true})
	saltCache.SetOptions(config.SaltDBTables{SaltCache: "salt_cache", UseJSONB: true})
	saltKeys.SetOptions(config.SaltDBTables{SaltKeys: "salt_keys", UseJSONB: true})
	for name, handler := range map[string]gin.HandlerFunc{
		"conformities":     conformity.GetConformities,
		"high states":      highState.GetHighStates,
		"return functions": saltReturn.ListSaltReturnFuns,
		"cache":            saltCache.GetSaltCache,
		"cache data keys":  saltCache.ListSaltCacheDataKeys,
		"grains keys":      saltMinion.ListSaltMinionGrainsKeys,
		"pillar keys":      saltMinion.ListSaltMinionPillarKeys,
		"minions":          saltMinion.GetSaltMinion,
		"keys":             saltKeys.GetSaltKeys,
	} {
		for _, failing := range []string{"count", "rows"} {
			t.Run(name+" "+failing, func(t *testing.T) {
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

				one := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"count"}).AddRow(1) }
				if name == "keys" {
					mock.ExpectQuery(`information_schema`).WillReturnRows(one())
				}
				if failing == "rows" {
					mock.ExpectQuery(`(?i)SELECT count`).WillReturnRows(one())
				}
				mock.ExpectQuery(`(?i)SELECT`).WillReturnError(errors.New("connection lost"))

				router := gin.New()
				router.GET("/", handler)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
				require.Equal(t, http.StatusInternalServerError, response.Code, response.Body.String())
				require.NotContains(t, response.Body.String(), "connection lost")
				require.NoError(t, mock.ExpectationsWereMet())
			})
		}
	}
}
