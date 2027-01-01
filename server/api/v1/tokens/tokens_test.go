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

func TestCreateForActions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const service = `{"name":"Cleanup","days":30,"access":"actions","actions":["cache.delete","key.delete","key.delete"],"user_id":9}`
	for name, test := range map[string]struct {
		body            string
		superuser       bool
		found, signedIn int
		status          int
		owner           string
	}{
		"for a service account":      {body: service, superuser: true, found: 1, signedIn: 1, status: http.StatusCreated, owner: "cloud"},
		"for yourself":               {body: `{"name":"x","days":30,"access":"actions","actions":["key.delete","cache.delete"]}`, status: http.StatusCreated, owner: "ann"},
		"for others as a user":       {body: service, status: http.StatusForbidden},
		"not a service account":      {body: service, superuser: true, status: http.StatusBadRequest},
		"never signed in":            {body: service, superuser: true, found: 1, status: http.StatusBadRequest},
		"runs any job as another":    {body: `{"name":"x","days":30,"user_id":9}`, superuser: true, status: http.StatusBadRequest},
		"reads as someone else":      {body: `{"name":"x","days":30,"access":"read","user_id":9}`, superuser: true, status: http.StatusBadRequest},
		"without actions":            {body: `{"name":"x","days":30,"access":"actions"}`, status: http.StatusBadRequest},
		"unknown action":             {body: `{"name":"x","days":30,"access":"actions","actions":["cache.write"]}`, status: http.StatusBadRequest},
		"actions for reading":        {body: `{"name":"x","days":30,"access":"read","actions":["key.list"]}`, status: http.StatusBadRequest},
		"actions with chosen jobs":   {body: `{"name":"x","days":30,"access":"actions","actions":["key.list"],"saved_job_ids":[3]}`, status: http.StatusBadRequest},
		"actions with pillar option": {body: `{"name":"x","days":30,"access":"actions","actions":["key.list"],"pillar":true}`, status: http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), SkipDefaultTransaction: true})
			require.NoError(t, err)
			if test.superuser && strings.Contains(test.body, "actions") {
				accounts := sqlmock.NewRows([]string{"id", "username"})
				if test.found > 0 {
					accounts.AddRow(9, "cloud")
				}
				mock.ExpectQuery(`FROM "auth_user" WHERE \(two_factor_exempt AND is_active AND NOT is_superuser AND NOT is_staff\)`).WillReturnRows(accounts)
				if test.found > 0 {
					mock.ExpectQuery(`SELECT count\(\*\) FROM "user_settings"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(test.signedIn))
				}
			}
			if test.status == http.StatusCreated {
				mock.ExpectQuery(`SELECT count\(\*\) FROM "api_tokens"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				mock.ExpectQuery(`INSERT INTO "api_tokens"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) {
				c.Set("auth_user", model.AuthUser{ID: 7, Username: "ann", IsSuperuser: test.superuser})
			}), database, func() config.APITokenOptions { return config.APITokenOptions{MaxDays: 365} })
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/tokens", strings.NewReader(test.body)))
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.status == http.StatusCreated {
				var created Created
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
				require.Equal(t, test.owner, created.Owner)
				require.Equal(t, []string{"key.delete", "cache.delete"}, created.Actions)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
