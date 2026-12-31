package runs

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// unreadable stands for a failed read.
const unreadable = -1

func TestWaitForRun(t *testing.T) {
	gin.SetMode(gin.TestMode)
	before := lookAgain
	lookAgain = 100 * time.Millisecond
	t.Cleanup(func() { lookAgain = before })
	for name, test := range map[string]struct {
		query    string
		going    []int
		finished bool
		status   int
		want     string
	}{
		"ends while waiting":          {"?wait=5", []int{1, 1, 1, 1, 0}, false, http.StatusOK, `"state":"succeeded"`},
		"goes on after a failed read": {"?wait=5", []int{1, unreadable, 0}, false, http.StatusOK, `"state":"succeeded"`},
		"ended before":                {"?wait=5", nil, true, http.StatusOK, `"state":"succeeded"`},
		"doesn't wait":                {"", nil, false, http.StatusOK, `"state":"running"`},
		"too long":                    {"?wait=61", nil, false, http.StatusBadRequest, ""},
		"not a number":                {"?wait=x", nil, false, http.StatusBadRequest, ""},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			load := func(state string, finished any) {
				mock.ExpectQuery(`SELECT \* FROM "job_runs"`).WillReturnRows(
					sqlmock.NewRows([]string{"id", "user_id", "state", "finished_at"}).AddRow(9, 7, state, finished))
				mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
			}
			if test.status == http.StatusOK {
				if test.finished {
					load("succeeded", time.Now())
				} else {
					load("running", nil)
				}
				for _, going := range test.going {
					query := mock.ExpectQuery(`SELECT count\(\*\) FROM "job_runs" WHERE id = \$1 AND finished_at IS NULL`)
					if going == unreadable {
						query.WillReturnError(errors.New("the database is briefly unavailable"))
						continue
					}
					query.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(going))
				}
				if len(test.going) > 0 {
					load("succeeded", time.Now())
				}
			}
			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 7}) }), database,
				runs.New(database, config.SaltDBTables{}, config.SaltOptions{}, nil, zap.NewNop(), nil))
			// The timeouts are shorter than the wait.
			server := httptest.NewUnstartedServer(router)
			server.Config.ReadTimeout, server.Config.WriteTimeout = 200*time.Millisecond, 200*time.Millisecond
			server.Start()
			defer server.Close()
			response, err := http.Get(server.URL + "/runs/9" + test.query)
			require.NoError(t, err)
			defer func() { _ = response.Body.Close() }()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, test.status, response.StatusCode, string(body))
			require.Contains(t, string(body), test.want)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
