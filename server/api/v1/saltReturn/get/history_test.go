package saltReturn

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func getHistory(scope saltaccess.Scope, query string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { saltaccess.Set(c, scope) })
	router.GET("/history", GetHistory)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/history"+query, nil))
	return response
}

func TestGetHistory(t *testing.T) {
	_, mock := installSaltReturnMockDatabase(t, true)
	from := time.Now().AddDate(0, 0, -6).Format(time.DateOnly)
	before := time.Now().AddDate(0, 0, -13).Format(time.DateOnly)
	mock.ExpectQuery(`MIN\(day\)`).WillReturnRows(sqlmock.NewRows([]string{"day"}).AddRow("2026-01-01"))
	mock.ExpectQuery(`FROM "function_days" WHERE \(starts_with\(fun, \$1\) OR fun = \$2\) AND day >= \$3 GROUP BY`).
		WithArgs("runner.", "state.apply", from).
		WillReturnRows(sqlmock.NewRows([]string{"day", "succeeded", "failed"}).AddRow("2026-12-23", 5, 2))
	mock.ExpectQuery(`FROM function_days WHERE day >= \$5 GROUP BY fun`).WithArgs(from, from, from, from, before).
		WillReturnRows(sqlmock.NewRows([]string{"fun", "succeeded", "failed", "succeeded_before", "failed_before"}).AddRow("state.apply", 5, 2, 7, 1))

	response := getHistory(saltaccess.Everything(), "?days=7&fun=runner.*&fun=state.apply")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"since":"2026-01-01","days":[{"day":"2026-12-23","succeeded":5,"failed":2}],
		"functions":[{"fun":"state.apply","succeeded":5,"failed":2,"succeeded_before":7,"failed_before":1}]}`, response.Body.String())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetHistoryNeedsAccessToAllJobs(t *testing.T) {
	_, mock := installSaltReturnMockDatabase(t, true)
	response := getHistory(saltaccess.Scope{AllMinions: true}, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"since":null,"days":[],"functions":[]}`, response.Body.String())
	require.Equal(t, http.StatusBadRequest, getHistory(saltaccess.Everything(), "?days=0").Code)
	require.NoError(t, mock.ExpectationsWereMet())
}
