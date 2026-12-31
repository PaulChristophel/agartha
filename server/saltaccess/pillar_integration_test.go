//go:build integration

package saltaccess

import (
	"net/url"
	"os"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/salt"
	view "github.com/PaulChristophel/agartha/server/model/salt/view"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TestHiddenPillar uses temporary tables only. It checks that filters can't find what is hidden, and
// that the database hides the same as the Go code.
func TestHiddenPillar(t *testing.T) {
	databaseURL := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(databaseURL)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path)
	// The tables of the second run have other types, which prepared queries don't take.
	database, err := gorm.Open(postgres.New(postgres.Config{DSN: databaseURL, PreferSimpleProtocol: true}), &gorm.Config{QueryFields: true})
	require.NoError(t, err)

	scope := restricted(t, `["test.ping","@jobs",{"web* and not L@web9,web8":["pillar.*"]},{"app1":["pillar.get"]}]`)
	nothing := scope.WithoutPillar()

	for kind, flag := range map[string]string{"text": "varchar(10)", "jsonb": "boolean"} {
		t.Run(kind, func(t *testing.T) {
			tx := database.Begin()
			require.NoError(t, tx.Error)
			defer tx.Rollback()
			for _, statement := range []string{
				`CREATE TEMP TABLE vw_salt_minions (minion_id text, grains jsonb, pillar jsonb, id uuid, alter_time timestamptz) ON COMMIT DROP`,
				`INSERT INTO vw_salt_minions (minion_id, grains, pillar) SELECT id, '{"os":"Debian"}', '{"role":"x"}' FROM unnest(ARRAY['web1','web1:dev','web9','app1','db1']) AS id`,
				`CREATE TEMP TABLE returns (fun varchar(50), jid text, id text, success ` + flag + `, "return" ` + kind + `, full_ret ` + kind + `, alter_time timestamptz) ON COMMIT DROP`,
				`CREATE TEMP TABLE jobs (jid text, "load" ` + kind + `, alter_time timestamptz) ON COMMIT DROP`,
			} {
				require.NoError(t, tx.Exec(statement).Error)
			}

			minions := func(scope Scope, condition string) (found []string) {
				require.NoError(t, scope.MinionData(tx).Model(&view.SaltMinion{}).Where(condition).Order("minion_id").Pluck("minion_id", &found).Error)
				return found
			}
			require.Equal(t, []string{"app1", "web1", "web1:dev"}, minions(scope, `pillar @> '{"role":"x"}'`))
			require.Len(t, minions(scope, `grains @> '{"os":"Debian"}'`), 5)
			require.Empty(t, minions(nothing, "pillar IS NOT NULL"))
			require.Len(t, minions(Everything(), "pillar IS NOT NULL"), 5)

			const several = "{test.ping,pillar.items}"
			for _, row := range [][3]string{
				{"pillar.items", "web1", "true"}, {"pillar.items", "db1", "true"}, {"pillar.get", "app1", "true"}, {"test.ping", "db1", "true"},
				{"runner.cache.pillar", "web1", "false"}, {several, "db1", "false"}, {several, "web9", "false"}, {"runner.jobs.active", "m", "false"},
			} {
				require.NoError(t, tx.Exec(`INSERT INTO returns VALUES (?, '1', ?, CAST(CAST(? AS text) AS `+flag+`), '{"success":true,"a":"secret"}', '{"retcode":{"a":0},"success":{"a":true}}')`,
					row[0], row[1], row[2]).Error)
			}
			for _, scope := range []Scope{scope, nothing, Everything()} {
				var returns []model.SaltReturn
				require.NoError(t, scope.JobReturns(tx, "returns").Select([]string{"fun", "jid", "id", model.SuccessColumn, "return", "full_ret"}).
					Where(&model.SaltReturn{JID: "1"}).Find(&returns).Error)
				require.Len(t, returns, 8)
				for _, row := range returns {
					hidden := scope.HidesReturn(row.Fun, row.ID)
					require.Equal(t, hidden, row.Return.Data == nil, "%s on %s", row.Fun, row.ID)
					require.Equal(t, hidden, row.FullRet.Data == nil, "%s on %s", row.Fun, row.ID)
					require.True(t, row.Success, "%s on %s", row.Fun, row.ID)
				}
				var failed int64
				require.NoError(t, scope.JobReturns(tx, "returns").Where(model.Failed).Count(&failed).Error)
				require.Zero(t, failed)
			}

			loads := []string{
				`{"fun":"pillar.items","id":"db1","return":{"a":"secret"}}`,
				`{"fun":["test.ping","pillar.items"],"id":"db1","return":["secret"]}`,
				`{"fun":"pillar.items","id":"web1","return":{"a":"secret"}}`,
				`{"fun":"test.ping","id":"db1","return":"secret"}`,
				`{"id":"m_master","return":{"fun":"runner.cache.pillar","return":"secret"}}`,
				`{"fun":"runner.cache.pillar","id":"m_master","return":"secret"}`,
				`{"fun":"pillar.items","id":"db1","return":{"fun":"runner.cache.pillar","a":"secret"}}`,
				`{"fun":"pillar.items","Minions":["db1"]}`,
				`["secret"]`,
			}
			for _, load := range loads {
				require.NoError(t, tx.Exec(`INSERT INTO jobs VALUES ('1', ?)`, load).Error)
			}
			find := func(scope Scope) (found int64) {
				require.NoError(t, scope.JobLoads(tx, "jobs", kind == "jsonb").Where(`"load"::text LIKE '%secret%'`).Count(&found).Error)
				return found
			}
			require.Equal(t, int64(8), find(Everything()))
			if kind == "jsonb" {
				require.Equal(t, int64(3), find(scope))
				var kept int64
				require.NoError(t, scope.JobLoads(tx, "jobs", true).Where(`"load" -> 'return' ->> 'fun' = 'runner.cache.pillar'`).Count(&kept).Error)
				require.Equal(t, int64(1), kept)
			}
		})
	}
}
