//go:build integration

package runs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	testDatabase = "agartha_migration_test"
	testSchema   = "runs_queue_test"
	browserToken = "0123456789abcdef-browser"
)

// sharedSalt accepts every job. A job ends when the test says so.
type sharedSalt struct {
	mutex  sync.Mutex
	jobs   int
	done   map[string]bool
	tokens []string
	// planned are the IDs that Agartha chose for the jobs, and before runs when Salt gets one.
	planned []string
	before  func(jid string)
	// broken is what happens instead of an answer, after Salt got the job.
	broken error
}

func (f *sharedSalt) RoundTrip(request *http.Request) (*http.Response, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	response := httptest.NewRecorder()
	var answer any = map[string]any{}
	switch request.URL.Path {
	case "/login":
		var login map[string]string
		if err := json.NewDecoder(request.Body).Decode(&login); err != nil {
			return nil, err
		}
		answer = map[string]any{"token": "signed-in", "user": login["username"], "perms": []string{".*"}}
	case "/logout":
	default:
		var commands []struct {
			Client string `json:"client"`
			JID    string `json:"jid"`
		}
		if err := json.NewDecoder(request.Body).Decode(&commands); err != nil {
			return nil, err
		}
		f.planned = append(f.planned, commands[0].JID)
		if f.before != nil {
			f.before(commands[0].JID)
			if err := request.Context().Err(); err != nil {
				return nil, err
			}
		}
		if f.broken != nil {
			return nil, f.broken
		}
		f.jobs++
		f.tokens = append(f.tokens, request.Header.Get("X-Auth-Token"))
		answer = map[string]any{"jid": strconv.Itoa(f.jobs), "minions": []string{"web1"}}
		if commands[0].Client == "ssh" {
			answer = map[string]any{"pi1": map[string]any{"return": true, "retcode": 0}, "pi2": map[string]any{"return": "", "retcode": 1}}
		}
	}
	err := json.NewEncoder(response).Encode(map[string]any{"return": []any{answer}})
	return response.Result(), err
}

func (f *sharedSalt) results(_ context.Context, jid string) ([]result, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if f.done[jid] {
		return []result{{ID: "web1", Success: true}}, nil
	}
	return nil, nil
}

func (f *sharedSalt) outcomes(ctx context.Context, jid string) ([]result, error) {
	return f.results(ctx, jid)
}

func (f *sharedSalt) job(context.Context, string) (bool, []string, error) { return false, nil, nil }

func (f *sharedSalt) count(ctx context.Context, jid string) (int64, error) {
	found, err := f.results(ctx, jid)
	return int64(len(found)), err
}

func (f *sharedSalt) end(jid string) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.done[jid] = true
}

func (f *sharedSalt) started() (int, []string) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.jobs, append([]string{}, f.tokens...)
}

type queueTest struct {
	*testing.T
	database *gorm.DB
	salt     *sharedSalt
	user     model.AuthUser
}

func newQueueTest(t *testing.T) queueTest {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/"+testDatabase, parsed.Path, "only a disposable database may be used")
	open := func(address string) *gorm.DB {
		database, err := gorm.Open(postgres.Open(address), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
		require.NoError(t, err)
		t.Cleanup(func() {
			if sqlDB, err := database.DB(); err == nil {
				_ = sqlDB.Close()
			}
		})
		return database
	}
	plain := open(address)
	reset := func() {
		require.NoError(t, plain.Exec("DROP SCHEMA IF EXISTS "+testSchema+" CASCADE").Error)
	}
	reset()
	t.Cleanup(reset)
	require.NoError(t, plain.Exec("CREATE SCHEMA "+testSchema).Error)
	require.NoError(t, plain.Exec("CREATE EXTENSION IF NOT EXISTS pgcrypto").Error)
	query := parsed.Query()
	query.Set("search_path", testSchema+",public")
	parsed.RawQuery = query.Encode()
	database := open(parsed.String())
	// The smallest allowed pool shows whether something holds a connection while it waits for another.
	pool, err := database.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(2)
	require.NoError(t, database.AutoMigrate(
		&model.AuthUser{}, &model.UserSettings{}, &model.JobTemplate{}, &model.Inventory{}, &model.InventorySource{}, &model.JobSchedule{}, &model.JobRun{}, &model.ChangeFreeze{},
		&model.AuditEntry{}, &model.TeamShare{}, &model.TeamMember{}, &model.TeamGroup{}, &model.DirectoryGroup{}, &model.Credential{}, &model.CredentialDelivery{},
	))
	test := queueTest{T: t, database: database, salt: &sharedSalt{done: map[string]bool{}}, user: model.AuthUser{Username: "alice", IsActive: true}}
	require.NoError(t, database.Create(&test.user).Error)
	require.NoError(t, database.Omit("User").Create(&model.UserSettings{UserID: test.user.ID, Token: "old"}).Error)
	return test
}

// server returns another Agartha that shares the database. The test triggers its work.
func (t queueTest) server() *Service {
	service := New(t.database, config.SaltDBTables{}, config.SaltOptions{}, notify.New(config.NotificationOptions{}), zaptest.NewLogger(t), nil)
	service.salt, service.records, service.pollInterval = saltapi.NewWithTransport("http://salt", t.salt), t.salt, time.Millisecond
	t.Cleanup(func() {
		service.cancel()
		service.pending.Wait()
	})
	return service
}

func (t queueTest) job(overlap string) model.JobTemplate {
	job := model.JobTemplate{
		Name: "Ping " + overlap, UserID: t.user.ID, Overlap: overlap,
		Job: model.JobCommand{Client: "local", Tgt: "web1", TgtType: "glob", Fun: "test.ping"},
	}
	require.NoError(t, t.database.Omit("User", "EditedBy").Create(&job).Error)
	return job
}

func (t queueTest) start(service *Service, job model.JobTemplate, token string, request *Request) (model.JobRun, error) {
	return service.Start(t.Context(), t.user, Job{Name: job.Name, Command: job.Job, SavedJobID: &job.ID, Request: request}, token, false, 0)
}

func (t queueTest) load(id uint) model.JobRun {
	var run model.JobRun
	require.NoError(t, t.database.First(&run, id).Error)
	return run
}

func (t queueTest) wait(id uint, state string) model.JobRun {
	var run model.JobRun
	require.Eventually(t, func() bool {
		run = t.load(id)
		return run.State == state
	}, 10*time.Second, 5*time.Millisecond, "run %d never was %s", id, state)
	return run
}

// atSalt waits until Salt has the job of a run.
func (t queueTest) atSalt(id uint) model.JobRun {
	var run model.JobRun
	require.Eventually(t, func() bool {
		run = t.load(id)
		return run.State == model.RunRunning && run.JID != ""
	}, 10*time.Second, 5*time.Millisecond, "run %d never started", id)
	return run
}

// end lets the job of a run succeed.
func (t queueTest) end(service *Service, id uint) {
	t.salt.end(t.atSalt(id).JID)
	require.NoError(t, service.watch(t.Context()))
	require.Equal(t, model.RunSucceeded, t.load(id).State)
}

func (t queueTest) inState(states ...string) int {
	var count int64
	require.NoError(t, t.database.Model(&model.JobRun{}).Where("state IN ?", states).Count(&count).Error)
	return int(count)
}

func TestRunsOverlapByDefault(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	// As jobs from before this setting have it.
	job := model.JobTemplate{Name: "Old", UserID: test.user.ID, Job: test.job(model.OverlapAllow).Job}
	require.NoError(t, test.database.Omit("User", "EditedBy", "Overlap").Create(&job).Error)
	for range 3 {
		run, err := test.start(service, job, browserToken, nil)
		require.NoError(t, err)
		require.Equal(t, model.RunStarting, run.State)
		require.Empty(t, test.atSalt(run.ID).Message)
	}
	_, tokens := test.salt.started()
	require.Equal(t, []string{browserToken, browserToken, browserToken}, tokens)
}

// Agartha signs in to Salt for each of these runs, which takes two connections at once.
func TestManyRunsShareASmallPool(t *testing.T) {
	test := newQueueTest(t)
	servers, job := []*Service{test.server(), test.server()}, test.job(model.OverlapAllow)
	runs := make([]model.JobRun, 24)
	var starting sync.WaitGroup
	for i := range runs {
		starting.Go(func() {
			var err error
			runs[i], err = test.start(servers[i%len(servers)], job, "", nil)
			require.NoError(t, err)
		})
	}
	starting.Wait()
	for _, run := range runs {
		test.atSalt(run.ID)
	}
	var token string
	require.NoError(t, test.database.Raw("SELECT token FROM user_settings").Scan(&token).Error)
	require.Equal(t, "old", token)
}

func TestRefusedRunLeavesNothing(t *testing.T) {
	test := newQueueTest(t)
	service, job := test.server(), test.job(model.OverlapRefuse)
	first, err := test.start(service, job, browserToken, nil)
	require.NoError(t, err)
	request := &Request{Key: "deploy-1", Hash: "x"}
	_, err = test.start(service, job, browserToken, request)
	require.ErrorIs(t, err, ErrBusy)
	require.Equal(t, 1, test.inState(unfinished...))
	test.end(service, first.ID)
	// The same request works once the job is free.
	second, err := test.start(service, job, browserToken, request)
	require.NoError(t, err)
	test.atSalt(second.ID)
}

func TestQueuedRunStartsLater(t *testing.T) {
	test := newQueueTest(t)
	service, job := test.server(), test.job(model.OverlapQueue)
	first, err := test.start(service, job, browserToken, nil)
	require.NoError(t, err)
	request := &Request{Key: "deploy-2", Hash: "x"}
	second, err := test.start(service, job, browserToken, request)
	require.NoError(t, err)
	require.Equal(t, model.RunQueued, second.State)
	require.Equal(t, waitsForJob, second.Message)
	_, err = test.start(service, job, browserToken, request)
	require.ErrorIs(t, err, ErrRepeated)

	var stored string
	require.NoError(t, test.database.Raw("SELECT job_runs::text FROM job_runs WHERE id = ?", second.ID).Scan(&stored).Error)
	require.NotContains(t, stored, browserToken)

	// It waited an hour, in which no server worked on it.
	require.NoError(t, test.database.Exec("UPDATE job_runs SET queued_since = now() - interval '1 hour', heartbeat = now() - interval '1 hour' WHERE id = ?", second.ID).Error)
	require.NoError(t, service.endAbandoned(t.Context()))
	require.NoError(t, service.dispatch(t.Context()))
	require.Equal(t, model.RunQueued, test.load(second.ID).State)

	before := test.load(second.ID).Deadline
	test.end(service, first.ID)
	started := test.atSalt(second.ID)
	require.WithinDuration(t, before.Add(time.Hour), started.Deadline, time.Minute)
	require.WithinDuration(t, time.Now(), started.Heartbeat, time.Minute)
	require.Nil(t, started.Command)
	require.Nil(t, started.QueuedSince)
	require.Empty(t, started.Message)
	_, tokens := test.salt.started()
	require.Equal(t, []string{browserToken, "signed-in"}, tokens)
}

func TestServersCompeteForOneSlot(t *testing.T) {
	test := newQueueTest(t)
	servers := []*Service{test.server(), test.server(), test.server()}
	job := test.job(model.OverlapQueue)
	const count = 12
	runs := make([]model.JobRun, count)
	var starting sync.WaitGroup
	for i := range runs {
		starting.Go(func() {
			var err error
			runs[i], err = test.start(servers[i%len(servers)], job, "", nil)
			require.NoError(t, err)
		})
	}
	starting.Wait()
	require.Equal(t, 1, test.inState(active...))
	require.Equal(t, count-1, test.inState(model.RunQueued))

	for left := count; left > 0; left-- {
		require.Equal(t, 1, test.inState(active...))
		var current model.JobRun
		require.NoError(t, test.database.Where("state IN ?", active).First(&current).Error)
		test.salt.end(test.atSalt(current.ID).JID)
		var working sync.WaitGroup
		for _, server := range servers {
			working.Go(func() {
				require.NoError(t, server.watch(t.Context()))
				require.NoError(t, server.dispatch(t.Context()))
			})
		}
		working.Wait()
		if left > 1 {
			require.Eventually(t, func() bool { return test.inState(active...) == 1 }, 10*time.Second, 5*time.Millisecond)
		}
	}
	require.Equal(t, count, test.inState(model.RunSucceeded))
	jobs, _ := test.salt.started()
	require.Equal(t, count, jobs, "a run started twice")
}

func TestRunnerTakesOnlySoManyPlaybooks(t *testing.T) {
	test := newQueueTest(t)
	servers := []*Service{test.server(), test.server()}
	list := model.Inventory{Name: "Pis", Tgt: "runner1", TgtType: model.TargetDevices, UserID: test.user.ID, MaxRuns: 2}
	require.NoError(t, test.database.Omit("User", "EditedBy", "Source").Create(&list).Error)
	command := test.job(model.OverlapAllow).Job
	var ids []uint
	for range 6 {
		now := time.Now()
		// A command stands in for the playbook, which would need more of Salt.
		run := model.JobRun{
			UserID: test.user.ID, Name: "Display", State: model.RunStarting, Runner: "runner1", DeviceListID: &list.ID,
			Command: &command, Minions: []string{}, Problems: []model.RunProblem{}, Deadline: now.Add(time.Hour),
		}
		require.NoError(t, test.database.Transaction(func(tx *gorm.DB) error {
			if err := place(tx, &run); err != nil {
				return err
			}
			// Even the first ones start from the queue here.
			run.State, run.QueuedSince = model.RunQueued, &now
			return create(tx, &run, nil)
		}))
		ids = append(ids, run.ID)
	}
	for done := range 6 {
		var working sync.WaitGroup
		for _, server := range servers {
			working.Go(func() { require.NoError(t, server.dispatch(t.Context())) })
		}
		working.Wait()
		require.Equal(t, min(2, 6-done), test.inState(active...))
		test.end(servers[0], ids[done])
	}
	require.Equal(t, 6, test.inState(model.RunSucceeded))
	jobs, _ := test.salt.started()
	require.Equal(t, 6, jobs)
}

func TestCancelQueuedRun(t *testing.T) {
	test := newQueueTest(t)
	service, job := test.server(), test.job(model.OverlapQueue)
	first, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	second, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	require.True(t, service.Cancel(second, "bob"))
	require.False(t, service.Cancel(second, "bob"))
	cancelled := test.load(second.ID)
	require.Equal(t, model.RunFailed, cancelled.State)
	require.Equal(t, "bob cancelled it while it waited.", cancelled.Message)
	require.NotNil(t, cancelled.FinishedAt)
	require.Nil(t, cancelled.Command)
	require.False(t, service.Cancel(first, "bob"), "a run that started can't be cancelled")
	test.end(service, first.ID)
	service.pending.Wait()
	require.NoError(t, service.dispatch(t.Context()))
	jobs, _ := test.salt.started()
	require.Equal(t, 1, jobs)
}

func TestQueueSurvivesRestart(t *testing.T) {
	test := newQueueTest(t)
	old, job := test.server(), test.job(model.OverlapQueue)
	first, err := test.start(old, job, browserToken, nil)
	require.NoError(t, err)
	test.atSalt(first.ID)
	second, err := test.start(old, job, browserToken, nil)
	require.NoError(t, err)
	old.cancel()
	old.pending.Wait()

	next := test.server()
	require.NoError(t, next.dispatch(t.Context()))
	require.Equal(t, model.RunQueued, test.load(second.ID).State)
	test.end(next, first.ID)
	test.end(next, second.ID)

	// A server that dies between taking a run out of the queue and handing it to Salt frees the job.
	third, err := test.start(next, job, "", nil)
	require.NoError(t, err)
	test.atSalt(third.ID)
	fourth, err := test.start(next, job, "", nil)
	require.NoError(t, err)
	require.NoError(t, test.database.Exec("UPDATE job_runs SET state = 'starting', jid = '', heartbeat = now() - interval '1 hour' WHERE id = ?", third.ID).Error)
	require.NoError(t, next.endAbandoned(t.Context()))
	require.Equal(t, model.RunFailed, test.load(third.ID).State)
	test.atSalt(fourth.ID)
}

func TestQueueGivesUp(t *testing.T) {
	test := newQueueTest(t)
	service, job := test.server(), test.job(model.OverlapQueue)
	_, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	second, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	require.NoError(t, test.database.Exec("UPDATE job_runs SET queued_since = now() - interval '25 hours', created_at = now() - interval '100 days' WHERE id = ?", second.ID).Error)
	require.NoError(t, service.cleanUp(t.Context()), "clean up")
	require.Equal(t, model.RunQueued, test.load(second.ID).State)
	require.NoError(t, service.dispatch(t.Context()))
	require.Equal(t, tooLong, test.load(second.ID).Message)
}

func (t queueTest) rollout(service *Service, job model.JobTemplate, steps ...model.JobTemplate) model.JobRun {
	prepared := []model.RunStep{}
	for _, step := range steps {
		prepared = append(prepared, model.RunStep{JobID: step.ID, Name: step.Name, Command: step.Job, TimeLimit: 5})
	}
	run, err := service.StartRollout(t.Context(), t.user, job, prepared, nil, ByHand)
	require.NoError(t, err)
	return run
}

// step waits for the run of a step. The clock of the database can be ahead, so that the step is due a
// moment later, which the service finds out when it looks again.
func (t queueTest) step(service *Service, rollout uint, index int) model.JobRun {
	var run model.JobRun
	require.Eventually(t, func() bool {
		require.NoError(t, service.advance(t.Context()))
		return t.database.Where("parent_id = ? AND step = ?", rollout, index).First(&run).Error == nil
	}, 10*time.Second, 5*time.Millisecond, "step %d never came", index)
	return run
}

func TestRolloutsAndTheirStepsDontBlockEachOther(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	// All of them are limited, and both rollouts need both jobs in a different order.
	one, two := test.job(model.OverlapQueue), test.job(model.OverlapRefuse)
	outer, other := test.job(model.OverlapQueue), test.job(model.OverlapQueue)
	first := test.rollout(service, outer, one, two)
	require.Equal(t, model.RunRunning, first.State)
	again := test.rollout(service, outer, one)
	require.Equal(t, model.RunQueued, again.State)
	second := test.rollout(service, other, two, one)
	require.Equal(t, model.RunRunning, second.State)
	require.Eventually(t, func() bool {
		require.NoError(t, service.advance(t.Context()))
		require.NoError(t, service.dispatch(t.Context()))
		var running []model.JobRun
		require.NoError(t, test.database.Where("state = ? AND jid <> ''", model.RunRunning).Find(&running).Error)
		busy := map[uint]bool{}
		for _, run := range running {
			require.False(t, busy[*run.StepJobID], "two runs of one job")
			busy[*run.StepJobID] = true
			test.salt.end(run.JID)
		}
		require.NoError(t, service.watch(t.Context()))
		return test.inState(unfinished...) == 0
	}, 20*time.Second, 5*time.Millisecond)
	for _, run := range []model.JobRun{first, again, second} {
		finished := test.load(run.ID)
		require.Equal(t, model.RunSucceeded, finished.State, finished.Message)
	}
}

func TestStepWaitsWithoutLosingTime(t *testing.T) {
	test := newQueueTest(t)
	service, job, outer := test.server(), test.job(model.OverlapRefuse), test.job(model.OverlapAllow)
	busy, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	rollout := test.rollout(service, outer, job)
	step := test.step(service, rollout.ID, 0)
	require.Equal(t, model.RunQueued, step.State)
	// Longer than the time limit of the whole rollout.
	require.NoError(t, test.database.Exec("UPDATE job_runs SET queued_since = now() - interval '3 hours' WHERE id = ?", step.ID).Error)
	before := test.load(rollout.ID).Deadline
	require.NoError(t, service.advance(t.Context()))
	require.Equal(t, model.RunRunning, test.load(rollout.ID).State)
	test.end(service, busy.ID)
	test.atSalt(step.ID)
	require.WithinDuration(t, before.Add(3*time.Hour), test.load(rollout.ID).Deadline, time.Minute)
	test.end(service, step.ID)
	test.wait(rollout.ID, model.RunSucceeded)
}

func TestStoppedRolloutEndsQueuedSteps(t *testing.T) {
	test := newQueueTest(t)
	service, job, outer := test.server(), test.job(model.OverlapQueue), test.job(model.OverlapAllow)
	busy, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	rollout := test.rollout(service, outer, job)
	step := test.step(service, rollout.ID, 0)
	require.True(t, service.StopRollout(test.load(rollout.ID), "bob"))
	require.Equal(t, stoppedBefore, test.wait(step.ID, model.RunFailed).Message)
	test.end(service, busy.ID)
	service.pending.Wait()
	jobs, _ := test.salt.started()
	require.Equal(t, 1, jobs)
}

func (t queueTest) schedule(job model.JobTemplate) model.JobSchedule {
	due := time.Now().Add(-time.Second)
	schedule := model.JobSchedule{JobID: job.ID, UserID: t.user.ID, Cron: "* * * * *", TimeZone: "UTC", Enabled: true, NextRun: &due, TimeLimit: 5, Notify: model.NotifyNever, Channels: []string{}}
	require.NoError(t, t.database.Omit("User", "Job").Create(&schedule).Error)
	return schedule
}

func (t queueTest) lastRun(schedule uint) model.JobRun {
	var run model.JobRun
	require.NoError(t, t.database.Where("schedule_id = ?", schedule).Order("id DESC").First(&run).Error)
	return run
}

func TestSchedulesFollowTheJob(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	due := func(schedule model.JobSchedule) model.JobRun {
		require.NoError(t, test.database.Exec("UPDATE job_schedules SET next_run = now() - interval '10 seconds' WHERE id = ?", schedule.ID).Error)
		require.NoError(t, service.startDue(t.Context()))
		return test.lastRun(schedule.ID)
	}

	refusing := test.job(model.OverlapRefuse)
	busy, err := test.start(service, refusing, "", nil)
	require.NoError(t, err)
	schedule := test.schedule(refusing)
	missed := due(schedule)
	require.Equal(t, model.RunMissed, missed.State)
	require.Equal(t, "Another run of the same job hadn't finished.", missed.Message)
	_, err = service.StartSchedule(t.Context(), schedule, refusing.Name, ByHand)
	require.ErrorIs(t, err, ErrBusy)
	test.end(service, busy.ID)

	queueing := test.job(model.OverlapQueue)
	busy, err = test.start(service, queueing, "", nil)
	require.NoError(t, err)
	schedule = test.schedule(queueing)
	queued := due(schedule)
	require.Equal(t, model.RunQueued, queued.State)
	// Only one run of a schedule waits, so that they don't pile up.
	require.Equal(t, "The previous run hadn't finished.", due(schedule).Message)
	schedule.Job = queueing
	run, err := service.Trigger(t.Context(), schedule, nil)
	require.NoError(t, err)
	require.Equal(t, model.RunMissed, run.State)
	test.end(service, busy.ID)
	test.end(service, queued.ID)

	// Without its schedule, nothing tells any more what to run.
	busy, err = test.start(service, queueing, "", nil)
	require.NoError(t, err)
	queued = due(schedule)
	require.Equal(t, model.RunQueued, queued.State)
	require.NoError(t, test.database.Delete(&model.JobSchedule{}, schedule.ID).Error)
	test.end(service, busy.ID)
	require.Equal(t, "The schedule was deleted.", test.wait(queued.ID, model.RunFailed).Message)
}

func TestScheduledPlaybookGoesBackToTheQueue(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	list := model.Inventory{Name: "Pis", Tgt: "runner1", TgtType: model.TargetDevices, UserID: test.user.ID, MaxRuns: 1}
	require.NoError(t, test.database.Omit("User", "EditedBy", "Source").Create(&list).Error)
	playbook := &model.PlaybookJob{
		Place: model.OnRunner, Tgt: strconv.FormatUint(uint64(list.ID), 10), TgtType: model.TargetInventory,
		Devices: &model.DeviceTarget{Runner: "runner1"},
	}
	add := func() model.JobRun {
		run := model.JobRun{UserID: test.user.ID, Name: "Display", State: model.RunStarting, Minions: []string{}, Problems: []model.RunProblem{}, Deadline: time.Now().Add(time.Hour)}
		require.NoError(t, create(test.database, &run, nil))
		return run
	}
	first, second := add(), add()
	ready, err := service.settle(t.Context(), &first, playbook)
	require.NoError(t, err)
	require.True(t, ready)
	ready, err = service.settle(t.Context(), &second, playbook)
	require.NoError(t, err)
	require.False(t, ready)
	stored := test.load(second.ID)
	require.Equal(t, model.RunQueued, stored.State)
	require.Equal(t, waitsForRunner("runner1"), stored.Message)
	// Once it left the queue, it has its slot already.
	stored.State = model.RunStarting
	ready, err = service.settle(t.Context(), &stored, playbook)
	require.NoError(t, err)
	require.True(t, ready)
}
