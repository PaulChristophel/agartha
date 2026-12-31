//go:build integration

package runs

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

var errUnavailable = errors.New("the database is briefly unavailable")

// countedReturns counts how often everything that minions returned is read, and fails for one job.
type countedReturns struct {
	records
	full   atomic.Int64
	broken string
	// failing is how many of the next full reads fail.
	failing atomic.Int64
}

func (c *countedReturns) results(ctx context.Context, jid string) ([]result, error) {
	c.full.Add(1)
	if c.failing.Add(-1) >= 0 {
		return nil, errUnavailable
	}
	return c.records.results(ctx, jid)
}

func (c *countedReturns) outcomes(ctx context.Context, jid string) ([]result, error) {
	if jid == c.broken {
		return nil, errUnavailable
	}
	return c.records.outcomes(ctx, jid)
}

func (t queueTest) running(jid string, minions []string, change func(*model.JobRun)) model.JobRun {
	run := model.JobRun{
		Name: "Run " + jid, UserID: t.user.ID, State: model.RunRunning, JID: jid, Minions: minions, Problems: []model.RunProblem{}, Deadline: time.Now().Add(time.Hour),
	}
	if change != nil {
		change(&run)
	}
	require.NoError(t, t.database.Omit("User").Create(&run).Error)
	return run
}

// returns creates a table as Salt has it.
func (t queueTest) returns() *countedReturns {
	require.NoError(t, t.database.Exec(`CREATE TABLE salt_returns (
		fun text, jid text, "return" text, id text, success text, full_ret text)`).Error)
	return &countedReturns{records: saltReturns{database: t.database, table: "salt_returns"}}
}

func TestWatchGoesOnAfterAFailedRead(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	first, second := test.running("1", []string{"web1"}, nil), test.running("2", []string{"web1"}, nil)
	test.salt.end("1")
	test.salt.end("2")
	records := &countedReturns{records: test.salt, broken: "1"}
	service.records = records
	require.ErrorIs(t, service.watch(t.Context()), errUnavailable)
	require.Equal(t, model.RunRunning, test.load(first.ID).State)
	require.Equal(t, model.RunSucceeded, test.load(second.ID).State)
	// The next round ends it.
	records.broken = ""
	require.NoError(t, service.watch(t.Context()))
	require.Equal(t, model.RunSucceeded, test.load(first.ID).State)
}

func TestWatchALargeRun(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	records := test.returns()
	service.records = records
	const size = 5000
	minions := make([]string, size)
	for i := range minions {
		minions[i] = fmt.Sprintf("web%d", i+1)
	}
	run := test.running("7", minions, nil)
	answer := func(from, to int) {
		// About 20 KB for each minion, which hardly compresses.
		require.NoError(t, test.database.Exec(`INSERT INTO salt_returns
			SELECT 'state.apply', '7', to_jsonb(output)::text, 'web' || i, CASE WHEN i = 3 THEN 'false' ELSE 'true' END, '{}'
			FROM generate_series(?::int, ?::int) i,
				LATERAL (SELECT string_agg(md5(i::text || n::text), '') AS output FROM generate_series(1, 640) n) o`, from, to).Error)
	}
	answer(1, size-1)
	for range 3 {
		require.NoError(t, service.watch(t.Context()))
	}
	require.Equal(t, model.RunRunning, test.load(run.ID).State)
	started := time.Now()
	found, err := records.outcomes(t.Context(), "7")
	require.NoError(t, err)
	require.Len(t, found, size-1)
	short := time.Since(started)
	started = time.Now()
	_, err = records.records.results(t.Context(), "7")
	require.NoError(t, err)
	t.Logf("without what was returned: %v, with it: %v", short, time.Since(started))

	answer(size, size)
	require.NoError(t, service.watch(t.Context()))
	ended := test.load(run.ID)
	require.Equal(t, model.RunFailed, ended.State)
	require.Equal(t, []model.RunProblem{{Minion: "web3", Message: failedThere}}, []model.RunProblem(ended.Problems))
	require.Zero(t, records.full.Load(), "the watch read what the minions returned")
}

func TestWatchReadsWhatTheMasterReturned(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	records := test.returns()
	service.records = records
	onMaster := func(run *model.JobRun) { run.OnMaster = true }
	good, bad := test.running("8", []string{}, onMaster), test.running("9", []string{}, onMaster)
	require.NoError(t, service.watch(t.Context()))
	require.Zero(t, records.full.Load())
	require.NoError(t, test.database.Exec(`INSERT INTO salt_returns VALUES
		('runner.state.orchestrate', '8', '{"success":true,"return":{"retcode":0}}', 'master', 'true', '{}'),
		('runner.state.orchestrate', '9', '{"success":true,"return":{"retcode":2}}', 'master', 'true', '{}')`).Error)
	require.NoError(t, service.watch(t.Context()))
	require.Equal(t, model.RunSucceeded, test.load(good.ID).State)
	require.Equal(t, model.RunFailed, test.load(bad.ID).State)
}

// The recap is read once, when the run ends.
func TestRecapSurvivesAFailedRead(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	records := test.returns()
	service.records = records
	run := test.running("10", []string{"web1"}, func(run *model.JobRun) { run.Playbook = &model.PlaybookJob{} })
	require.NoError(t, test.database.Exec(`INSERT INTO salt_returns VALUES ('cmd.run_all', '10', ?, 'web1', 'true', '{}')`,
		`{"retcode":0,"stdout":"{\"plays\":[],\"stats\":{\"localhost\":{\"ok\":2,\"changed\":1,\"failures\":0,\"unreachable\":0,\"skipped\":0}}}"}`).Error)
	records.failing.Store(readTries - 1)
	require.NoError(t, service.watch(t.Context()))
	ended := test.load(run.ID)
	require.Equal(t, model.RunSucceeded, ended.State)
	require.Len(t, ended.Hosts, 1)
}
