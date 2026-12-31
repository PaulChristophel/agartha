//go:build integration

package saltMinion

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TestRestrictedPillar uses temporary tables only.
func TestRestrictedPillar(t *testing.T) {
	databaseURL := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(databaseURL)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path)
	_, err = logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	database, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{QueryFields: true})
	require.NoError(t, err)
	tx := database.Begin()
	require.NoError(t, tx.Error)
	previous := db.DB
	db.DB = tx
	t.Cleanup(func() { db.DB = previous; tx.Rollback() })
	for _, statement := range []string{
		`CREATE TEMP TABLE vw_salt_minions (minion_id text, grains jsonb, pillar jsonb, id uuid, alter_time timestamptz) ON COMMIT DROP`,
		`CREATE TEMP TABLE mat_salt_minions_pillar_keys (path text) ON COMMIT DROP`,
		`INSERT INTO mat_salt_minions_pillar_keys VALUES ('''everything''')`,
		`INSERT INTO vw_salt_minions VALUES
			('db1', '{"os":"Debian"}', '{"level":1,"db_password":"secret"}', '00000000-0000-0000-0000-000000000001', now()),
			('db2', '{"os":"Debian"}', '{"level":3}', '00000000-0000-0000-0000-000000000002', now()),
			('web1', '{"os":"Debian"}', '{"level":2}', '00000000-0000-0000-0000-000000000003', now())`,
	} {
		require.NoError(t, tx.Exec(statement).Error)
	}

	permissions := []any{"test.ping", map[string]any{"web*": []any{"pillar.*"}}}
	type minion struct {
		MinionID     string         `json:"minion_id"`
		Grains       map[string]any `json:"grains"`
		Pillar       map[string]any `json:"pillar"`
		PillarHidden bool           `json:"pillar_hidden"`
	}
	get := func(scope saltaccess.Scope, path string, into any) int {
		t.Helper()
		router := gin.New()
		router.Use(func(c *gin.Context) { saltaccess.Set(c, scope) })
		router.GET("/minions", GetSaltMinion)
		router.GET("/pillar_keys", ListSaltMinionPillarKeys)
		router.GET("/uuid/:uuid", GetSaltMinionUUID)
		router.GET("/minion/:minion_id", GetSaltMinionID)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if scope.AllPillar {
			require.NotContains(t, response.Body.String(), "pillar_hidden")
		} else {
			require.NotContains(t, response.Body.String(), "secret")
		}
		if response.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), into))
		}
		return response.Code
	}
	ids := func(scope saltaccess.Scope, query string) []string {
		var page struct{ Results []minion }
		get(scope, "/minions?"+query, &page)
		var found []string
		for _, row := range page.Results {
			found = append(found, row.MinionID)
		}
		return found
	}
	off := saltaccess.Parse(permissions)
	on := off.RestrictPillar(permissions)

	for name, path := range map[string]string{"by ID": "/minion/db1", "by UUID": "/uuid/00000000-0000-0000-0000-000000000001"} {
		var found minion
		require.Equal(t, http.StatusOK, get(off, path, &found), name)
		require.Equal(t, "secret", found.Pillar["db_password"], name)
		found = minion{}
		require.Equal(t, http.StatusOK, get(on, path, &found), name)
		require.Equal(t, minion{MinionID: "db1", Grains: map[string]any{"os": "Debian"}, PillarHidden: true}, found, name)
	}
	var web minion
	require.Equal(t, http.StatusOK, get(on, "/minion/web1", &web))
	require.Equal(t, map[string]any{"level": 2.0}, web.Pillar)
	require.False(t, web.PillarHidden)

	// Filters, their opposites and the order must not tell anything about hidden values.
	for query, want := range map[string][2][]string{
		"jsonpath_pillar_filter=level:3::int":                   {{"db2"}, nil},
		"jsonpath_pillar_filter=level:3::int::not":              {{"db1", "web1"}, {"web1"}},
		"jsonpath_pillar_filter=db_password:s%25::string::like": {{"db1"}, nil},
		"jsonpath_pillar_filter=level:3%25::string::not_like":   {{"db1", "web1"}, {"web1"}},
		"jsonpath_pillar=level&order_by=pillar.level":           {{"db1", "web1", "db2"}, {"web1", "db1", "db2"}},
		"jsonpath_pillar=level&order_by=pillar.level%20desc":    {{"db2", "web1", "db1"}, {"web1", "db1", "db2"}},
		"load_pillar=true":                         {{"db1", "db2", "web1"}, {"db1", "db2", "web1"}},
		"jsonpath_grains_filter=os:Debian::string": {{"db1", "db2", "web1"}, {"db1", "db2", "web1"}},
	} {
		require.Equal(t, want[0], ids(off, query), query)
		require.Equal(t, want[1], ids(on, query), query)
	}
	var page struct{ Results []minion }
	require.Equal(t, http.StatusOK, get(on, "/minions?jsonpath_pillar=level", &page))
	require.True(t, page.Results[0].PillarHidden)
	require.Equal(t, map[string]any{"level": nil}, page.Results[0].Pillar)
	require.False(t, page.Results[2].PillarHidden)

	var keys struct{ Results []string }
	require.Equal(t, http.StatusOK, get(off, "/pillar_keys", &keys))
	require.Equal(t, []string{"'everything'"}, keys.Results)
	require.Equal(t, http.StatusOK, get(on, "/pillar_keys", &keys))
	require.Equal(t, []string{"'level'"}, keys.Results)
	require.Equal(t, http.StatusNotFound, get(on.WithoutPillar(), "/pillar_keys", &keys))
}
