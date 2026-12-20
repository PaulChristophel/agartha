package audit

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestLog(t *testing.T) {
	gin.SetMode(gin.TestMode)

	signIn := func(status int) gin.HandlerFunc {
		return func(c *gin.Context) {
			From(c).SetSignIn("alice\x00", "ldap")
			if status >= http.StatusBadRequest {
				From(c).Fail("wrong password")
				httputil.NewError(c, status, "Invalid credentials.")
				return
			}
			From(c).SetUser(7, "alice")
			c.Status(status)
		}
	}
	for _, test := range []struct {
		name, method, path string
		handler            gin.HandlerFunc
		want               []driver.Value // user, username, action, summary, status
		details            string
	}{
		{"failed sign-in", http.MethodPost, "/auth/token", signIn(http.StatusUnauthorized),
			[]driver.Value{nil, "alice\uFFFD", "auth.login", "Sign in", 401}, `"reason":"wrong password"`},
		{"sign-in", http.MethodPost, "/auth/token", signIn(http.StatusOK),
			[]driver.Value{7, "alice", "auth.login", "Sign in", 200}, `"method":"ldap"`},
		{"error message", http.MethodDelete, "/api/v1/playbooks/:id", func(c *gin.Context) { httputil.NewError(c, 404, "Playbook not found.") },
			[]driver.Value{nil, "", "playbook.delete", "DELETE /api/v1/playbooks/:id", 404}, `"reason":"Playbook not found."`},
		{"unlisted route", http.MethodPatch, "/new", func(c *gin.Context) { c.Status(http.StatusNoContent) },
			[]driver.Value{nil, "", "other.change", "PATCH /new", 204}, `"forwarded_for":"203.0.113.9"`},
		{"crash", http.MethodPatch, "/new", func(*gin.Context) { panic("broken") },
			[]driver.Value{nil, "", "other.change", "PATCH /new", 500}, `"request":"PATCH /new"`},
		{name: "reading", method: http.MethodGet, path: "/new", handler: func(*gin.Context) {}},
		{name: "refresh", method: http.MethodPost, path: "/api/v1/conformity/refresh", handler: func(*gin.Context) {}},
		{name: "skipped", method: http.MethodPost, path: "/new", handler: func(c *gin.Context) { From(c).Skip() }},
	} {
		t.Run(test.name, func(t *testing.T) {
			database, mock := testDatabase(t)
			if test.want != nil {
				expectInsert(mock, append(test.want, "192.0.2.1", "browser", containing(test.details))...)
			}
			router := gin.New()
			require.NoError(t, router.SetTrustedProxies(nil))
			router.Use(gin.RecoveryWithWriter(io.Discard), Log(database))
			router.Handle(test.method, test.path, test.handler)
			request := httptest.NewRequest(test.method, test.path, nil)
			request.Header.Set("User-Agent", "browser")
			request.Header.Set("X-Forwarded-For", "203.0.113.9")
			router.ServeHTTP(httptest.NewRecorder(), request)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestSaltCommands(t *testing.T) {
	const jsonType = "application/json"
	for _, test := range []struct {
		name, contentType, body string
		action, summary         string
		arguments               string
		skipped                 bool
	}{
		{"command", jsonType, `[{"client":"local","tgt":"web*","tgt_type":"glob","fun":"state.apply","arg":["nginx"]}]`,
			"salt.run", "state.apply on web*", `{"arg":["nginx"]}`, false},
		{"keys", jsonType, `{"client":"wheel","fun":"key.accept_dict","match":{"minions_pre":["db1"]}}`,
			"key.accept", "key.accept_dict (wheel)", `{"match":{"minions_pre":["db1"]}}`, false},
		{"several", jsonType, `[{"client":"local_async","tgt":["a","b"],"fun":"x.y"},{"client":"runner","fun":"z.w"}]`,
			"salt.run", "x.y on a, b; z.w (runner)", "", false},
		{"named secrets", jsonType, `[{"client":"local","tgt":"*","fun":"state.apply","kwarg":{"pillar":{"db_password":"hunter2"}},"token":"hunter2"}]`,
			"salt.run", "state.apply on *", `{"kwarg":{"pillar":{"db_password":"[hidden]"}}}`, false},
		{"secrets in text", jsonType, `[{"client":"local","tgt":"*","fun":"cmd.run","arg":["x --password hunter2 API_KEY='hunter2 a' token: hunter2"]}]`,
			"salt.run", "cmd.run on *", `{"arg":["x --password [hidden] API_KEY=[hidden] token: [hidden]"]}`, false},
		{"secret function", jsonType, `[{"client":"local","tgt":"*","fun":"shadow.set_password","arg":["root","hunter2"]}]`,
			"salt.run", "shadow.set_password on *", "[hidden]", false},
		{"form", "application/x-www-form-urlencoded", "client=local&tgt=*&fun=cmd.run&arg=id",
			"salt.run", "cmd.run on *", `{"arg":"id"}`, false},
		{"YAML", "application/x-yaml", "- client: local\n  tgt: '*'\n  fun: cmd.run\n",
			"salt.run", "cmd.run on *", "", false},
		{"unreadable", jsonType, "{", "salt.run", "Salt commands that couldn't be read", "", false},
		{"background", jsonType, `{"client":"wheel","fun":"key.list_all"}`, "", "", "", true},
		{"background as a form", "application/x-www-form-urlencoded", "client=wheel&fun=key.list_all",
			"key.run", "key.list_all (wheel)", "", false},
		{"hidden behind background", jsonType, `[{"client":"wheel","fun":"key.list_all"},{"client":"local","tgt":"*","fun":"cmd.run"}]`,
			"key.run", "key.list_all (wheel); cmd.run on *", "", false},
		{"several functions", jsonType, `[{"client":"local","tgt":"*","fun":["sys.doc","cmd.run"]}]`,
			"salt.run", `["sys.doc","cmd.run"] on *`, "", false},
		{"too large", jsonType, `{"fun":"` + strings.Repeat("x", maxCommandBody) + `"}`,
			"salt.run", "Salt commands that couldn't be read", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			database, mock := testDatabase(t)
			if !test.skipped {
				expectInsert(mock, nil, "", test.action, test.summary, 0, "", "", containing(""))
			}
			record := &Record{context: context.Background(), database: database, entry: model.AuditEntry{CreatedAt: time.Now(), Action: "salt.run"}}
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			record.SaltCommands(request)

			require.Equal(t, test.skipped, record.skipped)
			if test.arguments != "" {
				require.Equal(t, test.arguments, record.entry.Details.Commands[0].Arguments)
			}
			require.NotContains(t, fmt.Sprint(record.entry.Details.Commands), "hunter2")
			forwarded, err := io.ReadAll(request.Body)
			require.NoError(t, err)
			require.True(t, test.body == string(forwarded), "Salt must get the same body")
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestSetJobs(t *testing.T) {
	var record Record
	record.SetJobs([]byte(`{"return":[{"jid":"2026","minions":["a"]},{"web1":true},{},"text",[1]]}`))
	require.Equal(t, []string{"2026"}, record.entry.Details.JIDs)
}

func TestClean(t *testing.T) {
	require.Equal(t, "ab…", clean("abcd", 3))
	require.Equal(t, "é\uFFFD\uFFFD", clean("é\xff\x00", 3))
}

type containing string

func (wanted containing) Match(value driver.Value) bool {
	switch value := value.(type) {
	case string:
		return strings.Contains(value, string(wanted))
	case []byte:
		return strings.Contains(string(value), string(wanted))
	}
	return false
}

func expectInsert(mock sqlmock.Sqlmock, arguments ...driver.Value) {
	mock.ExpectBegin()
	// The time comes last.
	mock.ExpectQuery(`INSERT INTO "audit_log"`).WithArgs(append(arguments, sqlmock.AnyArg())...).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()
}

func testDatabase(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	_, err = logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	return database, mock
}
