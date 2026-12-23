package tokens

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestCreateWithAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, test := range map[string]struct {
		body    string
		visible int
		status  int
		access  string
		jobs    []uint
		pillar  bool
	}{
		"runs jobs unless told otherwise": {body: `{"name":"CI","days":30}`, status: http.StatusCreated, access: "run", jobs: []uint{}},
		"only reads":                      {body: `{"name":"CI","days":30,"access":"read"}`, status: http.StatusCreated, access: "read", jobs: []uint{}},
		"chosen jobs":                     {body: `{"name":"CI","days":30,"saved_job_ids":[5,3,5]}`, visible: 2, status: http.StatusCreated, access: "run", jobs: []uint{3, 5}},
		"a job of someone else":           {body: `{"name":"CI","days":30,"saved_job_ids":[3,5]}`, visible: 1, status: http.StatusBadRequest},
		"reads with chosen jobs":          {body: `{"name":"CI","days":30,"access":"read","saved_job_ids":[3]}`, status: http.StatusBadRequest},
		"reads pillar too":                {body: `{"name":"CI","days":30,"access":"read","pillar":true}`, status: http.StatusCreated, access: "read", jobs: []uint{}, pillar: true},
		"runs jobs and reads pillar":      {body: `{"name":"CI","days":30,"pillar":true}`, status: http.StatusBadRequest},
		"unknown access":                  {body: `{"name":"CI","days":30,"access":"admin"}`, status: http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true})
			require.NoError(t, err)
			if test.visible > 0 {
				mock.ExpectQuery(`SELECT count\(\*\) FROM "job_templates" WHERE .*id IN \(\$\d,\$\d\)`).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(test.visible))
			}
			if test.status == http.StatusCreated {
				mock.ExpectQuery(`SELECT count\(\*\) FROM "api_tokens"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				mock.ExpectQuery(`INSERT INTO "api_tokens"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7}) }), database,
				func() config.APITokenOptions { return config.APITokenOptions{MaxDays: 365} })
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/tokens", strings.NewReader(test.body)))
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.status == http.StatusCreated {
				var created Created
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
				require.Equal(t, test.access, created.Access)
				require.Equal(t, test.jobs, created.SavedJobIDs)
				require.Equal(t, test.pillar, created.Pillar)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
