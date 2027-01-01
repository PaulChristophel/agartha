//go:build integration

package runs

import (
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func (t queueTest) freeze(skip bool, exempt ...uint) model.ChangeFreeze {
	start, end := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	freeze := model.ChangeFreeze{Name: "Holidays", Enabled: true, StartsAt: &start, EndsAt: &end, TimeZone: "UTC", Skip: skip, ExemptJobs: append([]uint{}, exempt...)}
	require.NoError(t, t.database.Create(&freeze).Error)
	return freeze
}

func (t queueTest) thaw() {
	require.NoError(t, t.database.Exec("UPDATE change_freezes SET ends_at = now() - interval '1 second'").Error)
}

func TestFreezeHoldsRunsBack(t *testing.T) {
	test := newQueueTest(t)
	service, job, exempt := test.server(), test.job(model.OverlapAllow), test.job(model.OverlapAllow)
	before, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	test.atSalt(before.ID)
	test.freeze(false, exempt.ID)

	held, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	require.Equal(t, model.RunQueued, held.State)
	require.Contains(t, held.Message, "end of the change freeze Holidays")
	// What runs already, is exempt, or someone starts by hand goes on.
	test.end(service, before.ID)
	free, err := test.start(service, exempt, "", nil)
	require.NoError(t, err)
	test.end(service, free.ID)
	hand, err := test.start(service, job, browserToken, nil)
	require.NoError(t, err)
	test.end(service, hand.ID)

	// The freeze can take longer than runs wait otherwise.
	require.NoError(t, test.database.Exec("UPDATE job_runs SET queued_since = now() - interval '5 days' WHERE id = ?", held.ID).Error)
	require.NoError(t, service.dispatch(t.Context()))
	require.Equal(t, model.RunQueued, test.load(held.ID).State)
	test.thaw()
	require.NoError(t, service.dispatch(t.Context()))
	test.end(service, held.ID)
	require.False(t, test.load(held.ID).Frozen)
}

// Several runs of a job that doesn't overlap need more than one turn after a long freeze.
func TestPatienceStartsAfterTheFreeze(t *testing.T) {
	test := newQueueTest(t)
	service, job := test.server(), test.job(model.OverlapQueue)
	test.freeze(false)
	first, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	second, err := test.start(service, job, "", nil)
	require.NoError(t, err)
	require.NoError(t, test.database.Exec("UPDATE job_runs SET queued_since = now() - interval '5 days'").Error)
	test.thaw()
	require.NoError(t, service.dispatch(t.Context()))
	test.atSalt(first.ID)
	require.NoError(t, service.dispatch(t.Context()))
	waiting := test.load(second.ID)
	require.Equal(t, model.RunQueued, waiting.State)
	require.Equal(t, waitsForJob, waiting.Message)
	require.NoError(t, test.database.Exec("UPDATE job_runs SET thawed_at = now() - interval '25 hours' WHERE id = ?", second.ID).Error)
	require.NoError(t, service.dispatch(t.Context()))
	require.Equal(t, tooLong, test.load(second.ID).Message)
}

func TestHeldRunDoesntBlockPeople(t *testing.T) {
	test := newQueueTest(t)
	service := test.server()
	test.freeze(false)
	for _, overlap := range []string{model.OverlapRefuse, model.OverlapQueue} {
		job := test.job(overlap)
		held, err := test.start(service, job, "", nil)
		require.NoError(t, err)
		require.Equal(t, model.RunQueued, held.State)
		hand, err := test.start(service, job, browserToken, nil)
		require.NoError(t, err)
		require.Equal(t, model.RunStarting, hand.State)
		test.end(service, hand.ID)
	}
}

func TestFreezeSkips(t *testing.T) {
	test := newQueueTest(t)
	service, job := test.server(), test.job(model.OverlapAllow)
	schedule := test.schedule(job)
	test.freeze(true)
	_, err := test.start(service, job, "", &Request{Key: "a", Hash: "b"})
	var frozen *FrozenError
	require.ErrorAs(t, err, &frozen)
	require.Contains(t, frozen.Error(), "doesn't start during the change freeze Holidays")
	require.Zero(t, test.inState(model.RunQueued, model.RunStarting))

	require.NoError(t, service.startDue(t.Context()))
	missed := test.lastRun(schedule.ID)
	require.Equal(t, model.RunMissed, missed.State)
	require.True(t, missed.Frozen)
	schedule.Job = job
	hook, err := service.Trigger(t.Context(), schedule, nil)
	require.NoError(t, err)
	require.Equal(t, model.RunMissed, hook.State)
	_, err = service.StartSchedule(t.Context(), schedule, job.Name, ByToken)
	require.ErrorAs(t, err, &frozen)
	run, err := service.StartSchedule(t.Context(), schedule, job.Name, ByHand)
	require.NoError(t, err)
	test.end(service, run.ID)
}

func TestFrozenSchedulesDontPileUp(t *testing.T) {
	test := newQueueTest(t)
	service, job := test.server(), test.job(model.OverlapAllow)
	schedule := test.schedule(job)
	test.freeze(false)
	require.NoError(t, service.startDue(t.Context()))
	held := test.lastRun(schedule.ID)
	require.Equal(t, model.RunQueued, held.State)
	require.NoError(t, test.database.Exec("UPDATE job_schedules SET next_run = now() - interval '1 second'").Error)
	require.NoError(t, service.startDue(t.Context()))
	next := test.lastRun(schedule.ID)
	require.Equal(t, model.RunMissed, next.State)
	// Nobody is told about each of them.
	require.True(t, next.Frozen)
	test.thaw()
	require.NoError(t, service.dispatch(t.Context()))
	test.end(service, held.ID)
}

func TestRolloutPausesForFreeze(t *testing.T) {
	test := newQueueTest(t)
	service, job, outer := test.server(), test.job(model.OverlapAllow), test.job(model.OverlapAllow)
	prepared := []model.RunStep{
		{JobID: job.ID, Name: "one", Command: job.Job, TimeLimit: 5},
		{JobID: job.ID, Name: "two", Command: job.Job, TimeLimit: 5, After: []model.StepAfter{{Step: 0, When: model.AfterSuccess}}},
	}
	rollout, err := service.StartRollout(t.Context(), test.user, outer, prepared, nil, ByHand)
	require.NoError(t, err)
	first := test.step(service, rollout.ID, 0)
	test.atSalt(first.ID)
	require.NoError(t, test.database.Exec("UPDATE job_runs SET created_at = now() - interval '5 minutes' WHERE id = ?", rollout.ID).Error)
	// A freeze that skips doesn't tear a rollout apart either.
	test.freeze(true)
	test.end(service, first.ID)
	second := test.step(service, rollout.ID, 1)
	require.NoError(t, service.dispatch(t.Context()))
	second = test.load(second.ID)
	require.Equal(t, model.RunQueued, second.State)
	require.Contains(t, second.Message, "Holidays")
	require.NoError(t, test.database.Exec("UPDATE job_runs SET queued_since = now() - interval '3 days' WHERE id = ?", second.ID).Error)
	require.NoError(t, service.advance(t.Context()))
	require.NoError(t, service.dispatch(t.Context()))
	require.Equal(t, model.RunRunning, test.load(rollout.ID).State)
	test.thaw()
	require.NoError(t, service.dispatch(t.Context()))
	test.end(service, second.ID)
	require.NoError(t, service.advance(t.Context()))
	test.wait(rollout.ID, model.RunSucceeded)

	// Whoever starts a rollout during the freeze wants all of it.
	test.freeze(false)
	rollout, err = service.StartRollout(t.Context(), test.user, outer, prepared[:1], nil, ByHand)
	require.NoError(t, err)
	test.end(service, test.step(service, rollout.ID, 0).ID)
	rollout, err = service.StartRollout(t.Context(), test.user, outer, prepared[:1], nil, ByToken)
	require.NoError(t, err)
	require.Equal(t, model.RunQueued, rollout.State)
}
