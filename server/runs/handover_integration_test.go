//go:build integration

package runs

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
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

func TestRecoveredMinionsAreStored(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	recovered := []model.RecoveredMinion{{Minion: "web1", How: model.RecoveredByRestart}, {Minion: "web2", How: model.RecoveredBySSH, Message: noAnswer}}
	run := test.abandoned(func(*model.JobRun) {})
	_, err := service.announce(t.Context(), &run)(model.JobCommand{Client: "runner"}, launch{onMaster: true, recovered: recovered})
	require.NoError(t, err)
	require.Equal(t, recovered, test.load(run.ID).Recovered)
	// A launch that fails later still counts restarts.
	run.Recovered = recovered[:1]
	require.True(t, service.finish(run, model.RunFailed, "Salt did not start the playbook."))
	require.Equal(t, recovered[:1], test.load(run.ID).Recovered)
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

func TestLostAnswer(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	service.records, service.patience = test.saltTables(), time.Hour
	test.salt.broken = io.ErrUnexpectedEOF
	record := func(statement string, jid string) {
		require.NoError(t, test.database.Exec(statement, jid).Error)
	}
	const (
		stored   = `INSERT INTO jids VALUES (?, '{}')`
		event    = `INSERT INTO salt_events VALUES ('salt/job/' || ?::text || '/new', '{"minions": ["web1"]}')`
		returned = `INSERT INTO salt_returns (jid, id, success) VALUES (?, 'web1', 'true')`
	)
	start := func(service *Service) model.JobRun {
		run, err := test.start(service, test.job(model.OverlapAllow), browserToken, nil)
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			run = test.load(run.ID)
			return run.PlannedJID != ""
		}, 10*time.Second, 5*time.Millisecond)
		return run
	}

	// Salt records the job later, and its minions after that.
	run := start(service)
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, model.RunStarting, test.load(run.ID).State)
	require.Equal(t, looking, test.load(run.ID).Message)
	record(stored, run.PlannedJID)
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, model.RunStarting, test.load(run.ID).State)
	record(event, run.PlannedJID)
	got := test.atSalt(run.ID)
	require.Equal(t, run.PlannedJID, got.JID)
	require.Equal(t, []string{"web1"}, got.Minions)
	require.Empty(t, got.Message)
	record(returned, run.PlannedJID)
	require.NoError(t, service.watch(t.Context()))
	require.Equal(t, model.RunSucceeded, test.load(run.ID).State)

	// Nobody knows of this one.
	impatient := test.server()
	impatient.records, impatient.patience = service.records, 50*time.Millisecond
	got = test.wait(start(impatient).ID, model.RunFailed)
	require.Equal(t, "Salt-api can't be reached: unexpected EOF. "+notAtSalt, got.Message)
	require.Empty(t, got.JID)

	// Salt didn't store this one, but a minion answered.
	impatient.patience = 200 * time.Millisecond
	run = start(impatient)
	record(returned, run.PlannedJID)
	got = test.wait(run.ID, model.RunFailed)
	require.Contains(t, got.Message, unknownWhere)
	require.Equal(t, run.PlannedJID, got.JID)

	// Salt never got this one, so there is nothing to wait for.
	test.salt.broken = &net.OpError{Op: "dial", Err: errUnavailable}
	refused, err := test.start(service, test.job(model.OverlapAllow), browserToken, nil)
	require.NoError(t, err)
	require.NotContains(t, test.wait(refused.ID, model.RunFailed).Message, "Agartha")
}

func TestLostAnswerFromTheMaster(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	test.salt.broken = io.ErrUnexpectedEOF
	job := test.job(model.OverlapAllow)
	job.Job = model.JobCommand{Client: "runner", Fun: "manage.up"}
	run, err := test.start(service, job, browserToken, nil)
	require.NoError(t, err)
	require.Contains(t, test.wait(run.ID, model.RunFailed).Message, maybeRan)
}

func TestTellsWhenItLooksForALostJob(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	service.records = test.saltTables()
	lost := func(ago time.Duration, jid string) model.JobRun {
		return test.abandoned(func(run *model.JobRun) {
			run.HandedOver, run.PlannedJID, run.Minions, run.Heartbeat = jid != "", jid, []string{"web1"}, time.Now().Add(-ago)
		})
	}
	silent, alive, preparing := lost(time.Minute, "1"), lost(heartbeat, "2"), lost(time.Minute, "")
	require.NoError(t, service.endAbandoned(t.Context()))
	require.Equal(t, looking, test.load(silent.ID).Message)
	require.Empty(t, test.load(alive.ID).Message)
	require.Empty(t, test.load(preparing.ID).Message)

	require.NoError(t, test.database.Exec("INSERT INTO jids VALUES ('1', '{}')").Error)
	require.NoError(t, test.database.Exec("UPDATE job_runs SET heartbeat = now() - interval '1 hour' WHERE id = ?", silent.ID).Error)
	require.NoError(t, service.endAbandoned(t.Context()))
	found := test.load(silent.ID)
	require.Equal(t, model.RunRunning, found.State)
	require.Empty(t, found.Message)
}

func TestSaltSSHRunsHaveAJob(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	service.records = test.saltTables()
	job := test.job(model.OverlapAllow)
	job.Job.Client = "ssh"
	var during model.JobRun
	test.salt.before = func(string) { test.database.Last(&during) }
	run, err := test.start(service, job, browserToken, nil)
	require.NoError(t, err)
	got := test.wait(run.ID, model.RunFailed)
	// Until it ends, watch must not take it for a job with results to wait for.
	require.Equal(t, model.RunRunning, during.State)
	require.Empty(t, during.JID)
	require.Len(t, got.JID, 20)
	require.Equal(t, got.JID, during.PlannedJID)
	require.Equal(t, []string{got.JID}, test.salt.planned)
	require.Equal(t, []string{"pi1", "pi2"}, got.Minions)
	require.Equal(t, []model.RunProblem{{Minion: "pi2", Message: failedThere}}, got.Problems)
	require.Empty(t, got.Message)

	// Salt has the job, but its answer is lost.
	test.salt.broken = io.ErrUnexpectedEOF
	test.salt.before = func(jid string) { test.database.Exec(`INSERT INTO jids VALUES (?, '{}')`, jid) }
	run, err = test.start(service, job, browserToken, nil)
	require.NoError(t, err)
	got = test.wait(run.ID, model.RunFailed)
	require.Equal(t, got.PlannedJID, got.JID)

	// Nobody knows whether it has this one.
	test.salt.before = nil
	run, err = test.start(service, job, browserToken, nil)
	require.NoError(t, err)
	require.Empty(t, test.wait(run.ID, model.RunFailed).JID)
}

func TestStartersOfSaltSSHJobs(t *testing.T) {
	test := newQueueTest(t)
	at := time.Now().UTC()
	jid := func(at time.Time) string { return at.Format("20060102150405") + "000001" }
	ran, queued, old, unknown := jid(at), jid(at.Add(time.Hour)), jid(at.AddDate(-1, 0, 0)), jid(at.Add(time.Second))
	entry := func(username, jid string) {
		require.NoError(t, test.database.Create(&model.AuditEntry{
			CreatedAt: at, Username: username, Action: "salt.run", Details: model.AuditDetails{JIDs: []string{"x", jid}},
		}).Error)
	}
	entry("bob", ran)
	// An entry that is a year late can't be about the job.
	entry("eve", old)
	require.NoError(t, test.database.Create(&model.AuditEntry{CreatedAt: at, Username: "eve", Action: "salt.run"}).Error)
	test.running("", nil, func(run *model.JobRun) { run.PlannedJID, run.Minions = queued, []string{} })

	starters, err := audit.Starters(t.Context(), test.database, []string{ran, queued, unknown, "odd"})
	require.NoError(t, err)
	require.Equal(t, map[string]string{ran: "bob", queued: "alice"}, starters)
	starters, err = audit.Starters(t.Context(), test.database, []string{old})
	require.NoError(t, err)
	require.Empty(t, starters)
	starters, err = audit.Starters(t.Context(), test.database, nil)
	require.NoError(t, err)
	require.Empty(t, starters)
}
