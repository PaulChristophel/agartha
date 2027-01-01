//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type rollout struct {
	run
	Steps []struct {
		State string `json:"state"`
		Run   *run   `json:"run"`
	} `json:"steps"`
}

// save creates something and returns its ID.
func (c *client) save(t *testing.T, path string, input map[string]any) uint {
	t.Helper()
	var saved struct {
		ID uint `json:"id"`
	}
	c.must(t, http.MethodPost, path, input, &saved)
	require.NotZero(t, saved.ID)
	return saved.ID
}

// saveCommand saves a job that runs a function on the minion.
func (c *client) saveCommand(t *testing.T, name, function string, args ...string) uint {
	t.Helper()
	return c.save(t, "/api/v1/saved_jobs", map[string]any{"name": name, "command": map[string]any{
		"client": "local", "async": true, "tgt": minion, "tgtType": "glob", "fun": function, "args": args,
	}})
}

// untilStep waits for the state of a step. A rollout that ends meanwhile fails the test.
func (c *client) untilStep(t *testing.T, id uint, step int, state string) rollout {
	t.Helper()
	var found rollout
	eventually(t, runLimit, fmt.Sprintf("state %q of step %d", state, step+1), func() bool {
		found = rollout{}
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d", id), nil, &found)
		require.Greater(t, len(found.Steps), step)
		if found.Steps[step].State == state {
			return true
		}
		require.Nilf(t, found.FinishedAt, "the rollout is over: %s, message %q, steps %+v", found.State, found.Message, found.Steps)
		return false
	})
	return found
}

// untilEnd waits until a rollout is over, and requires that all of its steps succeeded.
func (c *client) untilEnd(t *testing.T, id uint) rollout {
	t.Helper()
	var found rollout
	eventually(t, runLimit, "the end of the rollout", func() bool {
		found = rollout{}
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d", id), nil, &found)
		return found.FinishedAt != nil
	})
	require.Equalf(t, "succeeded", found.State, "message %q, steps %+v", found.Message, found.Steps)
	for _, step := range found.Steps {
		require.NotNil(t, step.Run)
		requireSucceeded(t, *step.Run)
	}
	return found
}

// podman starts or stops Agartha.
func podman(t *testing.T, command string) {
	t.Helper()
	podmanOn(t, "AGARTHA_E2E_CONTAINER", command)
}

// podmanOn does so with the container that a setting names, or runs a command in it.
func podmanOn(t *testing.T, container, command string, args ...string) {
	t.Helper()
	output, err := exec.CommandContext(t.Context(), "podman", append([]string{command, setting(t, container)}, args...)...).CombinedOutput()
	require.NoErrorf(t, err, "podman %s: %s", command, output)
}

func (c *client) untilReady(t *testing.T) {
	t.Helper()
	eventually(t, time.Minute, "Agartha is ready", func() bool {
		status, _ := c.call(t, http.MethodGet, "/ready", nil, nil)
		return status == http.StatusOK
	})
}

// restartRollout stops Agartha twice during a rollout: without a warning while a step runs, and in an
// orderly way while the next one waits for its approval.
func restartRollout(t *testing.T, c *client) {
	// The steps leave their names in a file on the minion, which shows whether each ran once.
	file := "/tmp/rollout-" + random(t)
	const seconds = 10
	var steps []map[string]any
	for i, command := range []string{
		fmt.Sprintf("sleep %d; echo first >> %s", seconds, file), "echo second >> " + file, "echo third >> " + file,
	} {
		steps = append(steps, map[string]any{
			"job_id":     c.saveCommand(t, fmt.Sprintf("End-to-end restart %d", i+1), "cmd.run", command),
			"time_limit": 2, "approval": i == 2,
		})
	}
	id := c.save(t, "/api/v1/saved_jobs", map[string]any{"name": "End-to-end restart", "steps": steps})
	id = c.save(t, "/api/v1/runs", map[string]any{"saved_job_id": id})

	c.untilStep(t, id, 0, "running")
	podman(t, "kill")
	// The step ends while Agartha is down.
	time.Sleep((seconds + 2) * time.Second)
	podman(t, "start")
	c.untilReady(t)
	// The session goes on, too.
	before := c.untilStep(t, id, 2, "approval")
	require.Equal(t, "succeeded", before.Steps[0].State)
	require.Equal(t, "succeeded", before.Steps[1].State)

	podman(t, "restart")
	c.untilReady(t)
	after := c.untilStep(t, id, 2, "approval")
	require.Equal(t, before.Steps, after.Steps)
	c.must(t, http.MethodPost, fmt.Sprintf("/api/v1/runs/%d/approve", id), map[string]any{"step": 2}, nil)
	c.untilEnd(t, id)

	var answer struct {
		Return []map[string]string `json:"return"`
	}
	c.must(t, http.MethodPost, "/api/v1/netapi", []map[string]any{
		{"client": "local", "tgt": minion, "fun": "cmd.run", "arg": []string{"cat " + file}},
	}, &answer)
	require.Len(t, answer.Return, 1)
	require.Equal(t, "first\nsecond\nthird", answer.Return[0][minion])
}
