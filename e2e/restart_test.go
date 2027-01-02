//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func psql(t *testing.T, statements string) string {
	t.Helper()
	output, err := exec.CommandContext(t.Context(), "podman", "exec", setting(t, "AGARTHA_E2E_DB_CONTAINER"),
		"psql", "--username", "agartha", "--dbname", "agartha", "--tuples-only", "--no-align", "--quiet",
		"--set", "ON_ERROR_STOP=1", "--command", statements).CombinedOutput()
	require.NoErrorf(t, err, "psql: %s", output)
	return strings.TrimSpace(string(output))
}

// restartWhileStarting kills Agartha after Salt got the job of a step, but before Agartha stored the
// ID of the job. The job runs, so the step must not count as failed.
func restartWhileStarting(t *testing.T, c *client) {
	file := "/tmp/starting-" + random(t)
	var steps []map[string]any
	for _, name := range []string{"first", "second"} {
		steps = append(steps, map[string]any{
			"job_id": c.saveCommand(t, "End-to-end starting: "+name, "cmd.run", "echo "+name+" >> "+file), "time_limit": 5,
		})
	}
	id := c.save(t, "/api/v1/saved_jobs", map[string]any{"name": "End-to-end starting", "steps": steps})

	// Storing the ID takes as long as the test needs.
	psql(t, `CREATE FUNCTION e2e_hold() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(300); RETURN NEW; END $$;
		CREATE TRIGGER e2e_hold BEFORE UPDATE ON job_runs FOR EACH ROW
		WHEN (OLD.state = 'starting' AND NEW.state = 'running') EXECUTE FUNCTION e2e_hold()`)
	id = c.save(t, "/api/v1/runs", map[string]any{"saved_job_id": id})
	// A playbook with a credential gets lost at the same moment.
	credential := c.save(t, "/api/v1/credentials", map[string]any{
		"name": "End-to-end starting", "kind": "secret_variables",
		"secret": map[string]any{"variables": map[string]any{"e2e_secret": c.secret}},
	})
	playbook := c.save(t, "/api/v1/playbooks", map[string]any{"name": "End-to-end starting", "content": secretPlaybook})
	playbook = c.save(t, "/api/v1/runs", map[string]any{"name": "End-to-end starting", "playbook": map[string]any{
		"playbook_id": playbook, "place": "minions", "tgt": minion, "tgtType": "glob", "credentials": []uint{credential},
	}})
	content := func() string {
		var answer struct {
			Return []map[string]string `json:"return"`
		}
		c.must(t, http.MethodPost, "/api/v1/netapi", []map[string]any{
			{"client": "local", "tgt": minion, "fun": "cmd.run", "arg": []string{"cat " + file + " 2>/dev/null || true"}},
		}, &answer)
		require.Len(t, answer.Return, 1)
		return answer.Return[0][minion]
	}
	eventually(t, time.Minute, "the minion ran the first step", func() bool { return content() == "first" })
	eventually(t, time.Minute, "Agartha stores both jobs", func() bool {
		return psql(t, `SELECT count(*) FROM pg_stat_activity WHERE wait_event = 'PgSleep'`) == "2"
	})
	podman(t, "kill")
	psql(t, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE wait_event = 'PgSleep'`)
	psql(t, `DROP TRIGGER e2e_hold ON job_runs; DROP FUNCTION e2e_hold`)
	podman(t, "start")
	c.untilReady(t)
	t.Logf("the step after the restart: %s", psql(t, fmt.Sprintf(`SELECT state, jid, planned_jid FROM job_runs WHERE parent_id = %d OR id = %d`, id, playbook)))

	eventually(t, 2*time.Minute, "the step tells that Agartha looks for its job", func() bool {
		var found rollout
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d", id), nil, &found)
		step := found.Steps[0].Run
		require.NotNil(t, step)
		require.Equalf(t, "starting", step.State, "message %q", step.Message)
		return strings.Contains(step.Message, "looks for the job in Salt's records")
	})

	c.untilEnd(t, id)
	require.Equal(t, "first\nsecond", content())
	var lost run
	c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d", playbook), nil, &lost)
	requireSucceeded(t, lost)
	require.Contains(t, string(c.result(t, lost.JID).Returns[0].Return), c.received())
}
