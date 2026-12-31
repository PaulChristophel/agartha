package saltaccess

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsHarmless(t *testing.T) {
	for _, rule := range []string{
		"test.ping", "test.*", `test\.ping`, `test\..*`, "^test.ping$", "test[.]ping", "test", "sys.doc", "sys.*",
		"test.ping|test.version", "test.ping|sys.doc", "(test|sys).*", "(?:test.ping|sys.doc)", "test.(ping|version)",
		"test.[a-z]+", "test.+",
	} {
		require.True(t, isHarmless(rule), rule)
	}
	for _, rule := range []string{
		".*", ".+", "", "t.*", "test*", "tes", "testinfra.*", "test_custom.run", "test[a-z]*.run", "test?.x", "sysctl.get",
		"sysmod.*", "s.*", "state.apply", "cmd.run", "test.ping|cmd.run", "test.ping|testinfra.run", "(test.ping|.*)",
		"(test.)?cmd.run", "(?i)test.ping", "(?!test).*", "[a-z]+.ping", "test.ping|", "grains.items",
		strings.Repeat("(a|b|c|d|e|f|g|h|i|j|k|l)", 8),
	} {
		require.False(t, isHarmless(rule), rule)
	}
}

func TestRestrictMinions(t *testing.T) {
	for permissions, want := range map[string]struct {
		minions, jobs bool
		targets       []string
	}{
		`["test.ping"]`:                          {},
		`["test.*","sys.doc"]`:                   {},
		`[{"*":["test.ping"]}]`:                  {},
		`[{"web*":["test.*"]}]`:                  {},
		`[{"*":[{"test.echo":{"args":["x"]}}]}]`: {},
		`[]`:                                     {},
		`[""]`:                                   {},
		`["@wheel"]`:                             {},
		`[".*"]`:                                 {minions: true, jobs: true},
		`["test.ping","state.apply"]`:            {minions: true, jobs: true},
		`["test.ping|state.apply"]`:              {minions: true, jobs: true},
		`[{"*":["test.ping","grains.get"]}]`:     {minions: true, jobs: true},
		`[{"*":[{"state.apply":{"args":["x"]}}]}]`:                        {minions: true, jobs: true},
		`["test.*",{"web*":["state.apply"]}]`:                             {targets: []string{"web*"}},
		`[{"*":["test.ping"]},{"web*":["test.ping","cmd.run"]}]`:          {targets: []string{"web*"}},
		`[{"web*":["test.ping"]},{"web*":["cmd.run"]},{"db*":["sys.*"]}]`: {targets: []string{"web*"}},
		`["test.ping","@runner"]`:                                         {minions: true, jobs: true},
		`["test.ping","@jobs"]`:                                           {jobs: true},
	} {
		var decoded any
		require.NoError(t, json.Unmarshal([]byte(permissions), &decoded))
		scope := parse(t, permissions).RestrictMinions(decoded)
		require.Equal(t, want.minions, scope.AllMinions, permissions)
		require.Equal(t, want.jobs, scope.AllJobs, permissions)
		require.Equal(t, want.targets, scope.Targets, permissions)
		require.Equal(t, want.jobs || want.targets != nil, scope.SeesJobsOf("web1"), permissions)
		require.Equal(t, want.jobs, scope.SeesJobsOf("db1"), permissions)
		require.True(t, scope.AllPillar, permissions)
	}
}

// TestRestrictBoth checks that the settings don't undo each other and leave the rest.
func TestRestrictBoth(t *testing.T) {
	const permissions = `[".*","@runner"]`
	var all any
	require.NoError(t, json.Unmarshal([]byte(permissions), &all))
	require.True(t, parse(t, permissions).RestrictMinions(all).MasterCommands)

	some := []any{"test.ping", map[string]any{"web*": []any{"state.apply"}}, map[string]any{"web1": []any{"pillar.get"}}}
	for _, scope := range []Scope{Parse(some).RestrictMinions(some).RestrictPillar(some), Parse(some).RestrictPillar(some).RestrictMinions(some)} {
		require.Equal(t, []string{"web*", "web1"}, scope.Targets)
		require.Equal(t, []string{"web1"}, scope.PillarTargets)
		require.False(t, scope.Full())
	}
}
