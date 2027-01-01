package jobs

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func serveCounts(t *testing.T, scope saltaccess.Scope, jids string, expect func(sqlmock.Sqlmock)) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	expect(mock)
	router := gin.New()
	router.Use(func(c *gin.Context) { saltaccess.Set(c, scope) })
	AddRoutes(router.Group(""), database, config.SaltDBTables{JIDs: "jids", SaltReturns: "salt_returns", SaltEvents: "salt_events", UseJSONB: true})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/jobs/counts?jid="+jids, nil))
	require.NoError(t, mock.ExpectationsWereMet())
	return response
}

func TestCounts(t *testing.T) {
	response := serveCounts(t, saltaccess.Everything(), "1,2,3,4", func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery(`SELECT jid, .* FROM "jids" WHERE jid IN`).WithArgs("1", "2", "3", "4").
			WillReturnRows(sqlmock.NewRows([]string{"jid", "load"}).
				AddRow("1", `{"Minions":["a","b","c","d"]}`).AddRow("2", `{}`).AddRow("3", `{}`))
		mock.ExpectQuery(`SELECT tag, .* FROM "salt_events" WHERE tag IN`).WithArgs("salt/job/2/new", "salt/job/3/new").
			WillReturnRows(sqlmock.NewRows([]string{"tag", "data"}).AddRow("salt/job/2/new", `{"minions":["a","b"]}`))
		mock.ExpectQuery(`FROM "salt_returns" WHERE jid IN .* GROUP BY "jid"`).
			WillReturnRows(sqlmock.NewRows([]string{"jid", "successful", "returned"}).
				AddRow("1", 1, 3).AddRow("3", 1, 1).AddRow("4", 1, 1))
	})
	require.Equal(t, 200, response.Code, response.Body.String())
	require.JSONEq(t, `{
		"1":{"successful":1,"failed":2,"pending":1},
		"2":{"successful":0,"failed":0,"pending":2},
		"3":{"successful":1,"failed":0,"pending":null}
	}`, response.Body.String())
}

func TestCountsOfUnknownJobs(t *testing.T) {
	response := serveCounts(t, saltaccess.Scope{}, "1", func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery(`FROM "jids" WHERE .*jid IN`).WillReturnRows(sqlmock.NewRows([]string{"jid", "load"}))
	})
	require.Equal(t, 200, response.Code)
	require.JSONEq(t, `{}`, response.Body.String())
}

func TestCountsLimitsJobs(t *testing.T) {
	for _, jids := range []string{"", strings.Repeat("1,", maxCounted+1)} {
		require.Equal(t, 400, serveCounts(t, saltaccess.Everything(), jids, func(sqlmock.Sqlmock) {}).Code)
	}
}
