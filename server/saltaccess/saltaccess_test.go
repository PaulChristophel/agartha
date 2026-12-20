package saltaccess

import (
	"encoding/json"
	"testing"

	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func parse(t *testing.T, permissions string) Scope {
	t.Helper()
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	var decoded any
	require.NoError(t, json.Unmarshal([]byte(permissions), &decoded))
	return Parse(decoded)
}

func TestParse(t *testing.T) {
	for permissions, want := range map[string]struct{ minions, jobs bool }{
		`[]`:                             {},
		`{}`:                             {},
		`[""]`:                           {},
		`[".*"]`:                         {true, true},
		`["test.ping"]`:                  {true, true},
		`[{"*":["test.ping"]}]`:          {true, true},
		`[{"*":[]}]`:                     {},
		`[{"web*":[".*"]}]`:              {},
		`["@wheel"]`:                     {},
		`["@jobs"]`:                      {false, true},
		`["@runner"]`:                    {true, true},
		`[{"@runner":["jobs.*"]}]`:       {false, true},
		`[{"@jobs":["active"]}]`:         {},
		`[{"@runner":["cache.grains"]}]`: {},
		`[{"@runner":["cache.*"]}]`:      {true, false},
		`[{"@runner":[{"jobs.*":{"args":["x"]}}]}]`: {},
		`[{"a":["test.ping"],"*":["test.ping"]}]`:   {},
	} {
		scope := parse(t, permissions)
		require.Equal(t, want.minions, scope.AllMinions, permissions)
		require.Equal(t, want.jobs, scope.AllJobs, permissions)
	}
}

func TestMasterCommands(t *testing.T) {
	for permissions, want := range map[string]bool{
		`[".*","@runner"]`:                              true,
		`["cmd.*","@salt"]`:                             true,
		`[{"*":["cmd.*"]},"@runner"]`:                   true,
		`[".*",{"@runner":["salt.cmd"]}]`:               true,
		`[".*",{"@runner":["jobs.*","salt.*"]}]`:        true,
		`[".*",{"@salt":["cmd"]}]`:                      true,
		`["@runner"]`:                                   false,
		`["test.*","@runner"]`:                          false,
		`[{"*":["test.ping"]},"@runner"]`:               false,
		`[{"web*":[".*"]},"@runner"]`:                   false,
		`[".*"]`:                                        false,
		`[{"*":[".*"]}]`:                                false,
		`["salt.cmd"]`:                                  false,
		`[".*","@wheel","@jobs"]`:                       false,
		`[".*",{"@runner":["salt.execute"]}]`:           false,
		`[".*",{"@runner":[{"salt.cmd":{"args":[]}}]}]`: false,
	} {
		require.Equal(t, want, parse(t, permissions).MasterCommands, permissions)
	}
}

func TestTargets(t *testing.T) {
	ids := []string{"web1", "web2.example.com", "db1", "db2", "other"}
	for expression, want := range map[string][]string{
		"web*":                       {"web1", "web2.example.com"},
		"web?":                       {"web1"},
		"web2.example?com":           {"web2.example.com"},
		"web1":                       {"web1"},
		"web":                        nil,
		"db[!2]":                     {"db1"},
		"L@web1,db2,":                {"web1", "db2"},
		"E@web":                      {"web1", "web2.example.com"},
		`E@(web|db)\d$`:              {"web1", "db1", "db2"},
		"web1 or db*":                {"web1", "db1", "db2"},
		"db* and not db1":            {"db2"},
		"db* not db1":                {"db2"},
		"not ( web* or db* )":        {"other"},
		"web1 or db* and not E@.*1$": {"web1", "db2"},
		// Salt would match these, or fails itself.
		"G@os:Debian":             nil,
		"not G@os:Debian":         nil,
		"web1 or N@group":         nil,
		"R@all":                   nil,
		"ldap(OU=web,DC=example)": nil,
		"L@,":                     nil,
		`E@web\b`:                 nil,
		"E@(?i)WEB":               nil,
		"E@web(":                  nil,
		"db[^1]":                  nil,
		"web1 db1":                nil,
		"or web1":                 nil,
		"web1 and":                nil,
		"( web1":                  nil,
		"web1 )":                  nil,
		"not not web1":            nil,
	} {
		encoded, err := json.Marshal([]any{map[string]any{expression: []string{"test.ping"}}})
		require.NoError(t, err)
		scope := parse(t, string(encoded))
		require.False(t, scope.AllMinions || scope.AllJobs, expression)
		var seen []string
		for _, id := range ids {
			if scope.SeesJobsOf(id) {
				seen = append(seen, id)
			}
		}
		require.Equal(t, want, seen, expression)
	}
}

func TestEmptyScopeSeesNothing(t *testing.T) {
	sql, args := Scope{}.minions.sql("id")
	require.Equal(t, "FALSE", sql)
	require.Empty(t, args)
	require.False(t, Scope{}.SeesJobsOf("web1"))
}

func TestHideMinions(t *testing.T) {
	scope := parse(t, `[{"web*":["test.*"]},{"db1":["test.*"]}]`)
	load := map[string]any{"Minions": []any{"web1", "db1", "db2"}, "tgt": []any{"db2", "web1"}, "fun": "test.ping"}
	scope.HideMinions(load)
	require.Equal(t, map[string]any{"Minions": []any{"web1", "db1"}, "tgt": []any{"web1"}, "fun": "test.ping"}, load)
	Everything().HideMinions(load)
	require.Len(t, load["Minions"], 2)
}
