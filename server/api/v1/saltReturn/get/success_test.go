package saltReturn

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSuccessFilterKnowsRunners(t *testing.T) {
	for value, where := range map[string]string{
		"true":  model.Succeeded,
		"false": "success = 'false' AND NOT " + model.Succeeded,
	} {
		t.Run(value, func(t *testing.T) {
			_, mock := installSaltReturnMockDatabase(t, true)
			mock.ExpectQuery(`SELECT count\(\*\) FROM "salt_returns" WHERE .*` + regexp.QuoteMeta(where)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			mock.ExpectQuery(regexp.QuoteMeta(where)).WillReturnRows(sqlmock.NewRows([]string{"fun", "jid", "id", "success"}).AddRow("runner.x", "1", "master", value))
			gin.SetMode(gin.TestMode)
			router := gin.New()
			router.Use(func(c *gin.Context) { saltaccess.Set(c, saltaccess.Everything()) })
			router.GET("/returns", GetSaltReturns)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/returns?success="+value, nil))
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), `"success":`+value)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
