//go:build integration

package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	salt "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const tokensSchema = "service_tokens_test"

// saltLogin answers sign-ins with permissions that the test changes.
type saltLogin struct {
	mutex       sync.Mutex
	permissions string
	status      int
	signIns     int
}

func (s *saltLogin) set(status int, permissions string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.status, s.permissions = status, permissions
}

func (s *saltLogin) count() int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.signIns
}

func (s *saltLogin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if r.URL.Path != "/login" {
		_, _ = w.Write([]byte(`{"return":[{}]}`))
		return
	}
	s.signIns++
	var login map[string]string
	_ = json.NewDecoder(r.Body).Decode(&login)
	w.WriteHeader(s.status)
	_, _ = w.Write([]byte(`{"return":[{"token":"t","user":"` + login["username"] + `","perms":` + s.permissions + `}]}`))
}

func TestServiceAccountTokens(t *testing.T) {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path, "only a disposable database may be used")
	query := parsed.Query()
	query.Set("search_path", tokensSchema+",public")
	parsed.RawQuery = query.Encode()
	database, err := gorm.Open(postgres.Open(parsed.String()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	reset := func() { require.NoError(t, database.Exec("DROP SCHEMA IF EXISTS "+tokensSchema+" CASCADE").Error) }
	reset()
	t.Cleanup(func() {
		reset()
		if pool, err := database.DB(); err == nil {
			_ = pool.Close()
		}
	})
	require.NoError(t, database.Exec("CREATE SCHEMA "+tokensSchema).Error)
	require.NoError(t, database.Exec("CREATE EXTENSION IF NOT EXISTS pgcrypto").Error)
	require.NoError(t, database.AutoMigrate(&model.AuthUser{}, &model.UserSettings{}, &model.APIToken{}, &model.AuditEntry{},
		&salt.SaltKey{}, &salt.SaltCache{}))

	fake := &saltLogin{status: http.StatusOK, permissions: `[{"@wheel":["key.list_all","key.delete"]},{"@runner":["cache.flush"]}]`}
	upstream := httptest.NewServer(fake)
	t.Cleanup(upstream.Close)
	oldDB, oldOptions, oldSalt, oldTables := db.DB, options, saltOptions, saltDBTables
	t.Cleanup(func() {
		db.DB, options, saltOptions, saltDBTables = oldDB, oldOptions, oldSalt, oldTables
	})
	db.DB, options.Secret, saltOptions.URL = database, routeAuthorizationSecret, upstream.URL
	saltDBTables = config.SaltDBTables{SaltCache: "salt_cache", SaltKeys: "salt_keys", JIDs: "jids", SaltReturns: "salt_returns"}
	require.True(t, config.Current().Salt.RestrictCache)
	_, err = logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)

	service := model.AuthUser{Username: "cloud", IsActive: true, TwoFactorExempt: true, TokensOnly: true}
	require.NoError(t, database.Create(&service).Error)
	require.NoError(t, database.Omit("User").Create(&model.UserSettings{UserID: service.ID, Token: "old", SaltPermissions: "[]"}).Error)
	token := func(secret string, actions ...string) {
		require.NoError(t, database.Omit("User").Create(&model.APIToken{
			UserID: service.ID, Name: secret, Prefix: secret, Hash: middleware.HashAPIToken(middleware.APITokenPrefix + secret),
			Access: model.TokenActs, Actions: actions, CreatedAt: time.Now(),
		}).Error)
	}
	token("cleanup", model.ActionListKeys, model.ActionDeleteKeys, model.ActionDeleteCache)
	token("lists", model.ActionListKeys)
	token("everything", model.TokenActions...)
	for _, key := range []string{"web1", "web2"} {
		require.NoError(t, database.Exec(`INSERT INTO salt_keys (bank, psql_key, data) VALUES ('pki/master/keys', ?, '{"state":"accepted"}')`, key).Error)
	}
	for _, entry := range [][2]string{{"grains", "web1"}, {"pillar", "web1"}, {"grains", "web2"}, {"minions/web1", "data"}, {"minions/web1", "mine"}, {"jobs", "x"}} {
		require.NoError(t, database.Exec(`INSERT INTO salt_cache (bank, psql_key, data) VALUES (?, ?, '{}')`, entry[0], entry[1]).Error)
	}
	left := func(bank string) int64 {
		var count int64
		require.NoError(t, database.Table("salt_cache").Where("bank = ?", bank).Count(&count).Error)
		return count
	}
	engine := gin.New()
	engine.UseRawPath, engine.UnescapePathValues = true, false
	engine.Use(sessions.Sessions("agarthaAuthSession", cookie.NewStore([]byte(routeAuthorizationSecret))))
	addServerRoutes(engine)
	send := func(secret, method, path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+middleware.APITokenPrefix+secret)
		request.Header.Set("Content-Type", "application/json")
		response := &closeNotifyRecorder{ResponseRecorder: httptest.NewRecorder()}
		engine.ServeHTTP(response, request)
		return response.ResponseRecorder
	}
	status := func(want int, secret, method, path, body string) {
		t.Helper()
		response := send(secret, method, path, body)
		require.Equal(t, want, response.Code, response.Body.String())
	}
	const web1 = `{"match":{"minions":["web1"]}}`

	// Many requests at once sign in to Salt only once, although nobody ever stored permissions.
	var requests sync.WaitGroup
	for range 8 {
		requests.Go(func() {
			if code := send("cleanup", http.MethodGet, "/salt_keys/minion_keys", "").Code; code != http.StatusOK {
				t.Errorf("listing keys got %d", code)
			}
		})
	}
	requests.Wait()
	require.Equal(t, 1, fake.count())
	var hash string
	require.NoError(t, database.Raw("SELECT token FROM user_settings").Scan(&hash).Error)
	require.Equal(t, "old", hash)

	// The token needs the action, and its owner the permission.
	status(http.StatusForbidden, "lists", http.MethodPost, "/salt_keys/minion_keys/delete", web1)
	status(http.StatusForbidden, "everything", http.MethodPost, "/salt_keys/minion_keys/accept", web1)
	status(http.StatusForbidden, "everything", http.MethodGet, "/salt_cache", "")
	status(http.StatusOK, "cleanup", http.MethodPost, "/salt_keys/minion_keys/delete", web1)
	require.NotContains(t, send("lists", http.MethodGet, "/salt_keys/minion_keys", "").Body.String(), "web1")

	// Only entries of minions can go, and no shared bank as a whole.
	status(http.StatusForbidden, "cleanup", http.MethodDelete, "/salt_cache/bank/grains", "")
	status(http.StatusForbidden, "cleanup", http.MethodDelete, "/salt_cache/bank/minions%2F", "")
	status(http.StatusNotFound, "cleanup", http.MethodDelete, "/salt_cache/jobs/x", "")
	status(http.StatusOK, "cleanup", http.MethodDelete, "/salt_cache/grains/web1", "")
	status(http.StatusOK, "cleanup", http.MethodDelete, "/salt_cache/bank/minions%2Fweb1", "")
	require.EqualValues(t, 1, left("grains"))
	require.EqualValues(t, 1, left("pillar"))
	require.EqualValues(t, 1, left("jobs"))
	require.Zero(t, left("minions/web1"))
	var id string
	for _, test := range []struct {
		bank string
		want int
	}{{"jobs", http.StatusNotFound}, {"pillar", http.StatusOK}} {
		require.NoError(t, database.Raw("SELECT id FROM salt_cache WHERE bank = ?", test.bank).Scan(&id).Error)
		status(test.want, "cleanup", http.MethodDelete, "/salt_cache/uuid/"+id, "")
	}

	// Everything else stays closed, even with all actions.
	for _, route := range [][2]string{
		{http.MethodGet, "/salt_keys"}, {http.MethodPost, "/salt_keys"}, {http.MethodDelete, "/salt_keys/bank/x"}, {http.MethodPost, "/salt_cache/"},
		{http.MethodGet, "/salt_minion"}, {http.MethodPost, "/runs"}, {http.MethodGet, "/tokens"}, {http.MethodPost, "/tokens"}, {http.MethodGet, "/admin/users"},
	} {
		status(http.StatusForbidden, "everything", route[0], route[1], "{}")
	}

	// Permissions are asked for again once they are old, and count right away.
	old := func() {
		require.NoError(t, database.Exec("UPDATE user_settings SET salt_permissions_at = now() - interval '16 minutes'").Error)
	}
	require.Equal(t, 1, fake.count())
	fake.set(http.StatusOK, `[{"@runner":["cache.fetch"]}]`)
	status(http.StatusOK, "lists", http.MethodGet, "/salt_keys/minion_keys", "")
	old()
	status(http.StatusForbidden, "lists", http.MethodGet, "/salt_keys/minion_keys", "")
	status(http.StatusOK, "everything", http.MethodGet, "/salt_cache/grains/web2", "")
	require.Equal(t, 2, fake.count())

	// Old permissions never count if Salt refuses or fails.
	old()
	fake.set(http.StatusUnauthorized, `[]`)
	status(http.StatusForbidden, "everything", http.MethodGet, "/salt_cache", "")
	fake.set(http.StatusInternalServerError, `[]`)
	status(http.StatusServiceUnavailable, "everything", http.MethodGet, "/salt_cache", "")
	// What Salt lost can't go through because of a failure, and the audit log has it.
	status(http.StatusServiceUnavailable, "cleanup", http.MethodDelete, "/salt_cache/grains/web2", "")
	require.EqualValues(t, 1, left("grains"))
	var entry model.AuditEntry
	require.NoError(t, database.Order("id DESC").First(&entry).Error)
	require.Equal(t, "cache.delete", entry.Action)
	require.Equal(t, http.StatusServiceUnavailable, entry.Status)
	require.Equal(t, "API token cleanup", entry.Details.Method)

	require.NoError(t, database.Model(&service).Update("is_active", false).Error)
	signIns := fake.count()
	status(http.StatusUnauthorized, "lists", http.MethodGet, "/salt_keys/minion_keys", "")
	require.Equal(t, signIns, fake.count())
}
