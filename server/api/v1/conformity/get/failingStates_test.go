package conformity

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestFailingStates(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	// Callers only get the minions that they can read.
	mock.ExpectQuery(`FROM vw_salt_highstates AS highstate .*highstate.id .*GROUP BY state, state_id, sls ORDER BY minions DESC.* LIMIT`).
		WillReturnRows(sqlmock.NewRows([]string{"state", "state_id", "sls", "minions", "examples"}).
			AddRow("pkg.installed", "nginx", "web", 7, []byte(`["web1","web2"]`)))
	found, err := failingStates(database, saltaccess.Parse([]any{map[string]any{"web*": []any{"test.*"}}}), 20)
	require.NoError(t, err)
	require.Equal(t, []FailingState{{State: "pkg.installed", StateID: "nginx", SLS: "web", Minions: 7, Examples: []string{"web1", "web2"}}}, found)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestFailingStateMinions(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	before := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = before })
	mock.ExpectQuery(`highstate.id .*WHERE state = .* AND state_id = .* AND sls = .* ORDER BY minion`).
		WillReturnRows(sqlmock.NewRows([]string{"minion"}).AddRow("web1").AddRow("web2"))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/minions", GetFailingStateMinions)
	get := func(query string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/minions"+query, nil))
		return response
	}
	require.Equal(t, http.StatusBadRequest, get("?state=pkg.installed").Code)
	response := get("?state=pkg.installed&state_id=nginx&sls=web")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.JSONEq(t, `["web1","web2"]`, response.Body.String())
	require.NoError(t, mock.ExpectationsWereMet())
}
