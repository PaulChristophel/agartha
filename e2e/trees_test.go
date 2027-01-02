//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// readRoots reads what docker-compose/e2e/roots has.
func readRoots(t *testing.T, c *client) {
	type root struct {
		Saltenv string   `json:"saltenv"`
		Path    string   `json:"path"`
		Files   []string `json:"files"`
	}
	type file struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	var roots []root
	c.must(t, http.MethodGet, "/api/v1/netapi/roots/states", nil, &roots)
	require.Equal(t, []root{{Saltenv: "base", Path: "/srv/roots/states", Files: []string{"logo.bin", "motd.sls"}}}, roots)
	var copies []file
	c.must(t, http.MethodGet, "/api/v1/netapi/roots/states/file?saltenv=base&path=motd.sls", nil, &copies)
	require.Len(t, copies, 1)
	require.Equal(t, "/srv/roots/states/motd.sls", copies[0].Path)
	require.Contains(t, copies[0].Content, "file.managed")
	c.must(t, http.MethodGet, "/api/v1/netapi/roots/states/file?saltenv=base&path=logo.bin", nil, &copies)
	require.Empty(t, copies)

	c.must(t, http.MethodGet, "/api/v1/netapi/roots/pillar", nil, &roots)
	require.Equal(t, []root{{Saltenv: "base", Path: "/srv/roots/pillar", Files: []string{"e2e.sls"}}}, roots)
	c.must(t, http.MethodGet, "/api/v1/netapi/roots/pillar/file?saltenv=base&path=e2e.sls", nil, &copies)
	require.Len(t, copies, 1)
	require.Contains(t, copies[0].Content, "read-from-the-pillar-roots")
	// The README says which options of the master keep it out of the database.
	require.Equal(t, "0|0", psql(t, `SELECT
		(SELECT count(*) FROM salt_events WHERE data::text LIKE '%read-from-the-pillar-roots%'),
		(SELECT count(*) FROM salt_returns WHERE full_ret::text LIKE '%read-from-the-pillar-roots%')`))
}

func (c *client) local(t *testing.T, function string, args ...string) json.RawMessage {
	t.Helper()
	var answer struct {
		Return []map[string]json.RawMessage `json:"return"`
	}
	c.must(t, http.MethodPost, "/api/v1/netapi", []map[string]any{
		{"client": "local", "tgt": minion, "fun": function, "arg": args, "timeout": 20},
	}, &answer)
	require.Len(t, answer.Return, 1)
	return answer.Return[0][minion]
}

func applyTrees(t *testing.T, c *client) {
	const target = "/tmp/e2e-tree"
	binary := []byte{0, 1, 2, 0xff, 0xfe, '\n', 0}
	type tree struct {
		ID      uint `json:"id"`
		Version int  `json:"version"`
	}
	var states, pillar tree
	c.must(t, http.MethodPost, "/api/v1/salt_trees", map[string]any{
		"kind": "pillar", "name": "e2e", "served": true, "minions": []string{"e2e-*"},
		"changes": map[string]string{"init.sls": "text: first\n"},
	}, &pillar)
	input := map[string]any{
		"kind": "states", "name": "e2e", "served": true,
		"changes": map[string]string{
			"init.sls": "include: [.text]\n" + target + ".bin:\n  file.managed:\n    - source: salt://{{ tpldir }}/files/a.bin\n",
			"text.sls": target + ".txt:\n  file.managed:\n    - contents: {{ pillar['agartha_pillar']['e2e']['text'] }}\n",
		},
		"uploads": map[string][]byte{"files/a.bin": binary},
	}
	c.must(t, http.MethodPost, "/api/v1/salt_trees", input, &states)

	apply := func(text string) {
		t.Helper()
		// The master may take a few seconds to notice a change.
		eventually(t, runLimit, "the file with "+text, func() bool {
			var results map[string]struct {
				Result *bool `json:"result"`
			}
			answer := c.local(t, "state.apply", "agartha_states.e2e")
			if json.Unmarshal(answer, &results) != nil {
				t.Logf("state.apply: %.500s", answer)
				return false
			}
			for id, state := range results {
				require.Truef(t, state.Result != nil && *state.Result, "%s failed: %s", id, answer)
			}
			var found string
			require.NoError(t, json.Unmarshal(c.local(t, "cmd.run", "cat "+target+".txt"), &found))
			return found == text
		})
	}
	apply("first")
	var hash string
	require.NoError(t, json.Unmarshal(c.local(t, "hashutil.digest_file", target+".bin", "sha256"), &hash))
	require.Equal(t, fmt.Sprintf("%x", sha256.Sum256(binary)), hash)

	// Changes reach the minion, both of pillar and of states.
	c.must(t, http.MethodPut, fmt.Sprintf("/api/v1/salt_trees/%d", pillar.ID), map[string]any{
		"version": 1, "served": true, "minions": []string{minion}, "changes": map[string]string{"init.sls": "text: second\n"},
	}, &pillar)
	require.Equal(t, 2, pillar.Version)
	apply("second")
	c.must(t, http.MethodPut, fmt.Sprintf("/api/v1/salt_trees/%d", states.ID), map[string]any{
		"version": 1, "served": true, "changes": map[string]string{"text.sls": target + ".txt:\n  file.managed:\n    - contents: third\n"},
	}, &states)
	apply("third")

	assignStates(t, c)
	chooseMinions(t, c)
}

// chooseMinions gives the minion pillar and states with each kind of target, and in two environments.
func chooseMinions(t *testing.T, c *client) {
	type object struct {
		ID uint `json:"id"`
	}
	var created []string
	create := func(kind, name, saltenv, content string, minions []string, inventories ...uint) {
		t.Helper()
		var tree object
		c.must(t, http.MethodPost, "/api/v1/salt_trees", map[string]any{
			"kind": kind, "name": name, "saltenv": saltenv, "served": true, "minions": minions, "inventories": inventories,
			"changes": map[string]string{"init.sls": content},
		}, &tree)
		created = append(created, fmt.Sprintf("/api/v1/salt_trees/%d", tree.ID))
	}
	inventory := func(tgtType, tgt string) uint {
		t.Helper()
		var stored object
		c.must(t, http.MethodPost, "/api/v1/inventories", map[string]any{"name": "e2e " + tgtType, "tgt": tgt, "tgtType": tgtType}, &stored)
		created = append(created, fmt.Sprintf("/api/v1/inventories/%d", stored.ID))
		return stored.ID
	}
	defer func() {
		for _, path := range created {
			c.must(t, http.MethodDelete, path, nil, nil)
		}
	}()
	written := func(saltenv string) map[string]map[string]any {
		t.Helper()
		call := map[string]any{"client": "local", "tgt": minion, "fun": "pillar.items", "timeout": 20}
		if saltenv != "" {
			call["kwarg"] = map[string]string{"pillarenv": saltenv}
		}
		var answer struct {
			Return []map[string]struct {
				Written map[string]map[string]any `json:"agartha_pillar"`
			} `json:"return"`
		}
		c.must(t, http.MethodPost, "/api/v1/netapi", []any{call}, &answer)
		return answer.Return[0][minion].Written
	}

	const no = "no-"
	want := []string{}
	for name, target := range map[string]string{
		"glob": "e2e-min*", "list": "L@other,e2e-minion", "pcre": `E@e2e-\w+`, "grain": "G@id:e2e-*", "grain-pcre": "P@id:^e2e-(a|minion)$",
		"subnet": "S@10.1.2.0/24", "nodegroup": "N@e2e-group", "compound": "G@kernel:Linux and ( web* or e2e-* ) and not db1",
		no + "grain": "G@kernel:Plan9", no + "subnet": "S@192.0.2.0/24", no + "compound": "e2e-* and not N@e2e-group", no + "range": "R@%none",
	} {
		create("pillar", "by-"+name, "base", "a: 1\n", []string{target})
		if name[:min(len(name), len(no))] != no {
			want = append(want, "by-"+name)
		}
	}
	create("pillar", "by-inventory", "base", "a: 1\n", nil, inventory("grain", "id:e2e-minion"))
	create("pillar", "envs", "base", "who: base\nonly: base\n", []string{minion})
	create("pillar", "envs", "dev", "who: dev\n", []string{minion})
	got := written("")
	names := slices.Collect(maps.Keys(got))
	require.Subset(t, names, append(want, "by-inventory"))
	for _, name := range names {
		require.NotContains(t, name, "by-"+no)
	}
	require.Equal(t, map[string]any{"who": "dev", "only": "base"}, got["envs"])
	require.Equal(t, map[string]map[string]any{"envs": {"who": "dev"}}, written("dev"))
	require.Equal(t, map[string]any{"who": "base", "only": "base"}, written("base")["envs"])

	// States see the pillar of the minion and the nodegroups of the master.
	c.local(t, "saltutil.refresh_pillar", "wait=True")
	nothing := "a:\n  test.nop: []\n"
	create("states", "by-pillar", "base", nothing, []string{"I@agartha_pillar:envs:who:dev"})
	create("states", "by-pillar-pcre", "base", nothing, []string{"J@agartha_pillar:envs:who:^(dev|qa)$"})
	create("states", "by-grain", "base", nothing, []string{"G@kernel:Linux"})
	create("states", "by-inventory", "base", nothing, nil, inventory("nodegroup", "e2e-group"))
	create("states", "by-no-pillar", "base", nothing, []string{"I@agartha_pillar:envs:who:prod"})
	eventually(t, runLimit, "the states that were chosen", func() bool {
		var top map[string][]string
		if json.Unmarshal(c.local(t, "state.show_top"), &top) != nil || len(top["base"]) < 4 {
			return false
		}
		require.ElementsMatch(t, []string{
			"agartha_states.by-pillar", "agartha_states.by-pillar-pcre", "agartha_states.by-grain", "agartha_states.by-inventory",
		}, top["base"])
		return true
	})
}

// assignStates puts states into the highstate of the minion, in an environment that only Agartha has.
func assignStates(t *testing.T, c *client) {
	const target = "/tmp/e2e-highstate"
	var tree struct {
		ID uint `json:"id"`
	}
	state := func(text string) map[string]string {
		return map[string]string{"init.sls": target + ":\n  file.managed:\n    - contents: " + text + "\n"}
	}
	c.must(t, http.MethodPost, "/api/v1/salt_trees", map[string]any{
		"kind": "states", "name": "e2e", "saltenv": "dev", "served": true, "minions": []string{"e2e-*"}, "changes": state("dev"),
	}, &tree)
	// The one in base has the same name, and isn't part of the highstate.
	eventually(t, runLimit, "a highstate with the states", func() bool {
		var results map[string]struct {
			SLS    string `json:"__sls__"`
			Result *bool  `json:"result"`
		}
		answer := c.local(t, "state.highstate")
		if json.Unmarshal(answer, &results) != nil || len(results) != 1 {
			t.Logf("state.highstate: %.500s", answer)
			return false
		}
		for _, state := range results {
			if state.SLS != "agartha_states.e2e" {
				t.Logf("state.highstate: %.500s", answer)
				return false
			}
			require.Truef(t, state.Result != nil && *state.Result, "%s", answer)
		}
		return true
	})
	var found string
	require.NoError(t, json.Unmarshal(c.local(t, "cmd.run", "cat "+target), &found))
	require.Equal(t, "dev", found)
	require.Contains(t, string(c.local(t, "state.show_top")), `"dev"`)

	// Without minions, it is out of the highstate at once.
	c.must(t, http.MethodPut, fmt.Sprintf("/api/v1/salt_trees/%d", tree.ID), map[string]any{"version": 1, "served": true}, nil)
	require.NotContains(t, string(c.local(t, "state.show_top")), "agartha_states")
}
