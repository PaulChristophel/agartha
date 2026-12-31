package saltaccess

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRestrictCache(t *testing.T) {
	type rights struct{ fetch, flush, store bool }
	of := func(s Scope) rights { return rights{s.FetchesCache(), s.FlushesCache(), s.StoresCache()} }
	all, none := rights{true, true, true}, rights{}
	for permissions, want := range map[string]struct{ off, on rights }{
		`[]`:            {none, none},
		`["test.ping"]`: {all, rights{fetch: true}},
		// These are functions of minions, not runners.
		`["cache.flush",{"*":["cache.store"]}]`: {all, rights{fetch: true}},
		`[{"web*":[".*"]}]`:                     {none, none},
		`["@jobs","@wheel"]`:                    {none, none},
		`["@runner"]`:                           {all, all},
		`["@cache"]`:                            {none, all},
		`[{"@runner":["cache.fetch"]}]`:         {none, rights{fetch: true}},
		`[{"@runner":["cache.flush"]}]`:         {none, rights{flush: true}},
		`[{"@runner":["cache.store"]}]`:         {none, rights{store: true}},
		`[{"@cache":["flush"]}]`:                {none, rights{flush: true}},
		`[{"@runner":["cache.grains"]}]`:        {none, none},
		// Rules that depend on arguments don't count.
		`[{"@runner":[{"cache.flush":{"args":["minions/web1"]}}]}]`: {none, none},
	} {
		var decoded any
		require.NoError(t, json.Unmarshal([]byte(permissions), &decoded))
		scope := Parse(decoded)
		require.Equal(t, want.off, of(scope), "%s without the setting", permissions)
		require.Equal(t, want.on, of(scope.RestrictCache(decoded)), "%s with the setting", permissions)
		// API tokens without pillar can't read it from the cache either.
		require.False(t, scope.RestrictCache(decoded).WithoutPillar().FetchesCache(), permissions)
	}
	require.Equal(t, all, of(Everything()))

	// Who can't read all pillar needs cache.fetch.
	for permissions, want := range map[string]bool{`["test.ping"]`: false, `["test.ping",{"@runner":["cache.fetch"]}]`: true} {
		var decoded any
		require.NoError(t, json.Unmarshal([]byte(permissions), &decoded))
		require.Equal(t, want, Parse(decoded).RestrictPillar(decoded).RestrictCache(decoded).FetchesCache(), permissions)
	}
}
