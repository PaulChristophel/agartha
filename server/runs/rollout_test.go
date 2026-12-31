package runs

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// steps of a rollout that started so far, for the tests below.
func ran(rollout model.JobRun, states ...string) []model.JobRun {
	var started []model.JobRun
	for i, state := range states {
		if state == "" {
			continue
		}
		step := model.JobRun{Step: i, Name: rollout.Steps[i].Name, State: state}
		if state == model.RunSucceeded || state == model.RunFailed {
			at := time.Now().Add(-31 * time.Minute)
			step.FinishedAt = &at
		}
		started = append(started, step)
	}
	return started
}

const (
	good = model.RunSucceeded
	bad  = model.RunFailed
	busy = model.RunRunning
)

func after(step int, when string) model.StepAfter { return model.StepAfter{Step: step, When: when} }

func TestDecide(t *testing.T) {
	now := time.Now()
	rollout := model.JobRun{State: model.RunRunning, Deadline: now.Add(time.Hour), Steps: []model.RunStep{{Name: "Canary"}, {Name: "All", Wait: 30}}}

	require.Equal(t, decision{start: []int{0}}, decide(rollout, nil, now))
	require.Equal(t, decision{}, decide(rollout, ran(rollout, model.RunStarting), now))
	require.Equal(t, decision{}, decide(rollout, ran(rollout, busy), now))
	require.Equal(t, decision{}, decide(rollout, ran(rollout, good), now.Add(-2*time.Minute)), "still waiting")
	require.Equal(t, decision{start: []int{1}}, decide(rollout, ran(rollout, good), now))
	require.Equal(t, decision{state: good}, decide(rollout, ran(rollout, good, good), now))

	failed := ran(rollout, bad)
	failed[0].Message, failed[0].Problems = "Two minions are down.", []model.RunProblem{{Minion: "web1"}}
	require.Equal(t, decision{
		state: bad, problems: failed[0].Problems,
		message: "Step 1 of 2, Canary, failed. The steps after it didn't run. Two minions are down.",
	}, decide(rollout, failed, now))
	require.Equal(t, "Step 2 of 2, All, failed.", decide(rollout, ran(rollout, good, bad), now).message)

	rollout.Deadline = now.Add(-time.Second)
	require.Equal(t, "The time limit was reached before step 2 of 2 could start.", decide(rollout, ran(rollout, good), now).message)
	require.Equal(t, good, decide(rollout, ran(rollout, good, good), now).state)
}

func TestDecideBranches(t *testing.T) {
	now := time.Now()
	rollout := model.JobRun{State: model.RunRunning, Deadline: now.Add(time.Hour), Steps: []model.RunStep{
		{Name: "Deploy"},
		{Name: "Test", After: []model.StepAfter{after(0, "success")}},
		{Name: "Roll back", After: []model.StepAfter{after(0, "failure"), after(1, "failure")}, Any: true},
		{Name: "Clean up", After: []model.StepAfter{after(0, "always")}},
	}}
	require.Equal(t, decision{start: []int{1, 3}}, decide(rollout, ran(rollout, good), now), "both at once")
	require.Equal(t, decision{start: []int{2, 3}}, decide(rollout, ran(rollout, bad), now))
	require.Equal(t, decision{start: []int{2}}, decide(rollout, ran(rollout, good, bad, "", busy), now), "without waiting for others")
	require.Equal(t, decision{}, decide(rollout, ran(rollout, good, busy, "", good), now))
	require.Equal(t, decision{state: good}, decide(rollout, ran(rollout, good, good, "", good), now), "nothing to roll back")
	require.Equal(t, decision{state: good, message: "Step 1 of 4, Deploy, failed, so step 3, Roll back, ran."},
		decide(rollout, ran(rollout, bad, "", good, good), now))
	require.Equal(t, "Step 3 of 4, Roll back, failed. Step 1 of 4, Deploy, failed, so step 3, Roll back, ran.",
		decide(rollout, ran(rollout, bad, "", bad, good), now).message)

	rollout.Steps[2].Any = false
	require.Equal(t, decision{state: bad, message: "Step 2 of 4, Test, failed. The steps after it didn't run."},
		decide(rollout, ran(rollout, good, bad, "", good), now), "a step that didn't run handles nothing, and cleaning up is no answer to a failure")
}

func TestDecideJoins(t *testing.T) {
	now := time.Now()
	rollout := model.JobRun{State: model.RunRunning, Deadline: now.Add(time.Hour), Steps: []model.RunStep{
		{Name: "East"}, {Name: "West", After: []model.StepAfter{}},
		{Name: "Announce", After: []model.StepAfter{after(0, "success"), after(1, "success")}},
		{Name: "Last"},
	}}
	require.Equal(t, decision{start: []int{0, 1}}, decide(rollout, nil, now))
	require.Equal(t, decision{}, decide(rollout, ran(rollout, good, busy), now))
	require.Equal(t, decision{start: []int{2}}, decide(rollout, ran(rollout, good, good), now))
	require.Equal(t, decision{}, decide(rollout, ran(rollout, bad, busy), now), "the other branch goes on")
	what := decide(rollout, ran(rollout, bad, good), now)
	require.Equal(t, "Step 1 of 4, East, failed. The steps after it didn't run.", what.message)

	standings := Standings(rollout, ran(rollout, bad, busy))
	require.Equal(t, StepSkipped, standings[2].State)
	require.Equal(t, StepSkipped, standings[3].State, "what follows a skipped step is skipped too")

	rollout.Steps[2].Any, rollout.Steps[2].Wait = true, 5
	started := ran(rollout, good, good)
	first := started[0].FinishedAt.Add(-time.Hour)
	started[1].FinishedAt = &first
	require.Equal(t, first.Add(5*time.Minute), *Standings(rollout, started)[2].Due, "counts from the first one")
	rollout.Steps[2].Any = false
	require.Equal(t, started[0].FinishedAt.Add(5*time.Minute), *Standings(rollout, started)[2].Due, "counts from the last one")

	rollout.State = bad
	require.Equal(t, StepSkipped, Standings(rollout, started)[2].State, "the rollout was stopped")
}

func TestDecideAsksForApproval(t *testing.T) {
	now := time.Now()
	ago := func(age time.Duration) time.Time { return now.Add(-age) }
	rollout := model.JobRun{State: model.RunRunning, Deadline: now.Add(time.Hour), Steps: []model.RunStep{{Name: "Canary"}, {Name: "All", Wait: 30, Approval: true}}}
	first := ran(rollout, good)
	require.Equal(t, decision{}, decide(rollout, first, now.Add(-2*time.Minute)), "the wait comes first")
	require.Equal(t, decision{ask: []int{1}}, decide(rollout, first, now))

	since := ago(time.Hour)
	rollout.WaitingSince, rollout.Asked = &since, []model.Asked{{Step: 1, At: since}}
	require.Equal(t, decision{}, decide(rollout, first, now), "asks once")
	require.Equal(t, StepApproval, Standings(rollout, first)[1].State)
	rollout.Deadline = now.Add(-time.Minute)
	require.Equal(t, decision{}, decide(rollout, first, now), "the time limit pauses")
	require.Equal(t, now.Add(59*time.Minute), deadline(rollout, now))
	rollout.Asked[0].At = ago(8 * 24 * time.Hour)
	require.Equal(t, decision{expire: []int{1}}, decide(rollout, first, now), "after 7 days, the step fails")
	rollout.Asked[0].At = ago(3 * time.Hour)
	rollout.Steps[1].ApprovalTimeout = 4 * 60
	require.Equal(t, decision{}, decide(rollout, first, now), "within its own time limit")
	rollout.Asked[0].At = ago(4 * time.Hour)
	require.Equal(t, decision{expire: []int{1}}, decide(rollout, first, now), "after its own time limit")
	require.True(t, stillAsking(rollout, first))
	require.False(t, stillAsking(rollout, ran(rollout, good, bad)))
	rollout.Steps[1].ApprovalTimeout = 0

	rollout.WaitingSince, rollout.Deadline = nil, now.Add(time.Hour)
	rollout.Approvals = []model.Approval{{Step: 1, By: "me"}}
	require.Equal(t, decision{start: []int{1}}, decide(rollout, first, now))
}

func TestApprovalByOther(t *testing.T) {
	steps := []model.RolloutStep{{JobID: 1, TimeLimit: 60}, {JobID: 2, TimeLimit: 60, ApprovalByOther: true}}
	require.Contains(t, ValidateSteps(steps), "only a step that needs an approval can need it from someone else")
	steps[1].Approval = true
	require.Empty(t, ValidateSteps(steps))

	const starter, other = 7, 8
	rollout := model.JobRun{UserID: starter, Steps: []model.RunStep{{}, {Approval: true}, {Approval: true, ApprovalByOther: true}}}
	require.True(t, MayApprove(rollout, 1, starter), "the default")
	require.True(t, MayApprove(rollout, 1, other))
	require.False(t, MayApprove(rollout, 2, starter))
	require.True(t, MayApprove(rollout, 2, other))

	now := time.Now()
	require.False(t, asksOthers(rollout))
	rollout.Asked = []model.Asked{{Step: 1, At: now.Add(-time.Hour)}, {Step: 2, At: now}}
	require.True(t, asksOthers(rollout), "only the latest question counts")
	rollout.Asked[0].At = now
	require.False(t, asksOthers(rollout))
}

// The option has to reach the run, however the rollout starts.
func TestPrepareRolloutKeepsApprovalByOther(t *testing.T) {
	for name, start := range map[string]Start{"by hand": ByHand, "by token": ByToken, "by schedule": Unattended} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			for range 3 {
				mock.ExpectQuery(`FROM "job_templates"`).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "job"}).
					AddRow(1, 7, "Ping", []byte(`{"client":"local","tgt":"*","tgtType":"glob","fun":"test.ping"}`)))
			}
			rollout := model.JobTemplate{UserID: 7, Steps: []model.RolloutStep{
				{JobID: 1, TimeLimit: 5}, {JobID: 1, TimeLimit: 5, Approval: true}, {JobID: 1, TimeLimit: 5, Approval: true, ApprovalByOther: true},
			}}
			steps, problem, err := PrepareRollout(t.Context(), database, model.AuthUser{ID: 7}, rollout, nil, start)
			require.NoError(t, err)
			require.Empty(t, problem)
			require.Len(t, steps, 3)
			require.False(t, steps[1].ApprovalByOther)
			require.True(t, steps[2].Approval && steps[2].ApprovalByOther)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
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
	step := newStep(rollout, 0, time.Now())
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

	conditional := func(conditions ...model.StepAfter) string {
		step := valid
		step.After = append([]model.StepAfter{}, conditions...)
		return ValidateSteps([]model.RolloutStep{valid, step, step})
	}
	require.Empty(t, conditional(), "steps can start together")
	require.Empty(t, conditional(after(0, "failure")))
	require.Contains(t, conditional(after(1, "success")), "Step 2: it can only follow")
	require.Contains(t, conditional(after(-1, "success")), "it can only follow")
	require.Contains(t, conditional(after(0, "maybe")), "not valid")
	require.Contains(t, conditional(after(0, "success"), after(0, "failure")), "same step")
	require.Contains(t, ValidateSteps([]model.RolloutStep{valid, {JobID: 1, TimeLimit: 60, After: []model.StepAfter{}, Approval: true}}), "needs no approval")
}

func TestTimedOutApprovalFollowsTheFailure(t *testing.T) {
	now := time.Now()
	rollout := model.JobRun{State: model.RunRunning, Deadline: now.Add(time.Hour), Steps: []model.RunStep{
		{Name: "Build"}, {Name: "Deploy", Approval: true, ApprovalTimeout: 60}, {Name: "Tell", After: []model.StepAfter{after(1, model.AfterFailure)}},
	}}
	timedOut := ran(rollout, good, bad)
	require.Equal(t, decision{start: []int{2}}, decide(rollout, timedOut, now))
	what := decide(rollout, ran(rollout, good, bad, good), now)
	require.Equal(t, model.RunSucceeded, what.state)
	require.Contains(t, what.message, "Step 2 of 3, Deploy, failed, so step 3, Tell, ran.")
}

func TestSpan(t *testing.T) {
	for minutes, said := range map[int]string{1: "1 minute", 90: "90 minutes", 60: "1 hour", 240: "4 hours", 24 * 60: "1 day", 7 * 24 * 60: "7 days"} {
		require.Equal(t, said, span(time.Duration(minutes)*time.Minute))
	}
}

func TestApprovalTimeoutNeedsAnApproval(t *testing.T) {
	steps := []model.RolloutStep{{JobID: 1, TimeLimit: 60}, {JobID: 2, TimeLimit: 60, ApprovalTimeout: 30}}
	require.Contains(t, ValidateSteps(steps), "only a step that needs an approval can wait for one")
	steps[1].Approval = true
	require.Empty(t, ValidateSteps(steps))
	steps[1].ApprovalTimeout = 8 * 24 * 60
	require.Contains(t, ValidateSteps(steps), "at most 7 days")
}
