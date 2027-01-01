//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// state is what TestBeforeUpdate saved with the last release.
type state struct {
	// Cookies are those of the session, in which people go on working after the update.
	Cookies []*http.Cookie `json:"cookies"`
	// Answers are what the last release answered, by path.
	Answers  map[string]any `json:"answers"`
	Rollout  uint           `json:"rollout"`
	Schedule uint           `json:"schedule"`
}

// TestBeforeUpdate saves things with the last release. It runs on its own before the update, and can
// only use what that release has. It needs no Salt.
func TestBeforeUpdate(t *testing.T) {
	c := newClient(t)
	c.signInLocally(t)

	team := c.save(t, "/api/v1/teams", map[string]any{"name": "Before the update", "description": "A team", "groups": []string{"web"}})
	inventory := c.save(t, "/api/v1/inventories", map[string]any{
		"name": "Before the update", "description": "All minions", "tgt": "e2e-*", "tgtType": "glob", "shared": true,
	})
	credential := c.save(t, "/api/v1/credentials", map[string]any{
		"name": "Before the update", "kind": "secret_variables",
		"secret": map[string]any{"variables": map[string]any{"e2e_secret": c.secret}},
	})
	playbook := c.save(t, "/api/v1/playbooks", map[string]any{"name": "Before the update", "content": secretPlaybook})
	command := c.saveCommand(t, "Before the update: command", "test.echo", "from before the update")
	job := c.save(t, "/api/v1/saved_jobs", map[string]any{"name": "Before the update: playbook", "playbook": map[string]any{
		"playbook_id": playbook, "place": "minions", "tgt": minion, "tgtType": "glob", "credentials": []uint{credential},
	}})
	saved := state{Answers: map[string]any{}}
	saved.Rollout = c.save(t, "/api/v1/saved_jobs", map[string]any{"name": "Before the update: rollout", "steps": []map[string]any{
		{"job_id": command, "time_limit": 2}, {"job_id": job, "time_limit": 3, "approval": true},
	}})
	// Not due during the test, which starts it by hand.
	saved.Schedule = c.save(t, "/api/v1/schedules", map[string]any{
		"job_id": command, "run_at": time.Now().AddDate(1, 0, 0).UTC().Truncate(time.Second), "time_zone": "Europe/Berlin",
		"enabled": true, "time_limit": 2, "notify": "never",
	})

	for _, path := range []string{
		"/api/v1/credentials", "/api/v1/preferences",
		fmt.Sprintf("/api/v1/teams/%d", team), fmt.Sprintf("/api/v1/inventories/%d", inventory),
		fmt.Sprintf("/api/v1/playbooks/%d", playbook), fmt.Sprintf("/api/v1/schedules/%d", saved.Schedule),
		fmt.Sprintf("/api/v1/saved_jobs/%d", command), fmt.Sprintf("/api/v1/saved_jobs/%d", job),
		fmt.Sprintf("/api/v1/saved_jobs/%d", saved.Rollout),
	} {
		var answer any
		c.must(t, http.MethodGet, path, nil, &answer)
		saved.Answers[path] = answer
	}
	address, err := url.Parse(c.address)
	require.NoError(t, err)
	saved.Cookies = c.http.Jar.Cookies(address)
	encoded, err := json.Marshal(saved)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(setting(t, "AGARTHA_E2E_STATE"), encoded, 0o600))
}

// afterUpdate reads and runs what TestBeforeUpdate saved.
func afterUpdate(t *testing.T, c *client) {
	encoded, err := os.ReadFile(setting(t, "AGARTHA_E2E_STATE"))
	require.NoError(t, err)
	var saved state
	require.NoError(t, json.Unmarshal(encoded, &saved))
	require.NotEmpty(t, saved.Answers)

	address, err := url.Parse(c.address)
	require.NoError(t, err)
	old := newClient(t)
	old.http.Jar.SetCookies(address, saved.Cookies)
	for path, before := range saved.Answers {
		var after any
		old.must(t, http.MethodGet, path, nil, &after)
		requireKept(t, path, before, after)
	}

	id := c.save(t, "/api/v1/runs", map[string]any{"saved_job_id": saved.Rollout})
	c.untilStep(t, id, 1, "approval")
	c.must(t, http.MethodPost, fmt.Sprintf("/api/v1/runs/%d/approve", id), map[string]any{"step": 1}, nil)
	done := c.untilEnd(t, id)
	// Agartha could decrypt the credential.
	require.Contains(t, string(c.result(t, done.Steps[1].Run.JID).Returns[0].Return), c.received())

	c.must(t, http.MethodPost, fmt.Sprintf("/api/v1/schedules/%d/run", saved.Schedule), nil, nil)
	var schedule struct {
		LastRun *run `json:"last_run"`
	}
	eventually(t, runLimit, "the end of the scheduled job", func() bool {
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/schedules/%d", saved.Schedule), nil, &schedule)
		return schedule.LastRun != nil && schedule.LastRun.FinishedAt != nil
	})
	requireSucceeded(t, *schedule.LastRun)
}

// requireKept requires that an answer still has all that it had before the update. There can be more.
func requireKept(t *testing.T, path string, before, after any) {
	t.Helper()
	switch before := before.(type) {
	case nil:
		// A new version may say "empty" in another way.
		require.Emptyf(t, after, "%s was empty", path)
	case map[string]any:
		object, ok := after.(map[string]any)
		require.Truef(t, ok, "%s was an object and is %v", path, after)
		for key, value := range before {
			requireKept(t, path+" "+key, value, object[key])
		}
	case []any:
		list, ok := after.([]any)
		require.Truef(t, ok, "%s was a list and is %v", path, after)
		if path == "/api/v1/credentials" {
			// The tests before this one added some.
			for _, item := range before {
				requireKept(t, path+" item", item, withID(list, item.(map[string]any)["id"]))
			}
			return
		}
		require.Lenf(t, list, len(before), "%s", path)
		for i := range before {
			requireKept(t, fmt.Sprintf("%s %d", path, i), before[i], list[i])
		}
	default:
		require.Equalf(t, before, after, "%s", path)
	}
}

func withID(list []any, id any) any {
	for _, item := range list {
		if object, ok := item.(map[string]any); ok && object["id"] == id {
			return object
		}
	}
	return nil
}
