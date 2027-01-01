package admin

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var userColumns = []string{"id", "username", "is_superuser", "is_active"}

func TestOnlySuperusers(t *testing.T) {
	recorder, _ := serveNow(t, model.AuthUser{ID: 1}, http.MethodGet, "/admin/users", "", nil)
	require.Equal(t, http.StatusForbidden, recorder.Code)
}

func TestNotYourself(t *testing.T) {
	recorder, _ := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodPut, "/admin/users/1", `{"is_superuser":false}`, nil)
	require.Equal(t, http.StatusForbidden, recorder.Code)
}

func TestLastSuperuser(t *testing.T) {
	recorder, mock := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodPut, "/admin/users/2", `{"is_active":false}`,
		func(mock sqlmock.Sqlmock) {
			mock.ExpectBegin()
			mock.ExpectQuery(`FROM "auth_user".*FOR UPDATE`).WillReturnRows(sqlmock.NewRows(userColumns).AddRow(2, "ann", true, true))
			mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT id FROM auth_user WHERE is_superuser AND is_active AND id <> \$1 FOR UPDATE\)`).
				WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			mock.ExpectRollback()
		})
	require.Equal(t, http.StatusConflict, recorder.Code, recorder.Body.String())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestMakeSuperuser(t *testing.T) {
	recorder, mock := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodPut, "/admin/users/2", `{"is_superuser":true}`,
		func(mock sqlmock.Sqlmock) {
			mock.ExpectBegin()
			mock.ExpectQuery(`FROM "auth_user".*FOR UPDATE`).WillReturnRows(sqlmock.NewRows(userColumns).AddRow(2, "bob", false, true))
			mock.ExpectExec(`UPDATE "auth_user" SET "is_superuser"=\$1 WHERE "id" = \$2`).WithArgs(true, 2).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows(userColumns).AddRow(2, "bob", true, true))
			mock.ExpectCommit()
			mock.ExpectQuery(`FROM "team_members"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
			mock.ExpectQuery(`FROM "user_two_factor"`).WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(2))
		})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"is_superuser":true`)
	require.Contains(t, recorder.Body.String(), `"teams":3,"two_factor":true`)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestServiceAccountsStayPowerless(t *testing.T) {
	for name, test := range map[string]struct {
		body              string
		superuser, exempt bool
		staff             bool
	}{
		"exempt a superuser":       {body: `{"two_factor_exempt":true}`, superuser: true},
		"exempt staff":             {body: `{"two_factor_exempt":true}`, staff: true},
		"promote an exempt user":   {body: `{"is_superuser":true}`, exempt: true},
		"both in the same request": {body: `{"is_superuser":true,"two_factor_exempt":true}`},
	} {
		t.Run(name, func(t *testing.T) {
			recorder, mock := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodPut, "/admin/users/2", test.body,
				func(mock sqlmock.Sqlmock) {
					mock.ExpectBegin()
					mock.ExpectQuery(`FROM "auth_user".*FOR UPDATE`).WillReturnRows(
						sqlmock.NewRows([]string{"id", "username", "is_superuser", "is_active", "is_staff", "two_factor_exempt"}).
							AddRow(2, "bot", test.superuser, true, test.staff, test.exempt))
					mock.ExpectRollback()
				})
			require.Equal(t, http.StatusConflict, recorder.Code, recorder.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestOnlyServiceAccountsAreLimitedToTokens(t *testing.T) {
	for name, test := range map[string]struct {
		body           string
		exempt, tokens bool
	}{
		"not a service account":          {body: `{"tokens_only":true}`},
		"no longer a service account":    {body: `{"two_factor_exempt":false}`, exempt: true, tokens: true},
		"both, but the wrong way around": {body: `{"tokens_only":true,"two_factor_exempt":false}`, exempt: true},
	} {
		t.Run(name, func(t *testing.T) {
			recorder, mock := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodPut, "/admin/users/2", test.body,
				func(mock sqlmock.Sqlmock) {
					mock.ExpectBegin()
					mock.ExpectQuery(`FROM "auth_user".*FOR UPDATE`).WillReturnRows(
						sqlmock.NewRows([]string{"id", "username", "is_active", "two_factor_exempt", "tokens_only"}).
							AddRow(2, "bot", true, test.exempt, test.tokens))
					mock.ExpectRollback()
				})
			require.Equal(t, http.StatusConflict, recorder.Code, recorder.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestResetTwoFactorNeedsAnotherSuperuser(t *testing.T) {
	recorder, _ := serveNow(t, model.AuthUser{ID: 1}, http.MethodDelete, "/admin/users/2/two_factor", "", nil)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	recorder, _ = serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodDelete, "/admin/users/1/two_factor", "", nil)
	require.Equal(t, http.StatusForbidden, recorder.Code)
}

func TestSettingsHideSecrets(t *testing.T) {
	config.Settings = []config.Setting{{Key: "db.password", Secret: true, Set: true}, {Key: "http.port", Value: "8443"}}
	t.Cleanup(func() { config.Settings = nil })
	recorder, _ := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodGet, "/admin/settings", "", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"key":"db.password","env":"","value":"","source":"","secret":true,"set":true`)
}

// serveNow sends one request after setting up what the database answers.
func serveNow(t *testing.T, me model.AuthUser, method, path, body string, expect func(sqlmock.Sqlmock)) (*httptest.ResponseRecorder, sqlmock.Sqlmock) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	connection, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{})
	require.NoError(t, err)
	if expect != nil {
		expect(mock)
	}
	router := gin.New()
	AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", me) }), database, config.SaltOptions{}, config.SaltDBTables{JIDs: "jids", SaltReturns: "salt_returns", SaltEvents: "salt_events"})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)
	return recorder, mock
}

func TestStatus(t *testing.T) {
	salt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(salt.Close)
	gin.SetMode(gin.TestMode)
	connection, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{})
	require.NoError(t, err)
	mock.ExpectQuery(`FROM information_schema.columns`).WillReturnRows(
		sqlmock.NewRows([]string{"table_name", "column_name"}).AddRow("schema_migrations", "version"))
	mock.ExpectQuery(`FROM schema_migrations`).WillReturnRows(sqlmock.NewRows([]string{"version", "dirty"}).AddRow(4, false))
	mock.ExpectQuery(`FROM auth_user`).WillReturnRows(sqlmock.NewRows([]string{"users", "active", "superusers"}).AddRow(5, 4, 2))
	router := gin.New()
	AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", model.AuthUser{ID: 1, IsSuperuser: true}) }),
		database, config.SaltOptions{URL: salt.URL}, config.SaltDBTables{})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/status", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	var status Status
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &status))
	// None of Agartha's tables are there.
	require.True(t, status.Outdated)
	require.Contains(t, status.Missing, "auth_user")
	status.Missing = nil
	require.Equal(t, Status{Migration: 4, Outdated: true, SaltURL: salt.URL, Users: 5, Active: 4, Superusers: 2}, status)
}

func TestCheckSaltFollowsNoRedirect(t *testing.T) {
	var reached atomic.Bool
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	t.Cleanup(other.Close)
	salt := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	t.Cleanup(salt.Close)
	require.Equal(t, "salt-api answered with 302 Found.", newHandler(nil, config.SaltOptions{URL: salt.URL, Insecure: true}, config.SaltDBTables{}).checkSalt(t.Context()))
	require.False(t, reached.Load(), "salt.insecure reached a host that isn't Salt")
}

func TestCheckSaltFollowsInsecure(t *testing.T) {
	salt := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	salt.Config.ErrorLog = log.New(io.Discard, "", 0)
	salt.StartTLS()
	t.Cleanup(salt.Close)
	check := func(insecure bool) string {
		return newHandler(nil, config.SaltOptions{URL: salt.URL, Insecure: insecure}, config.SaltDBTables{}).checkSalt(t.Context())
	}
	require.Contains(t, check(false), "certificate")
	require.Empty(t, check(true))
}

func TestStorage(t *testing.T) {
	expect := func(mock sqlmock.Sqlmock) {
		for i, table := range []string{"jids", "salt_returns", "salt_events"} {
			var rows, oldest any
			if i == 0 {
				rows, oldest = 1200, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			}
			mock.ExpectQuery("pg_total_relation_size").WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"bytes", "rows"}).AddRow(8192, rows))
			mock.ExpectQuery(`SELECT MIN\(alter_time\) FROM "` + table + `"`).WillReturnRows(sqlmock.NewRows([]string{"min"}).AddRow(oldest))
		}
	}
	recorder, mock := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodGet, "/admin/storage", "", expect)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `{"name":"jids","bytes":8192,"rows":1200,"oldest":"2026-12-01T00:00:00Z","keep_days":0}`)
	require.Contains(t, recorder.Body.String(), `{"name":"salt_events","bytes":8192,"rows":null,"oldest":null,"keep_days":0}`)
	require.NoError(t, mock.ExpectationsWereMet())

	recorder, _ = serveNow(t, model.AuthUser{ID: 2}, http.MethodGet, "/admin/storage", "", nil)
	require.Equal(t, http.StatusForbidden, recorder.Code)
}
