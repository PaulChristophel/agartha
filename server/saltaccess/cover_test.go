package saltaccess

import (
	"testing"

	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/stretchr/testify/require"
)

func TestCoveredTargets(t *testing.T) {
	_, err := logger.InitLogger("test")
	require.NoError(t, err)
	scope := Parse([]any{
		map[string]any{"web*": []any{".*"}},
		map[string]any{"L@db1,db2": []any{".*"}},
		map[string]any{"G@os:Debian": []any{"state.apply"}},
		map[string]any{"N@lab and not G@os:Windows": []any{"state.*"}},
		map[string]any{"mail*": []any{"test.ping"}},
	})
	for _, test := range []struct {
		expression, kind string
		sees, applies    bool
	}{
		{"web*", "compound", true, true},
		{"web1", "compound", true, true},
		{"web1", "glob", true, true},
		{"web1*", "compound", false, false},
		{"*", "glob", false, false},
		{"mail1", "compound", true, false},
		{"L@web1,db2", "compound", true, true},
		{"web1, db2", "list", true, true},
		{"L@web1,db3", "compound", false, false},
		{"L@db1,db2", "compound", true, true},
		{"web* and G@os:Ubuntu", "compound", true, true},
		{"G@os:Ubuntu and ( web* or db1 )", "compound", true, true},
		{"web* or G@os:Ubuntu", "compound", false, false},
		{"web* or db1", "compound", true, true},
		{"web* and not web3", "compound", true, true},
		{"web* not web3", "compound", true, true},
		{"not web*", "compound", false, false},
		{"not ( not web* )", "compound", false, false},
		{"G@os:Debian", "compound", false, true},
		{"os:Debian", "grain", false, true},
		{"os:Deb*", "grain", false, false},
		{"G@os:Debian or web1", "compound", false, true},
		{"N@lab  and not G@os:Windows", "compound", false, true},
		{"N@lab", "compound", false, false},
		{"lab", "nodegroup", false, false},
	} {
		target, err := ReadTarget(test.expression, test.kind)
		require.NoError(t, err, test.expression)
		require.Equal(t, test.sees, scope.SeesTarget(target), "sees %s (%s)", test.expression, test.kind)
		require.Equal(t, test.applies, scope.AppliesStatesToTarget(target), "applies to %s (%s)", test.expression, test.kind)
		require.True(t, Everything().SeesTarget(target))
		require.False(t, Everything().AppliesStatesToTarget(target))
		require.False(t, Scope{}.SeesTarget(target))
	}
	require.False(t, scope.SeesTarget(Target{}))
}

func TestReadTarget(t *testing.T) {
	for _, valid := range []string{
		"G@os:Ubuntu", `E@web\d+\.(dev|qa|prod)\.loc`, "P@os:(RedHat|Fedora|CentOS)",
		"L@minion1.example.com,minion3.domain.com or bl*.domain.com", "I@pdata:foobar", "J@pdata:^(foo|bar)$",
		"S@192.168.1.0/24", "S@10.0.0.1", "S@2001:db8::/32", "R@%foo.bar", "N@group1", "G|@os|Ubuntu", "J|@a|b",
	} {
		_, err := ReadTarget(valid, "compound")
		require.NoError(t, err, valid)
	}
	for invalid, message := range map[string]string{
		"":                 "missing",
		"web* and":         "missing",
		"or web*":          "missing",
		"( web*":           "parenthesis",
		"web* db*":         "unexpected",
		"G@os":             "needs a name and a value",
		"G|@os:Ubuntu":     "needs a name and a value",
		"S@192.168.1.1/24": "subnet",
		"S@web":            "subnet",
		"L@,":              "empty",
		"T@ssh:web":        "resources",
		"web* or M@a":      "resources",
	} {
		_, err := ReadTarget(invalid, "compound")
		require.ErrorContains(t, err, message, invalid)
	}
	_, err := ReadTarget("a", "devices")
	require.Error(t, err)
	_, err = ReadTarget("G@os:Debian", "glob")
	require.ErrorContains(t, err, "compound")
	_, err = ReadTarget("os:Red Hat", "grain")
	require.NoError(t, err)
}
