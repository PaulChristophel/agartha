//go:build integration

package runs

import (
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

// saltTables creates tables as Salt has them.
func (t queueTest) saltTables() saltReturns {
	t.returns()
	require.NoError(t, t.database.Exec(`CREATE TABLE jids (jid varchar(20) PRIMARY KEY, load text NOT NULL)`).Error)
	require.NoError(t, t.database.Exec(`CREATE TABLE salt_events (tag varchar(255) NOT NULL, data text NOT NULL)`).Error)
	return saltReturns{database: t.database, table: "salt_returns", jids: "jids", events: "salt_events"}
}

// abandoned is a run whose server died while it started the job.
func (t queueTest) abandoned(change func(*model.JobRun)) model.JobRun {
	return t.running("", nil, func(run *model.JobRun) {
		run.State, run.Minions, run.Heartbeat = model.RunStarting, []string{}, time.Now().Add(-time.Hour)
		change(run)
	})
}

func TestJobIDIsStoredBeforeSaltGetsTheJob(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	var atStart model.JobRun
	test.salt.before = func(string) { test.database.Last(&atStart) }
	run, err := test.start(service, test.job(model.OverlapAllow), browserToken, nil)
	require.NoError(t, err)
	test.atSalt(run.ID)
	require.Equal(t, run.ID, atStart.ID)
	require.Equal(t, model.RunStarting, atStart.State)
	require.True(t, atStart.HandedOver)
	require.Len(t, atStart.PlannedJID, 20)
	require.Equal(t, []string{atStart.PlannedJID}, test.salt.planned)
}

func TestStoppedServerLeavesTheJobToTheNext(t *testing.T) {
	test := newQueueTest(t)
	old := test.server()
	// Agartha stops while it waits for Salt's answer.
	test.salt.before = func(string) { old.cancel() }
	run, err := test.start(old, test.job(model.OverlapAllow), browserToken, nil)
	require.NoError(t, err)
	old.pending.Wait()
	left := test.load(run.ID)
	require.Equal(t, model.RunStarting, left.State)
	require.NotEmpty(t, left.PlannedJID)
}

func TestRecoverRuns(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	service.records = test.saltTables()
	job := func(jid string) {
		require.NoError(t, test.database.Exec(`INSERT INTO jids VALUES (?, '{}')`, jid).Error)
	}
	job("1")
	require.NoError(t, test.database.Exec(`INSERT INTO salt_events VALUES ('salt/job/1/new', '{"jid": "1", "minions": ["web1", "web2"]}')`).Error)
	job("2")
	job("3")
	planned := func(jid string, minions ...string) func(*model.JobRun) {
		return func(run *model.JobRun) {
			run.HandedOver, run.PlannedJID, run.Minions = true, jid, append([]string{}, minions...)
		}
	}
	found := test.abandoned(planned("1"))
	// A playbook knows its minions before it starts, also if Salt records no events.
	playbook := test.abandoned(planned("2", "web1"))
	unknown := test.abandoned(planned("3"))
	missing := test.abandoned(planned("4", "web1"))
	runner := test.abandoned(planned(""))
	early := test.abandoned(func(*model.JobRun) {})
	require.NoError(t, service.endAbandoned(t.Context()))

	for _, item := range []struct {
		run                 model.JobRun
		state, jid, message string
		minions             []string
	}{
		{found, model.RunRunning, "1", "", []string{"web1", "web2"}},
		{playbook, model.RunRunning, "2", "", []string{"web1"}},
		{unknown, model.RunFailed, "3", unknownWhere, []string{}},
		{missing, model.RunFailed, "", notAtSalt, []string{"web1"}},
		{runner, model.RunFailed, "", maybeRan, []string{}},
		{early, model.RunFailed, "", notHanded, []string{}},
	} {
		got := test.load(item.run.ID)
		require.Equal(t, item.state, got.State, got.Message)
		require.Equal(t, item.jid, got.JID)
		require.Equal(t, item.message, got.Message)
		require.Equal(t, item.minions, got.Minions)
	}

	// The results came while no server was there.
	require.NoError(t, test.database.Exec(`INSERT INTO salt_returns (jid, id, success) VALUES ('1', 'web1', 'true'), ('1', 'web2', 'true')`).Error)
	require.NoError(t, service.watch(t.Context()))
	require.Equal(t, model.RunSucceeded, test.load(found.ID).State)
	require.Equal(t, model.RunRunning, test.load(playbook.ID).State)
}

func TestRecoverWaitsForTheDatabase(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	// The tables of Salt can't be read now.
	service.records = saltReturns{database: test.database, table: "salt_returns", jids: "jids", events: "salt_events"}
	run := test.abandoned(func(run *model.JobRun) { run.HandedOver, run.PlannedJID = true, "1" })
	require.Error(t, service.endAbandoned(t.Context()))
	require.Equal(t, model.RunStarting, test.load(run.ID).State)
}
