package runs

import (
	"fmt"
	"slices"
	"strings"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

// The states of the steps that have no run, on top of those of a run.
const (
	StepWaiting  = "waiting"
	StepApproval = "approval"
	// StepSkipped means that the conditions of a step can't be met any more.
	StepSkipped = "skipped"
)

// Standing is how far a step of a rollout is.
type Standing struct {
	State string
	// Due is when the step can start, once its conditions are met.
	Due *time.Time
	// AskedAt is since when the step waits for an approval.
	AskedAt *time.Time

	finished time.Time
}

// conditions returns what a step waits for. Without a list, that is the success of the step before.
func conditions(index int, after []model.StepAfter) []model.StepAfter {
	if after == nil && index > 0 {
		return []model.StepAfter{{Step: index - 1, When: model.AfterSuccess}}
	}
	return append([]model.StepAfter{}, after...)
}

func approved(run model.JobRun, step int) bool {
	return slices.ContainsFunc(run.Approvals, func(approval model.Approval) bool { return approval.Step == step })
}

// MayApprove tells whether a step lets a user approve it who may approve the steps of the rollout
// otherwise. The user of a run is whoever started it: also the owner of a schedule or an API token.
func MayApprove(run model.JobRun, step int, user uint) bool {
	return !run.Steps[step].ApprovalByOther || run.UserID != user
}

// asksOthers tells whether the steps that asked last all need someone other than who started the rollout.
func asksOthers(run model.JobRun) bool {
	if len(run.Asked) == 0 {
		return false
	}
	last := run.Asked[len(run.Asked)-1].At
	return !slices.ContainsFunc(run.Asked, func(asked model.Asked) bool {
		return asked.At.Equal(last) && MayApprove(run, asked.Step, run.UserID)
	})
}

// approvalWait is how long a step waits for an approval.
func approvalWait(step model.RunStep) time.Duration {
	if step.ApprovalTimeout > 0 {
		return time.Duration(step.ApprovalTimeout) * time.Minute
	}
	return approvalLimit
}

// span says a duration in words, such as "4 hours" or "90 minutes".
func span(wait time.Duration) string {
	minutes := int(wait.Minutes())
	unit := func(count int, name string) string {
		if count == 1 {
			return "1 " + name
		}
		return fmt.Sprintf("%d %ss", count, name)
	}
	switch {
	case minutes%(24*60) == 0:
		return unit(minutes/(24*60), "day")
	case minutes%60 == 0:
		return unit(minutes/60, "hour")
	}
	return unit(minutes, "minute")
}

// stillAsking tells whether a rollout still waits for an approval of a step that has no run.
func stillAsking(run model.JobRun, steps []model.JobRun) bool {
	return slices.ContainsFunc(run.Asked, func(asked model.Asked) bool {
		return !approved(run, asked.Step) && !slices.ContainsFunc(steps, func(step model.JobRun) bool { return step.Step == asked.Step })
	})
}

// deadline is the end of a rollout. The time limits don't count while it waits for someone.
func deadline(run model.JobRun, now time.Time) time.Time {
	if run.WaitingSince == nil {
		return run.Deadline
	}
	return run.Deadline.Add(now.Sub(*run.WaitingSince))
}

// Standings tells how far the steps of a rollout are. Steps only follow earlier ones, so that a
// single pass is enough.
func Standings(run model.JobRun, started []model.JobRun) []Standing {
	runs := make(map[int]model.JobRun, len(started))
	for _, step := range started {
		runs[step.Step] = step
	}
	standings := make([]Standing, len(run.Steps))
	for i, step := range run.Steps {
		if begun, ok := runs[i]; ok {
			standings[i] = Standing{State: begun.State}
			if begun.FinishedAt != nil {
				standings[i].finished = *begun.FinishedAt
			}
			continue
		}
		if !slices.Contains(unfinished, run.State) {
			standings[i] = Standing{State: StepSkipped}
			continue
		}
		standings[i] = stand(step, conditions(i, step.After), standings[:i], run.CreatedAt)
		if standings[i].Due == nil || !step.Approval || approved(run, i) {
			continue
		}
		if at := slices.IndexFunc(run.Asked, func(asked model.Asked) bool { return asked.Step == i }); at >= 0 {
			standings[i].State, standings[i].AskedAt = StepApproval, &run.Asked[at].At
		}
	}
	return standings
}

// stand judges the conditions of a step that hasn't started.
func stand(step model.RunStep, after []model.StepAfter, before []Standing, start time.Time) Standing {
	met, lost, last := 0, 0, start
	for _, condition := range after {
		parent := before[condition.Step]
		succeeded, failed := parent.State == model.RunSucceeded, parent.State == model.RunFailed
		switch {
		case (succeeded && condition.When != model.AfterFailure) || (failed && condition.When != model.AfterSuccess):
			// One condition is met as soon as the first step ends, all of them with the last one.
			if met == 0 || parent.finished.Before(last) == step.Any {
				last = parent.finished
			}
			met++
		case succeeded || failed || parent.State == StepSkipped:
			lost++
		}
	}
	switch {
	case (step.Any && met > 0) || met == len(after):
		due := last.Add(time.Duration(step.Wait) * time.Minute)
		return Standing{State: StepWaiting, Due: &due}
	case lost > 0 && (!step.Any || lost == len(after)):
		return Standing{State: StepSkipped}
	}
	return Standing{State: StepWaiting}
}

// decision is what comes next in a rollout: steps to start, steps to ask an approval for, or the end.
// Without any, the rollout has to wait.
type decision struct {
	start, ask []int
	// expire are the steps that waited too long for an approval. They count as failed.
	expire   []int
	state    string
	message  string
	problems []model.RunProblem
}

// decide looks at the steps of a rollout that started so far.
func decide(run model.JobRun, started []model.JobRun, now time.Time) decision {
	// The time limits don't count for the others either while a step is queued.
	run.Deadline = run.Deadline.Add(queuedFor(started, now))
	standings := Standings(run, started)
	what, running, waiting, over := decision{}, false, false, ""
	for i, standing := range standings {
		switch {
		case slices.Contains(unfinished, standing.State):
			running = true
		case standing.State == StepApproval && now.Sub(*standing.AskedAt) >= approvalWait(run.Steps[i]):
			what.expire = append(what.expire, i)
		case standing.State == StepApproval:
			waiting = true
		case standing.Due == nil:
		case now.After(deadline(run, now)):
			over = fmt.Sprintf("The time limit was reached before step %d of %d could start.", i+1, len(run.Steps))
		case now.Before(*standing.Due):
			waiting = true
		case run.Steps[i].Approval && !approved(run, i):
			what.ask = append(what.ask, i)
		default:
			what.start = append(what.start, i)
		}
	}
	switch {
	case over != "" && running:
		// The steps that run are still part of the result.
		return decision{}
	case over != "":
		return decision{state: model.RunFailed, message: over}
	case running || waiting || len(what.start) > 0 || len(what.ask) > 0 || len(what.expire) > 0:
		return what
	}
	return conclude(run, started, standings)
}

// conclude judges a rollout that is over. A step may fail if another one ran because of that.
func conclude(run model.JobRun, started []model.JobRun, standings []Standing) decision {
	what := decision{state: model.RunSucceeded}
	var failed, handled []string
	for _, step := range started {
		if step.State != model.RunFailed {
			continue
		}
		name := fmt.Sprintf("Step %d of %d, %s, failed", step.Step+1, len(run.Steps), step.Name)
		handler := -1
		for i, other := range run.Steps {
			if standings[i].State != StepSkipped && slices.Contains(other.After, model.StepAfter{Step: step.Step, When: model.AfterFailure}) {
				handler = i
				break
			}
		}
		if handler >= 0 {
			handled = append(handled, fmt.Sprintf("%s, so step %d, %s, ran.", name, handler+1, run.Steps[handler].Name))
			continue
		}
		message := name + "."
		if stoppedAll(run, standings, step.Step) {
			message += " The steps after it didn't run."
		}
		if step.Message != "" {
			message += " " + step.Message
		}
		failed = append(failed, message)
		what.problems = append(what.problems, step.Problems...)
	}
	if len(failed) > 0 {
		what.state = model.RunFailed
	}
	what.message = strings.Join(append(failed, handled...), " ")
	return what
}

// stoppedAll tells whether steps follow a step, directly or not, and none of them ran.
func stoppedAll(run model.JobRun, standings []Standing, step int) bool {
	following := map[int]bool{step: true}
	for i := step + 1; i < len(run.Steps); i++ {
		if !slices.ContainsFunc(conditions(i, run.Steps[i].After), func(after model.StepAfter) bool { return following[after.Step] }) {
			continue
		}
		if standings[i].State != StepSkipped {
			return false
		}
		following[i] = true
	}
	return len(following) > 1
}
