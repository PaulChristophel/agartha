package runs

import (
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestDecide(t *testing.T) {
	now := time.Now()
	ago := func(minutes int) *time.Time {
		at := now.Add(-time.Duration(minutes) * time.Minute)
		return &at
	}
	rollout := model.JobRun{Deadline: now.Add(time.Hour), Steps: []model.RunStep{{Name: "Canary"}, {Name: "All", Wait: 30}}}
	step := func(index int, state string, finished *time.Time) *model.JobRun {
		return &model.JobRun{Step: index, Name: rollout.Steps[index].Name, State: state, FinishedAt: finished}
	}

	require.Equal(t, decision{step: 0, start: true}, decide(rollout, nil, now))
	require.Equal(t, decision{}, decide(rollout, step(0, model.RunStarting, nil), now))
	require.Equal(t, decision{}, decide(rollout, step(0, model.RunRunning, nil), now))
	require.Equal(t, decision{}, decide(rollout, step(0, model.RunSucceeded, ago(29)), now), "still waiting")
	require.Equal(t, decision{step: 1, start: true}, decide(rollout, step(0, model.RunSucceeded, ago(31)), now))
	require.Equal(t, decision{state: model.RunSucceeded}, decide(rollout, step(1, model.RunSucceeded, ago(0)), now))

	failed := step(0, model.RunFailed, ago(31))
	failed.Message, failed.Problems = "Two minions are down.", []model.RunProblem{{Minion: "web1"}}
	require.Equal(t, decision{
		state: model.RunFailed, problems: failed.Problems,
		message: "Step 1 of 2, Canary, failed. The steps after it didn't run. Two minions are down.",
	}, decide(rollout, failed, now))
	require.Equal(t, "Step 2 of 2, All, failed.", decide(rollout, step(1, model.RunFailed, ago(0)), now).message)

	rollout.Deadline = now.Add(-time.Second)
	require.Equal(t, model.RunFailed, decide(rollout, step(0, model.RunSucceeded, ago(31)), now).state)
	require.Equal(t, model.RunSucceeded, decide(rollout, step(1, model.RunSucceeded, ago(0)), now).state)
}

func TestDecideAsksForApproval(t *testing.T) {
	now := time.Now()
	ago := func(age time.Duration) *time.Time {
		at := now.Add(-age)
		return &at
	}
	rollout := model.JobRun{Deadline: now.Add(time.Hour), Steps: []model.RunStep{{Name: "Canary"}, {Name: "All", Wait: 30, Approval: true}}}
	first := &model.JobRun{Name: "Canary", State: model.RunSucceeded, FinishedAt: ago(29 * time.Minute)}
	require.Equal(t, decision{}, decide(rollout, first, now), "the wait comes first")
	first.FinishedAt = ago(31 * time.Minute)
	require.Equal(t, decision{step: 1, ask: true}, decide(rollout, first, now))

	rollout.WaitingSince = ago(time.Hour)
	require.Equal(t, decision{}, decide(rollout, first, now), "asks once")
	rollout.Deadline = now.Add(-time.Minute)
	require.Equal(t, decision{}, decide(rollout, first, now), "the time limit pauses")
	rollout.WaitingSince = ago(8 * 24 * time.Hour)
	require.Equal(t, "Nobody approved step 2 of 2 within 7 days.", decide(rollout, first, now).message)

	rollout.WaitingSince, rollout.Deadline = nil, now.Add(time.Hour)
	rollout.Approvals = []model.Approval{{Step: 1, By: "me"}}
	require.Equal(t, decision{step: 1, start: true}, decide(rollout, first, now))
}

func TestAnswersOfWebhooks(t *testing.T) {
	answers := map[string]any{"version": "{{ tag }}", "note": "{{commit}} by {{ author }}", "count": 2}
	require.Equal(t, map[string]any{"version": "v1", "note": "abc by {{ author }}", "count": 2}, Answers(answers, map[string]string{"tag": "v1", "commit": "abc"}))
	require.Equal(t, map[string]any{"version": "", "note": " by {{ author }}", "count": 2}, Answers(answers, nil))
	require.Equal(t, map[string]any{}, Answers(nil, nil))
}

func TestNewStepEndsWithTheRollout(t *testing.T) {
	soon := time.Now().Add(time.Minute)
	rollout := model.JobRun{ID: 5, UserID: 7, Deadline: soon, Steps: []model.RunStep{{Name: "All", TimeLimit: 60, Command: model.JobCommand{Fun: "test.ping"}}}}
	step := newStep(rollout, 0)
	require.Equal(t, soon, step.Deadline)
	require.Equal(t, uint(5), *step.ParentID)
	require.Equal(t, "test.ping", step.Command.Fun)
}

func TestValidateSteps(t *testing.T) {
	valid := model.RolloutStep{JobID: 1, TimeLimit: 60}
	require.Empty(t, ValidateSteps([]model.RolloutStep{valid, {JobID: 2, TimeLimit: 5, Wait: 30, Tgt: "web*", TgtType: "glob"}}))
	require.NotEmpty(t, ValidateSteps(nil))
	require.NotEmpty(t, ValidateSteps(make([]model.RolloutStep, 21)))
	for problem, step := range map[string]model.RolloutStep{
		"saved job":  {TimeLimit: 60},
		"time limit": {JobID: 1},
		"target":     {JobID: 1, TimeLimit: 60, Tgt: "web*", TgtType: "nonsense"},
		"wait":       {JobID: 1, TimeLimit: 60, Wait: -1},
	} {
		require.Contains(t, ValidateSteps([]model.RolloutStep{valid, step}), problem)
	}
	require.Contains(t, ValidateSteps([]model.RolloutStep{{JobID: 1, TimeLimit: 60, Wait: 5}}), "nothing to wait for")
}
