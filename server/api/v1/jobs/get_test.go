package jobs

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/model/custom"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestJobDetail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	for _, scenario := range []string{"legacy", "jsonb", "without output", "empty", "missing", "job error", "return error"} {
		t.Run(scenario, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			start := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
			load := `{"Minions":["a","b","c","a"],"fun":"test.ping"}`
			query := mock.ExpectQuery(`SELECT \* FROM "custom_jobs" WHERE jid = \$1`).WithArgs("20260904120000000000")
			status := 200
			switch scenario {
			case "job error":
				query.WillReturnError(errors.New("private database error"))
				status = 500
			case "missing":
				query.WillReturnRows(sqlmock.NewRows([]string{"jid", "load", "alter_time"}))
				status = 404
			default:
				query.WillReturnRows(sqlmock.NewRows([]string{"jid", "load", "alter_time"}).AddRow("20260904120000000000", load, start))
				columns := `"fun","jid","id",.+ AS success,"alter_time","return","full_ret"`
				if scenario == "without output" {
					columns = `"fun","jid","id",.+ AS success,"alter_time"`
				}
				returnsQuery := mock.ExpectQuery(`SELECT ` + columns + ` FROM "custom_returns" WHERE jid = \$1 ORDER BY id ASC`).WithArgs("20260904120000000000")
				rows := sqlmock.NewRows([]string{"jid", "id", "fun", "return", "full_ret", "success", "alter_time"})
				switch scenario {
				case "return error":
					returnsQuery.WillReturnError(errors.New("private database error"))
					status = 500
				case "empty":
					returnsQuery.WillReturnRows(rows)
				case "without output":
					returnsQuery.WillReturnRows(sqlmock.NewRows([]string{"fun", "jid", "id", "success", "alter_time"}).AddRow("test.ping", "20260904120000000000", "a", "true", start.Add(time.Minute)).AddRow("test.ping", "20260904120000000000", "b", "false", start.Add(2*time.Minute)))
				default:
					var yes, no any = "true", "false"
					if scenario == "jsonb" {
						yes, no = true, false
					}
					returnsQuery.WillReturnRows(rows.AddRow("20260904120000000000", "a", "test.ping", `true`, `{}`, yes, start.Add(time.Minute)).AddRow("20260904120000000000", "b", "test.ping", `false`, `{}`, no, start.Add(2*time.Minute)))
				}
			}
			router := gin.New()
			router.Use(func(c *gin.Context) { saltaccess.Set(c, saltaccess.Everything()) })
			AddRoutes(router.Group("/api/v1"), database, config.SaltDBTables{JIDs: "custom_jobs", SaltReturns: "custom_returns", UseJSONB: scenario == "jsonb"})
			response := httptest.NewRecorder()
			target := "/api/v1/jobs/20260904120000000000"
			if scenario == "without output" {
				target += "?load_output=false"
			}
			router.ServeHTTP(response, httptest.NewRequest("GET", target, nil))
			require.Equal(t, status, response.Code, response.Body.String())
			require.NotContains(t, response.Body.String(), "private database error")
			if status == 200 {
				var detail Detail
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &detail))
				require.Equal(t, 3, *detail.TargetedCount)
				require.Equal(t, []string{"a", "b", "c"}, detail.Targets)
				require.Equal(t, start, *detail.StartedAt)
				require.JSONEq(t, load, mustJSON(t, detail.Load))
				if scenario == "empty" {
					require.NotNil(t, detail.Returns)
					require.Empty(t, detail.Returns)
					require.Nil(t, detail.LastReturnAt)
					require.Equal(t, 3, *detail.PendingCount)
				} else {
					require.Len(t, detail.Returns, 2)
					require.Equal(t, 2, detail.ReturnedCount)
					require.Equal(t, 1, detail.SuccessfulCount)
					require.Equal(t, 1, detail.FailedCount)
					require.Equal(t, 1, *detail.PendingCount)
					require.Equal(t, start.Add(2*time.Minute), *detail.LastReturnAt)
					if scenario == "without output" {
						require.Contains(t, response.Body.String(), `"return":null,"full_ret":null`)
					} else {
						require.Equal(t, true, detail.Returns[0].Return.Data)
					}
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return string(data)
}

func TestSummaryTargets(t *testing.T) {
	for _, test := range []struct {
		load              string
		targeted, pending *int
	}{
		{`{"tgt":"*"}`, nil, nil},
		{`{"Minions":null}`, nil, nil},
		{`{"Minions":["a",1]}`, nil, nil},
		{`{"Minions":[""]}`, nil, nil},
		{`"invalid load"`, nil, nil},
		{`{"minions":[]}`, new(0), new(0)},
		{`{"minions":["a","a","b"]}`, new(2), new(1)},
	} {
		t.Run(test.load, func(t *testing.T) {
			var load custom.JSON
			require.NoError(t, json.Unmarshal([]byte(test.load), &load))
			targets, _ := resolvedTargets(load)
			result := summarize(model.JID{Load: load}, []model.SaltReturn{{ID: "a", Success: true}, {ID: "unexpected", Success: true}}, targets)
			require.Equal(t, test.targeted, result.TargetedCount)
			require.Equal(t, test.pending, result.PendingCount)
			require.Nil(t, result.StartedAt)
			require.Nil(t, result.LastReturnAt)
		})
	}
}

func TestTargetsFromEvent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	limited := saltaccess.Parse([]any{map[string]any{"a*": []any{"test.ping"}}})
	for name, test := range map[string]struct {
		scope saltaccess.Scope
		event string
		want  []string
	}{
		"all":      {saltaccess.Everything(), `{"minions":["b1","a1"]}`, []string{"a1", "b1"}},
		"limited":  {limited, `{"minions":["b1","a1"]}`, []string{"a1"}},
		"no event": {saltaccess.Everything(), "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			rows := sqlmock.NewRows([]string{"data"})
			if test.event != "" {
				rows.AddRow(test.event)
			}
			mock.ExpectQuery(`SELECT "data" FROM "events" WHERE tag = \$1 LIMIT \$2`).WithArgs("salt/job/7/new", 1).WillReturnRows(rows)
			targets, err := handler{tables: config.SaltDBTables{SaltEvents: "events"}}.publishedTargets(database, "7", test.scope)
			require.NoError(t, err)
			require.Equal(t, test.want, targets)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestJobDetailHidesPillar(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	mock.ExpectQuery(`FROM "jids"`).WillReturnRows(sqlmock.NewRows([]string{"jid", "load"}).
		AddRow("7", `{"Minions":["web1"],"fun":"pillar.items","id":"web1","return":{"a":"secret"}}`))
	mock.ExpectQuery(`FROM \(SELECT .+ FROM "salt_returns"\) AS stored\) AS salt_returns`).
		WillReturnRows(sqlmock.NewRows([]string{"fun", "jid", "id", "success"}).AddRow("pillar.items", "7", "web1", "true"))
	permissions := []any{"test.ping"}
	router := gin.New()
	router.Use(func(c *gin.Context) { saltaccess.Set(c, saltaccess.Parse(permissions).RestrictPillar(permissions)) })
	AddRoutes(router.Group(""), database, config.SaltDBTables{JIDs: "jids", SaltReturns: "salt_returns", SaltEvents: "salt_events"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/jobs/7", nil))
	require.Equal(t, 200, response.Code, response.Body.String())
	require.NotContains(t, response.Body.String(), "secret")
	require.Contains(t, response.Body.String(), `"pillar_hidden":true`)
	require.Contains(t, response.Body.String(), `"successful_count":1`)
	require.NoError(t, mock.ExpectationsWereMet())
}
