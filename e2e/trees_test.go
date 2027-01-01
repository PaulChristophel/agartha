//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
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
}
