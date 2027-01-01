package saltMinion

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
)

func TestCountTargets(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous; _ = sqlDB.Close() })
	router := gin.New()
	router.Use(func(c *gin.Context) { saltaccess.Set(c, saltaccess.Everything()) })
	router.GET("/", CountTargets)
	get := func(query string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?"+query, nil))
		return response
	}
	count := func(n int) *sqlmock.Rows { return sqlmock.NewRows([]string{"count"}).AddRow(n) }

	mock.ExpectQuery("COUNT").WillReturnRows(count(340))
	mock.ExpectQuery("COUNT.*~").WithArgs("^web.*$").WillReturnRows(count(48))
	require.JSONEq(t, `{"matched":48,"total":340}`, get("tgt=web*&tgt_type=glob").Body.String())

	mock.ExpectQuery("COUNT").WillReturnRows(count(340))
	require.JSONEq(t, `{"matched":null,"total":340}`, get("tgt=web&tgt_type=nodegroup").Body.String())

	require.Equal(t, http.StatusBadRequest, get("").Code)
	require.NoError(t, mock.ExpectationsWereMet())
}
