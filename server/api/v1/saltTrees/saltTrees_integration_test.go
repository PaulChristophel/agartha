//go:build integration

package saltTrees

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const treesSchema = "salt_trees_test"

func TestTrees(t *testing.T) {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path, "only a disposable database may be used")
	query := parsed.Query()
	query.Set("search_path", treesSchema)
	parsed.RawQuery = query.Encode()
	database, err := gorm.Open(postgres.Open(parsed.String()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	reset := func() { require.NoError(t, database.Exec("DROP SCHEMA IF EXISTS "+treesSchema+" CASCADE").Error) }
	reset()
	t.Cleanup(func() {
		reset()
		if pool, err := database.DB(); err == nil {
			_ = pool.Close()
		}
	})
	require.NoError(t, database.Exec("CREATE SCHEMA "+treesSchema).Error)
	require.NoError(t, database.AutoMigrate(&model.AuthUser{}, &model.UserSettings{}, &model.Team{}, &model.TeamMember{},
		&model.TeamGroup{}, &model.DirectoryGroup{}, &model.TeamShare{}, &model.Inventory{}, &model.InventorySource{},
		&model.SaltTree{}, &model.SaltTreeVersion{}, &model.SaltTreeName{}))
	_, err = logger.InitLogger(gin.TestMode)
	require.NoError(t, err)

	user := func(name string, superuser bool) model.AuthUser {
		account := model.AuthUser{Username: name, IsActive: true, IsSuperuser: superuser}
		require.NoError(t, database.Create(&account).Error)
		return account
	}
	ann, bob, root := user("ann", false), user("bob", false), user("root", true)

	gin.SetMode(gin.TestMode)
	send := func(as model.AuthUser, method, path, body string, status int) Detail {
		t.Helper()
		router := gin.New()
		AddRoutes(router.Group("", func(c *gin.Context) {
			c.Set("auth_user", as)
			// Salt lets Ann apply states to web* only.
			scope := saltaccess.Everything()
			if as.ID == ann.ID {
				scope = scope.Commands(saltaccess.Parse([]any{map[string]any{"web*": "state.apply"}}))
			}
			saltaccess.Set(c, scope)
		}), database, nil, func() []string { return nil })
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
		require.Equal(t, status, response.Code, response.Body.String())
		var detail Detail
		if status < 300 && strings.HasPrefix(response.Body.String(), "{") {
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &detail))
		}
		return detail
	}
	count := func(as model.AuthUser, path string) int {
		t.Helper()
		router := gin.New()
		AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", as) }), database, nil, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var items []any
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &items))
		return len(items)
	}

	web := send(ann, http.MethodPost, "/salt_trees", `{"kind":"states","name":"web","changes":{"init.sls":"a"},"uploads":{"files/logo.png":"iVAA/w=="}}`, 201)
	require.Equal(t, []string{"files/logo.png", "init.sls"}, web.Files)
	require.False(t, web.Served)
	path := fmt.Sprintf("/salt_trees/%d", web.ID)

	// Private ones of others look missing, but their names are taken.
	send(bob, http.MethodGet, path, "", 404)
	send(bob, http.MethodPost, "/salt_trees", `{"kind":"states","name":"web","changes":{"init.sls":"b"}}`, 409)
	send(bob, http.MethodPost, "/salt_trees", `{"kind":"states","name":"Web.a","changes":{"init.sls":"b"}}`, 400)
	pillar := send(bob, http.MethodPost, "/salt_trees", `{"kind":"pillar","name":"web","served":true,"minions":[" web* ","web*"],"changes":{"init.sls":"a: 1"}}`, 201)
	require.Equal(t, []string{"web*"}, pillar.Minions)
	require.Equal(t, 1, count(ann, "/salt_trees?kind=states"))
	require.Equal(t, 0, count(bob, "/salt_trees?kind=states"))

	// Settings don't make a version, files do, and nobody overwrites what they haven't seen.
	web = send(ann, http.MethodPut, path, `{"version":1,"shared":true,"served":true}`, 200)
	require.Equal(t, 1, web.Version)
	require.True(t, web.Served)
	web = send(ann, http.MethodPut, path, `{"version":1,"shared":true,"served":true,"changes":{"init.sls":"b"}}`, 200)
	require.Equal(t, 2, web.Version)
	send(ann, http.MethodPut, path, `{"version":1,"shared":true,"changes":{"init.sls":"c"}}`, 409)
	send(ann, http.MethodPut, path, `{"version":2,"shared":true,"name":"other"}`, 400)
	require.False(t, send(bob, http.MethodGet, path, "", 200).Editable)
	send(bob, http.MethodPut, path, `{"version":2,"shared":true}`, 403)
	send(bob, http.MethodDelete, path, "", 403)

	// An old version comes back as a new one.
	require.Equal(t, 1, send(ann, http.MethodGet, path+"?version=1", "", 200).ContentVersion)
	send(ann, http.MethodGet, path+"?version=9", "", 404)
	web = send(ann, http.MethodPut, path, `{"version":2,"from":1,"shared":true,"served":true}`, 200)
	require.Equal(t, 3, web.Version)
	require.Equal(t, 3, count(ann, path+"/versions"))
	// The master recognizes what it has by this.
	var sum string
	require.NoError(t, database.Raw(`SELECT encode(sha256(archive), 'hex') FROM salt_trees t JOIN salt_tree_versions v
		ON v.tree_id = t.id AND v.version = t.version WHERE t.id = ? AND t.checksum = encode(sha256(archive), 'hex')`, web.ID).Scan(&sum).Error)
	require.Len(t, sum, 64)

	// Each environment can have states with this name, but only the owner can add them.
	inDev := `{"kind":"states","name":"web","saltenv":"dev","changes":{"init.sls":"a"}}`
	send(bob, http.MethodPost, "/salt_trees", inDev, 409)
	send(root, http.MethodPost, "/salt_trees", inDev, 409)
	dev := send(ann, http.MethodPost, "/salt_trees", inDev, 201)
	require.Equal(t, "dev", dev.Saltenv)
	send(ann, http.MethodPost, "/salt_trees", inDev, 409)
	devPath := fmt.Sprintf("/salt_trees/%d", dev.ID)
	send(ann, http.MethodPut, devPath, `{"version":1,"saltenv":"prod"}`, 400)

	// What is part of a highstate can only be changed by those who may apply it there.
	team := model.Team{Name: "web"}
	require.NoError(t, database.Create(&team).Error)
	require.NoError(t, database.Omit("User", "Team").Create(&model.TeamMember{TeamID: team.ID, UserID: bob.ID}).Error)
	require.NoError(t, database.Exec("INSERT INTO team_shares (team_id, kind, object_id, role) VALUES (?, ?, ?, 'edit')", team.ID, model.SharedSaltTree, dev.ID).Error)
	send(ann, http.MethodPut, devPath, `{"version":1,"saltenv":"dev","served":true,"minions":["*"]}`, 400)
	send(ann, http.MethodPut, devPath, `{"version":1,"saltenv":"dev","served":true,"minions":["web*"]}`, 200)
	send(bob, http.MethodPut, devPath, `{"version":1,"saltenv":"dev","served":true,"minions":["web*"],"changes":{"init.sls":"b"}}`, 400)
	send(bob, http.MethodPut, devPath, `{"version":1,"saltenv":"dev","served":true,"minions":["web*"],"description":"b"}`, 200)
	send(bob, http.MethodPut, devPath, `{"version":1,"saltenv":"dev","served":false,"minions":["web*"],"changes":{"init.sls":"b"}}`, 200)
	send(bob, http.MethodPut, devPath, `{"version":2,"saltenv":"dev","served":true,"minions":["web*"]}`, 400)
	send(ann, http.MethodPut, devPath, `{"version":2,"served":true,"minions":["web*"]}`, 200)
	send(ann, http.MethodDelete, devPath, "", 204)

	// Pillar can be in several environments too.
	prodPillar := send(bob, http.MethodPost, "/salt_trees", `{"kind":"pillar","name":"web","saltenv":"prod","minions":["G@os:Debian  and web*"],"changes":{"init.sls":"a: 2"}}`, 201)
	require.Equal(t, "prod", prodPillar.Saltenv)
	require.Equal(t, []string{"G@os:Debian and web*"}, prodPillar.Minions)

	// Inventories choose minions, and the target follows if the permissions cover the new one.
	inventory := model.Inventory{Name: "Web", Tgt: "web*", TgtType: "glob", UserID: ann.ID}
	hidden := model.Inventory{Name: "Hidden", Tgt: "web*", TgtType: "glob", UserID: bob.ID}
	wide := model.Inventory{Name: "Wide", Tgt: "os:Debian", TgtType: "grain", UserID: ann.ID}
	devices := model.Inventory{Name: "Lobby", Tgt: "web1", TgtType: model.TargetDevices, UserID: ann.ID}
	for _, stored := range []*model.Inventory{&inventory, &hidden, &wide, &devices} {
		require.NoError(t, database.Omit("User", "EditedBy", "Source").Create(stored).Error)
	}
	for _, refused := range []uint{hidden.ID, wide.ID, devices.ID, 999} {
		send(ann, http.MethodPost, "/salt_trees", fmt.Sprintf(`{"kind":"states","name":"chosen","inventories":[%d],"changes":{"init.sls":"a"}}`, refused), 400)
	}
	send(ann, http.MethodPost, "/salt_trees", fmt.Sprintf(`{"kind":"states","name":"chosen","inventories":[%d],"changes":{"a.sls":"a"}}`, inventory.ID), 400)
	chosen := send(ann, http.MethodPost, "/salt_trees", fmt.Sprintf(`{"kind":"states","name":"chosen","served":true,"inventories":[%d,%[1]d],"changes":{"init.sls":"a"}}`, inventory.ID), 201)
	use := func(target, state string) []Inventory {
		return []Inventory{{ID: inventory.ID, Name: "Web", Tgt: target, TgtType: "glob", State: state}}
	}
	require.Equal(t, use("web*", "current"), chosen.Inventories)
	counts, err := CountByInventory(database)
	require.NoError(t, err)
	require.Equal(t, map[uint]int{inventory.ID: 1}, counts)
	limited := saltaccess.Everything().Commands(saltaccess.Parse([]any{map[string]any{"web*": "state.apply"}}))
	follow := func(target string) {
		t.Helper()
		inventory.Tgt = target
		require.NoError(t, database.Model(&inventory).Select("Tgt").Updates(&inventory).Error)
		require.NoError(t, FollowInventory(database, inventory, limited))
	}
	chosenPath := fmt.Sprintf("/salt_trees/%d", chosen.ID)
	follow("web1")
	require.Equal(t, use("web1", "current"), send(ann, http.MethodGet, chosenPath, "", 200).Inventories)
	follow("*")
	require.Equal(t, use("web1", "changed"), send(ann, http.MethodGet, chosenPath, "", 200).Inventories)
	// Without the list, they stay. Saving doesn't give Ann more than Salt does.
	require.Equal(t, use("web1", "changed"), send(ann, http.MethodPut, chosenPath, `{"version":1,"served":true,"changes":{"init.sls":"b"}}`, 200).Inventories)
	follow("web*")
	require.NoError(t, database.Delete(&inventory).Error)
	require.Equal(t, use("web*", "deleted"), send(ann, http.MethodPut, chosenPath, fmt.Sprintf(`{"version":2,"served":true,"inventories":[%d],"changes":{"init.sls":"c"}}`, inventory.ID), 200).Inventories)
	// Root may edit it, but not apply it there.
	require.NoError(t, database.Exec("UPDATE salt_trees SET shared = true WHERE id = ?", chosen.ID).Error)
	send(root, http.MethodPut, chosenPath, `{"version":3,"shared":true,"served":true,"changes":{"init.sls":"d"}}`, 400)
	require.Empty(t, send(root, http.MethodPut, chosenPath, `{"version":3,"shared":true,"served":true,"inventories":[],"changes":{"init.sls":"d"}}`, 200).Inventories)

	// Nobody can take over a name that top files may still have.
	send(ann, http.MethodDelete, path, "", 204)
	var versions int64
	require.NoError(t, database.Model(&model.SaltTreeVersion{}).Where("tree_id = ?", web.ID).Count(&versions).Error)
	require.Zero(t, versions)
	again := `{"kind":"states","name":"web","changes":{"init.sls":"b"}}`
	send(bob, http.MethodPost, "/salt_trees", again, 409)
	web = send(ann, http.MethodPost, "/salt_trees", again, 201)
	send(ann, http.MethodDelete, fmt.Sprintf("/salt_trees/%d", web.ID), "", 204)
	send(root, http.MethodPost, "/salt_trees", again, 201)
}
