package runs

import (
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestAdmit(t *testing.T) {
	run := func(state string, job, list uint, runner string) model.JobRun {
		run := model.JobRun{State: state, Runner: runner}
		if job != 0 {
			run.SavedJobID = &job
		}
		if list != 0 {
			run.DeviceListID = &list
		}
		return run
	}
	const queued, running = model.RunQueued, model.RunRunning
	// Jobs 1 and 2 don't overlap. Lists 1 and 2 have limits.
	limits := rules{overlap: map[uint]string{1: model.OverlapQueue, 2: model.OverlapRefuse}, maxRuns: map[uint]int{1: 1, 2: 2}}
	step := run(queued, 0, 0, "")
	job := uint(1)
	step.StepJobID = &job
	for name, test := range map[string]struct {
		runs []model.JobRun
		// waits tells for each run whether it has to.
		waits []bool
	}{
		"free":                       {[]model.JobRun{run(queued, 1, 0, "")}, []bool{false}},
		"busy":                       {[]model.JobRun{run(running, 1, 0, ""), run(queued, 1, 0, "")}, []bool{false, true}},
		"a later run is active":      {[]model.JobRun{run(queued, 1, 0, ""), run(running, 1, 0, "")}, []bool{true, false}},
		"one after another":          {[]model.JobRun{run(queued, 1, 0, ""), run(queued, 1, 0, "")}, []bool{false, true}},
		"other jobs":                 {[]model.JobRun{run(running, 1, 0, ""), run(queued, 2, 0, "")}, []bool{false, false}},
		"the job allows it by now":   {[]model.JobRun{run(running, 3, 0, ""), run(queued, 3, 0, "")}, []bool{false, false}},
		"step":                       {[]model.JobRun{run(running, 1, 0, ""), step}, []bool{false, true}},
		"runner is full":             {[]model.JobRun{run(running, 0, 1, "a"), run(queued, 0, 1, "a")}, []bool{false, true}},
		"other runner":               {[]model.JobRun{run(running, 0, 1, "a"), run(queued, 0, 1, "b")}, []bool{false, false}},
		"all lists of a runner":      {[]model.JobRun{run(running, 0, 3, "a"), run(queued, 0, 1, "a")}, []bool{false, true}},
		"no limit for this list":     {[]model.JobRun{run(running, 0, 1, "a"), run(queued, 0, 3, "a")}, []bool{false, false}},
		"higher limits don't jump":   {[]model.JobRun{run(running, 0, 1, "a"), run(queued, 0, 1, "a"), run(queued, 0, 2, "a")}, []bool{false, true, true}},
		"others pass a blocked job":  {[]model.JobRun{run(running, 1, 0, ""), run(queued, 1, 1, "a"), run(queued, 0, 1, "a")}, []bool{false, true, false}},
		"the job stays in its order": {[]model.JobRun{run(running, 0, 1, "a"), run(queued, 1, 1, "a"), run(queued, 1, 0, "")}, []bool{false, true, true}},
	} {
		t.Run(name, func(t *testing.T) {
			waits := []bool{}
			for _, reason := range admit(test.runs, limits) {
				waits = append(waits, reason != "")
			}
			require.Equal(t, test.waits, waits)
		})
	}
}

func TestBook(t *testing.T) {
	job := &model.PlaybookJob{Place: model.OnRunner, Tgt: "3", TgtType: model.TargetInventory, Devices: &model.DeviceTarget{Runner: "a"}}
	var run model.JobRun
	book(&run, job)
	require.Equal(t, "a", run.Runner)
	require.Equal(t, uint(3), *run.DeviceListID)
	job.Place = model.OnMinions
	book(&run, job)
	require.Empty(t, run.Runner)
	require.Nil(t, run.DeviceListID)
}

func TestQueuedStepsHoldTheClock(t *testing.T) {
	now := time.Now()
	since := now.Add(-2 * time.Hour)
	run := model.JobRun{
		State: model.RunRunning, CreatedAt: now.Add(-3 * time.Hour), Deadline: now.Add(-time.Hour),
		Steps: []model.RunStep{{After: []model.StepAfter{}}, {After: []model.StepAfter{}}},
	}
	queued := []model.JobRun{{Step: 0, State: model.RunQueued, QueuedSince: &since}}
	require.Equal(t, []int{1}, decide(run, queued, now).start)
	// A step that waits still counts as part of the rollout.
	run.Steps = run.Steps[:1]
	require.Equal(t, decision{}, decide(run, queued, now))
	// Nothing of a queued rollout is skipped.
	run.State = model.RunQueued
	require.Equal(t, StepWaiting, Standings(run, nil)[0].State)
}
