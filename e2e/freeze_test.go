//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// with returns a client without a session, which sends a header instead.
func (c *client) with(name, value string) *client {
	return &client{
		address: c.address, secret: c.secret, header: http.Header{name: {value}},
		http: &http.Client{Timeout: c.http.Timeout},
	}
}

// clock returns the time of Agartha in whole seconds. The clock of the containers can differ.
func (c *client) clock(t *testing.T) time.Time {
	t.Helper()
	now, err := http.ParseTime(c.must(t, http.MethodGet, "/ready", nil, nil).Get("Date"))
	require.NoError(t, err)
	return now
}

// freezeChanges holds back what a schedule, a webhook, an API token and a rollout start during a change
// freeze, but not what someone starts by hand. Everything else runs once when the freeze ends.
func freezeChanges(t *testing.T, c *client) {
	const name = "End-to-end freeze"
	file := "/tmp/freeze-" + random(t)
	save := func(text, command string) uint {
		return c.saveCommand(t, name+": "+text, "cmd.run", command+"echo "+text+" >> "+file)
	}
	schedule := func(job uint, more map[string]any) map[string]any {
		more["job_id"], more["time_zone"], more["enabled"], more["time_limit"], more["notify"] = job, "UTC", true, 5, "never"
		return more
	}
	// lastRun returns the last run of a schedule, or an empty one.
	lastRun := func(id uint) run {
		var found struct {
			LastRun *run `json:"last_run"`
		}
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/schedules/%d", id), nil, &found)
		if found.LastRun == nil {
			return run{}
		}
		return *found.LastRun
	}

	pushed := save("pushed", "")
	var webhook struct {
		ID      uint `json:"id"`
		Webhook struct {
			Path   string `json:"path"`
			Secret string `json:"secret"`
		} `json:"webhook"`
	}
	c.must(t, http.MethodPost, "/api/v1/schedules", schedule(pushed, map[string]any{"webhook": map[string]any{"event": "push"}}), &webhook)
	git := c.with("X-Gitlab-Token", webhook.Webhook.Secret)
	var received struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	push := map[string]any{"object_kind": "push", "ref": "refs/heads/main", "after": strings.Repeat("a", 40)}

	byToken := map[string]any{"saved_job_id": save("token", "")}
	var token struct {
		Token string `json:"token"`
	}
	c.must(t, http.MethodPost, "/api/v1/tokens", map[string]any{
		"name": name, "days": 1, "access": "run", "saved_job_ids": []any{byToken["saved_job_id"]},
	}, &token)
	robot := c.with("Authorization", "Bearer "+token.Token)

	// The freeze begins while the first step runs.
	steps := []map[string]any{
		{"job_id": save("first", "sleep 15; "), "time_limit": 5},
		{"job_id": save("second", ""), "time_limit": 5},
	}
	rollout := c.save(t, "/api/v1/saved_jobs", map[string]any{"name": name, "steps": steps})
	rollout = c.save(t, "/api/v1/runs", map[string]any{"saved_job_id": rollout})
	c.untilStep(t, rollout, 0, "running")
	// Rounded up, so that the rollout is older than the freeze.
	starts := c.clock(t).Add(time.Second)
	freeze := map[string]any{
		"name": name, "enabled": true, "starts_at": starts, "ends_at": starts.Add(time.Hour), "time_zone": "UTC", "skip": false, "exempt_jobs": []uint{},
	}
	path := fmt.Sprintf("/api/v1/freezes/%d", c.save(t, "/api/v1/freezes", freeze))
	// Later tests must not wait for it.
	defer func() { c.call(t, http.MethodDelete, path, nil, nil) }()
	eventually(t, time.Minute, "the start of the freeze", func() bool {
		var freezes []struct {
			Active bool `json:"active"`
		}
		c.must(t, http.MethodGet, "/api/v1/freezes", nil, &freezes)
		require.Len(t, freezes, 1)
		return freezes[0].Active
	})

	git.must(t, http.MethodPost, webhook.Webhook.Path, push, &received)
	require.Equal(t, "queued", received.Status)
	require.Contains(t, received.Message, name)
	held := map[string]uint{"webhook": lastRun(webhook.ID).ID}
	var started run
	robot.must(t, http.MethodPost, "/api/v1/runs", byToken, &started)
	held["token"] = started.ID
	timed := c.save(t, "/api/v1/schedules", schedule(save("scheduled", ""), map[string]any{"run_at": c.clock(t).Add(3 * time.Second)}))
	eventually(t, time.Minute, "the run of the schedule", func() bool {
		held["schedule"] = lastRun(timed).ID
		return held["schedule"] != 0
	})
	step := c.untilStep(t, rollout, 1, "queued").Steps[1]
	require.NotNil(t, step.Run)
	held["step"] = step.Run.ID

	byHand := c.save(t, "/api/v1/runs", map[string]any{"saved_job_id": save("hand", "")})
	// finished waits for the end of a run.
	finished := func(id uint) {
		t.Helper()
		var found run
		eventually(t, runLimit, fmt.Sprintf("the end of run %d", id), func() bool {
			found = run{}
			c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d", id), nil, &found)
			return found.FinishedAt != nil
		})
		requireSucceeded(t, found)
	}
	finished(byHand)
	// Agartha looks at the queue every 10 seconds.
	time.Sleep(12 * time.Second)
	for what, id := range held {
		var found run
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d", id), nil, &found)
		require.Equalf(t, "queued", found.State, "%s: %s", what, found.Message)
		require.Containsf(t, found.Message, name, "%s", what)
	}
	require.Equal(t, "first\nhand", c.read(t, file))

	// From now on, nothing new waits. What waits already still does, until the freeze runs out.
	freeze["skip"] = true
	c.must(t, http.MethodPut, path, freeze, nil)
	status, _ := robot.call(t, http.MethodPost, "/api/v1/runs", byToken, nil)
	require.Equal(t, http.StatusConflict, status)
	git.must(t, http.MethodPost, webhook.Webhook.Path, push, &received)
	require.Equal(t, "skipped", received.Status)
	require.Equal(t, "missed", lastRun(webhook.ID).State)
	require.Equal(t, "first\nhand", c.read(t, file))

	freeze["ends_at"] = c.clock(t).Add(3 * time.Second)
	c.must(t, http.MethodPut, path, freeze, nil)
	for _, id := range held {
		finished(id)
	}
	c.untilEnd(t, rollout)
	// The held ones start in any order, and each of them once.
	require.ElementsMatch(t, []string{"first", "hand", "second", "pushed", "token", "scheduled"}, strings.Split(c.read(t, file), "\n"))
}
