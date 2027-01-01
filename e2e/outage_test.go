//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	saltAPI    = "AGARTHA_E2E_SALT_API_CONTAINER"
	saltMaster = "AGARTHA_E2E_SALT_MASTER_CONTAINER"
	database   = "AGARTHA_E2E_DB_CONTAINER"
)

// read returns what a file on the minion has, or nothing without the file.
func (c *client) read(t *testing.T, file string) string {
	t.Helper()
	var answer struct {
		Return []map[string]string `json:"return"`
	}
	c.must(t, http.MethodPost, "/api/v1/netapi", []map[string]any{
		{"client": "local", "tgt": minion, "fun": "cmd.run", "arg": []string{"cat " + file + " 2>/dev/null || true"}},
	}, &answer)
	require.Len(t, answer.Return, 1)
	return answer.Return[0][minion]
}

// loseAnswer stops salt-api after the master got the job of a step, but before salt-api answered. The
// job runs, so the step must not count as failed.
func loseAnswer(t *testing.T, c *client) {
	file := "/tmp/answer-" + random(t)
	var steps []map[string]any
	for _, name := range []string{"first", "second"} {
		steps = append(steps, map[string]any{
			"job_id": c.saveCommand(t, "End-to-end answer: "+name, "cmd.run", "echo "+name+" >> "+file), "time_limit": 5,
		})
	}
	id := c.save(t, "/api/v1/saved_jobs", map[string]any{"name": "End-to-end answer", "steps": steps})

	// The master stores a job before it sends it to the minions. That takes as long as the test needs.
	psql(t, fmt.Sprintf(`CREATE TABLE e2e_held (job text);
		INSERT INTO e2e_held VALUES ('first');
		CREATE FUNCTION e2e_hold() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			WHILE EXISTS (SELECT FROM e2e_held) LOOP PERFORM pg_sleep(0.2); END LOOP;
			RETURN NEW;
		END $$;
		CREATE TRIGGER e2e_hold BEFORE INSERT ON jids FOR EACH ROW
		WHEN (NEW.load::text LIKE '%%echo first >> %s%%') EXECUTE FUNCTION e2e_hold()`, file))
	id = c.save(t, "/api/v1/runs", map[string]any{"saved_job_id": id})
	eventually(t, time.Minute, "the master stores the job", func() bool {
		return psql(t, `SELECT count(*) FROM pg_stat_activity WHERE wait_event = 'PgSleep'`) == "1"
	})
	podmanOn(t, saltAPI, "kill")
	podmanOn(t, saltAPI, "start")
	signIn(t, c)
	var found rollout
	c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d", id), nil, &found)
	require.NotNil(t, found.Steps[0].Run)
	// It may run already, because Salt announces a job before it stores it.
	require.Nilf(t, found.Steps[0].Run.FinishedAt, "%s, message %q", found.Steps[0].Run.State, found.Steps[0].Run.Message)
	require.Empty(t, c.read(t, file))

	psql(t, `DELETE FROM e2e_held`)
	c.untilEnd(t, id)
	require.Equal(t, "first\nsecond", c.read(t, file))
	psql(t, `DROP TRIGGER e2e_hold ON jids; DROP FUNCTION e2e_hold; DROP TABLE e2e_held`)
}

// restartOthers restarts everything that Agartha needs while a step of a rollout runs.
func restartOthers(t *testing.T, c *client) {
	file := "/tmp/outage-" + random(t)
	var steps []map[string]any
	for i, command := range []string{"sleep 30; echo first >> " + file, "echo second >> " + file} {
		steps = append(steps, map[string]any{
			"job_id":     c.saveCommand(t, fmt.Sprintf("End-to-end outage %d", i+1), "cmd.run", command),
			"time_limit": 5, "approval": i == 1,
		})
	}
	id := c.save(t, "/api/v1/saved_jobs", map[string]any{"name": "End-to-end outage", "steps": steps})
	id = c.save(t, "/api/v1/runs", map[string]any{"saved_job_id": id})
	c.untilStep(t, id, 0, "running")

	podmanOn(t, database, "restart")
	podmanOn(t, saltAPI, "kill")
	podmanOn(t, saltMaster, "exec", "sh", "-c", "kill $(cat /var/run/salt-master.pid)")
	podmanOn(t, saltAPI, "start")
	c.untilReady(t)
	c.untilStep(t, id, 1, "approval")
	signIn(t, c)
	c.must(t, http.MethodPost, fmt.Sprintf("/api/v1/runs/%d/approve", id), map[string]any{"step": 1}, nil)
	c.untilEnd(t, id)
	require.Equal(t, "first\nsecond", c.read(t, file))
}
