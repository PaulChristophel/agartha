package saltMinion

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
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

func TestTokensWithoutPillar(t *testing.T) {
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	id := "0b0f5c0e-0a5e-4a4b-9d0e-0c8f1f0d5a11"
	for path, columns := range map[string]string{
		"/minions?load_pillar=true":                        "",
		"/minions?jsonpath_pillar=role":                    "",
		"/minions?jsonpath_pillar_filter=role:web::string": "",
		"/pillar_keys":                                     "",
		"/minions/web1":                                    "grains",
		"/uuid/" + id:                                      "grains",
	} {
		t.Run(path, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}),
				&gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			previous := db.DB
			db.DB = database
			t.Cleanup(func() { db.DB = previous; _ = sqlDB.Close() })
			mock.ExpectQuery(`FROM "api_tokens"`).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "access", "pillar"}).AddRow(4, 7, "read", false))
			mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE "api_tokens"`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			if columns != "" {
				mock.ExpectQuery(`^SELECT ("[a-z_]+"\."(id|minion_id|grains|alter_time)",?)+ FROM`).
					WillReturnRows(sqlmock.NewRows([]string{"id", "minion_id", "grains"}).AddRow(id, "web1", []byte(`{"os":"Debian"}`)))
			}
			router := gin.New()
			api := router.Group("/api/v1/salt_minion", middleware.APITokenAuth(database, func() int { return 0 }))
			api.GET("", GetSaltMinion)
			api.GET("/pillar_keys", middleware.RequirePillar, ListSaltMinionPillarKeys)
			api.GET("/uuid/:uuid", GetSaltMinionUUID)
			api.GET("/:minion_id", GetSaltMinionID)
			request := httptest.NewRequest(http.MethodGet, "/api/v1/salt_minion"+strings.TrimPrefix(path, "/minions"), nil)
			request.Header.Set("Authorization", "Bearer "+middleware.APITokenPrefix+"abc")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if columns == "" {
				require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
				require.Contains(t, response.Body.String(), "can't read pillar")
			} else {
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
				require.Contains(t, response.Body.String(), `"pillar":null`)
				require.Contains(t, response.Body.String(), "Debian")
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestOnlySomeTokensAreKeptFromPillar(t *testing.T) {
	for _, pillar := range []bool{true, false} {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}),
			&gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true})
		require.NoError(t, err)
		mock.ExpectQuery(`FROM "api_tokens"`).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "access", "pillar"}).AddRow(4, 7, "read", pillar))
		mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
		mock.ExpectExec(`UPDATE "api_tokens"`).WillReturnResult(sqlmock.NewResult(0, 1))
		var reads, session bool
		router := gin.New()
		router.GET("/api/v1/salt_minion", middleware.APITokenAuth(database, func() int { return 0 }), func(c *gin.Context) { reads = middleware.ReadsPillar(c) })
		router.GET("/session", func(c *gin.Context) { session = middleware.ReadsPillar(c) })
		request := httptest.NewRequest(http.MethodGet, "/api/v1/salt_minion", nil)
		request.Header.Set("Authorization", "Bearer "+middleware.APITokenPrefix+"abc")
		router.ServeHTTP(httptest.NewRecorder(), request)
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/session", nil))
		require.Equal(t, pillar, reads)
		require.True(t, session)
		require.NoError(t, mock.ExpectationsWereMet())
		_ = sqlDB.Close()
	}
}
