package saltaccess

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func restricted(t *testing.T, permissions string) Scope {
	t.Helper()
	scope := parse(t, permissions)
	var decoded any
	require.NoError(t, json.Unmarshal([]byte(permissions), &decoded))
	return scope.RestrictPillar(decoded)
}

func TestPillarFollowsMinionsWithoutRestriction(t *testing.T) {
	for _, permissions := range []string{`["test.ping"]`, `[{"web*":["test.ping"]}]`, `["@runner"]`} {
		scope := parse(t, permissions)
		require.True(t, scope.AllPillar, permissions)
		require.True(t, scope.SeesPillarOf("web1"), permissions)
		require.False(t, scope.HidesReturn("pillar.items", "web1"), permissions)
	}
	require.True(t, Everything().AllPillar)
	require.False(t, Scope{}.SeesPillarOf("web1"))
}

func TestRestrictPillar(t *testing.T) {
	for permissions, want := range map[string]struct {
		all     bool
		targets []string
		seen    []string
	}{
		// Functions without a target.
		`["test.ping"]`:                    {},
		`["test.*","state.apply"]`:         {},
		`[".*"]`:                           {all: true},
		`["pillar.*"]`:                     {all: true},
		`["pillar.items"]`:                 {all: true},
		`["pillar.get"]`:                   {all: true},
		`["pillar"]`:                       {all: true}, // Salt only ties the start.
		`["pillar.(ls|keys)"]`:             {},
		`["pillar.ls","pillar.obfuscate"]`: {},
		`["saltutil.refresh_pillar"]`:      {},
		`["(?!pillar).*"]`:                 {}, // Only Python can read this one.
		`[""]`:                             {},
		`[{"*":["test.ping"]}]`:            {},
		`[{"*":["pillar.item"]}]`:          {all: true},
		`[{"*":[{"pillar.get":{"args":["role"]}}]}]`: {}, // Agartha can't limit it to some keys.
		// Targets.
		`["test.ping",{"web*":["pillar.*"]}]`:                 {targets: []string{"web*"}, seen: []string{"web1", "web2"}},
		`[{"web*":["test.*"]},{"web*":["pillar.items"]}]`:     {targets: []string{"web*"}, seen: []string{"web1", "web2"}},
		`[{"web*":["test.*"]},{"web1":[".*"]}]`:               {targets: []string{"web1"}, seen: []string{"web1"}},
		`[{"web* and not web2":["pillar.get"]}]`:              {targets: []string{"web* and not web2"}, seen: []string{"web1"}},
		`[{"G@os:Debian":["pillar.*"]}]`:                      {},
		`[{"web1":["pillar.*"],"*":["pillar.*"]}]`:            {}, // Salt ignores several keys.
		`[{"web*":["pillar.*"]},{"*":["test.ping"]},"@jobs"]`: {targets: []string{"web*"}, seen: []string{"web1", "web2"}},
		// Runners.
		`["@runner"]`:                          {all: true},
		`["@jobs"]`:                            {},
		`["@wheel"]`:                           {},
		`[{"@runner":["cache.grains"]}]`:       {},
		`[{"@runner":["cache.pillar"]}]`:       {all: true},
		`[{"@runner":["pillar.show_pillar"]}]`: {all: true},
		`[{"@runner":["pillar.items"]}]`:       {},
		`[{"@pillar":["show_pillar"]}]`:        {all: true},
	} {
		scope := restricted(t, permissions)
		require.Equal(t, want.all, scope.AllPillar, permissions)
		require.Equal(t, want.targets, scope.PillarTargets, permissions)
		var seen []string
		for _, id := range []string{"web1", "web2", "db1"} {
			if scope.SeesPillarOf(id) {
				require.True(t, scope.SeesPillarOf(id+":dev"), permissions)
				seen = append(seen, id)
			}
		}
		if !want.all {
			require.Equal(t, want.seen, seen, permissions)
		}
	}
}

func TestRestrictPillarKeepsMinions(t *testing.T) {
	scope := restricted(t, `["test.ping"]`)
	require.True(t, scope.Full())
	require.False(t, scope.WithoutPillar().AllPillar)
	require.False(t, Everything().WithoutPillar().SeesPillarOf("web1"))
}

func TestHidesReturn(t *testing.T) {
	scope := restricted(t, `["test.ping",{"web*":["pillar.*"]}]`)
	for fun, want := range map[string][2]bool{
		"pillar.items":                 {false, true},
		"pillar.get":                   {false, true},
		"{test.ping,pillar.items}":     {false, true},
		"{pillar.raw,test.ping}":       {false, true},
		"test.ping":                    {false, false},
		"state.apply":                  {false, false},
		"saltutil.refresh_pillar":      {false, false},
		"wheel.pillar_roots.read":      {true, true},
		"wheel.file_roots.read":        {false, false},
		"wheel.key.list_all":           {false, false},
		"runner.pillar.show_pillar":    {true, true},
		"runner.cache.pillar":          {true, true},
		"runner.cache.grains":          {false, false},
		"runner.jobs.list_jobs_filter": {false, false},
	} {
		require.Equal(t, want, [2]bool{scope.HidesReturn(fun, "web1"), scope.HidesReturn(fun, "db1")}, fun)
	}
}

func TestHidePillar(t *testing.T) {
	scope := restricted(t, `["test.ping",{"web*":["pillar.*"]}]`)
	for load, hidden := range map[string]bool{
		`{"fun":"pillar.items","id":"db1","return":{"a":"secret"}}`:                                              true,
		`{"fun":["test.ping","pillar.items"],"id":"db1","return":["secret"]}`:                                    true,
		`{"fun":"pillar.items","id":"web1","return":{"a":"secret"}}`:                                             false,
		`{"fun":"test.ping","id":"db1","return":"secret"}`:                                                       false,
		`{"id":"m_master","return":{"fun":"runner.cache.pillar","return":"secret"}}`:                             true,
		`{"id":"m_master","return":{"fun":"wheel.pillar_roots.read","return":"secret"}}`:                         true,
		`{"fun":"runner.cache.pillar","id":"m_master","return":{"fun":"runner.cache.pillar","return":"secret"}}`: true,
		`{"fun":"runner.cache.pillar","id":"m_master","return":"secret"}`:                                        true,
		// The pillar itself can look like the return of a runner.
		`{"fun":"pillar.items","id":"db1","return":{"fun":"runner.cache.pillar","a":"secret"}}`: true,
	} {
		var decoded any
		require.NoError(t, json.Unmarshal([]byte(load), &decoded))
		scope.HidePillar(decoded)
		after, err := json.Marshal(decoded)
		require.NoError(t, err)
		if hidden {
			require.NotContains(t, string(after), "secret", load)
		} else {
			require.JSONEq(t, load, string(after))
		}
		// Without the restriction, nothing changes.
		require.NoError(t, json.Unmarshal([]byte(load), &decoded))
		Everything().HidePillar(decoded)
		after, err = json.Marshal(decoded)
		require.NoError(t, err)
		require.JSONEq(t, load, string(after))
	}
	scope.HidePillar(nil)
	scope.HidePillar(map[string]any{"fun": "pillar.items"})
}
