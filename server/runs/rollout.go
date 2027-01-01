package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/audit"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/PaulChristophel/agartha/server/survey"
	"github.com/PaulChristophel/agartha/server/teams"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	maxSteps       = 20
	maxStepMinutes = 7 * 24 * 60
	// slack is for signing in and for noticing results, on top of the time limits of the steps.
	slack = 10 * time.Minute
	// approvalLimit is how long a step waits for an approval without a time limit of its own.
	approvalLimit = 7 * 24 * time.Hour
)

// ValidateSteps returns what is wrong with the steps of a rollout, or an empty text. It doesn't look
// at the jobs that they name.
func ValidateSteps(steps []model.RolloutStep) string {
	if len(steps) == 0 || len(steps) > maxSteps {
		return fmt.Sprintf("A rollout has between 1 and %d steps.", maxSteps)
	}
	for i, step := range steps {
		problem := ""
		switch {
		case step.JobID == 0:
			problem = "choose a saved job."
		case step.Wait < 0 || step.Wait > maxStepMinutes:
			problem = "the wait can't be longer than 7 days."
		case i == 0 && len(step.After) > 0:
			problem = "the first step can't follow another one."
		case len(conditions(i, step.After)) == 0 && step.Wait > 0:
			problem = "a step that starts with the rollout has nothing to wait for."
		case len(conditions(i, step.After)) == 0 && step.Approval:
			problem = "a step that starts with the rollout needs no approval, because someone starts it."
		case step.ApprovalTimeout < 0 || step.ApprovalTimeout > maxStepMinutes:
			problem = "the approval can take at most 7 days."
		case step.ApprovalTimeout > 0 && !step.Approval:
			problem = "only a step that needs an approval can wait for one."
		case step.ApprovalByOther && !step.Approval:
			problem = "only a step that needs an approval can need it from someone else."
		case step.TimeLimit < 1 || step.TimeLimit > maxStepMinutes:
			problem = "the time limit must be between 1 minute and 7 days."
		case step.Tgt != "" && (strings.TrimSpace(step.Tgt) == "" || !slices.Contains(targetTypes, step.TgtType)):
			problem = "the target is not valid."
		}
		seen := map[int]bool{}
		for _, after := range step.After {
			switch {
			case after.Step < 0 || after.Step >= i:
				problem = "it can only follow steps that come earlier in the list."
			case seen[after.Step]:
				problem = "it has two conditions for the same step."
			case !slices.Contains([]string{model.AfterSuccess, model.AfterFailure, model.AfterEnd}, after.When):
				problem = "a condition is not valid."
			}
			seen[after.Step] = true
		}
		if problem != "" {
			return fmt.Sprintf("Step %d: %s", i+1, problem)
		}
	}
	return ""
}

// CheckSteps tells whether the user can use the jobs of the steps. It returns what is wrong, or an
// empty text. Steps that are known from before are left alone.
func CheckSteps(ctx context.Context, database *gorm.DB, user model.AuthUser, steps, known []model.RolloutStep) (string, error) {
	for i, step := range steps {
		if slices.ContainsFunc(known, func(old model.RolloutStep) bool {
			return old.JobID == step.JobID && old.Tgt == step.Tgt && old.TgtType == step.TgtType
		}) {
			continue
		}
		job, problem, err := stepJob(ctx, database, user, step)
		if err != nil {
			return "", err
		}
		if problem == "" && step.Tgt != "" && job.Playbook == nil && !targeted(job.Job) {
			problem = noTarget(job.Name)
		}
		if problem == "" && step.Tgt != "" {
			target := model.JobCommand{Client: "local", Tgt: step.Tgt, TgtType: step.TgtType}
			if job.Playbook != nil {
				retarget(job.Playbook, step)
			}
			if problem, err = CheckTarget(ctx, database, user, target, job.Playbook, ByHand); err != nil {
				return "", err
			}
		}
		if problem != "" {
			return fmt.Sprintf("Step %d: %s", i+1, problem), nil
		}
	}
	return "", nil
}

func targeted(command model.JobCommand) bool {
	return command.Client == "local" || command.Client == "ssh"
}

// retarget moves a playbook to the target of a step. It keeps the variables and groups of its inventory,
// so that a rollout can start with a part of that.
func retarget(playbook *model.PlaybookJob, step model.RolloutStep) {
	if playbook.TgtType == model.TargetInventory && step.TgtType != model.TargetInventory && playbook.Place != model.OnRunner {
		if id, err := strconv.ParseUint(playbook.Tgt, 10, 63); err == nil {
			playbook.InventoryID = uint(id)
		}
	}
	playbook.Tgt, playbook.TgtType = step.Tgt, step.TgtType
}

func noTarget(name string) string {
	return name + " runs on the Salt master, so it can't have another target."
}

func stepJob(ctx context.Context, database *gorm.DB, user model.AuthUser, step model.RolloutStep) (model.JobTemplate, string, error) {
	var job model.JobTemplate
	err := database.WithContext(ctx).Where(teams.Visible(model.SharedJob, user.ID)).First(&job, step.JobID).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return job, "The saved job was deleted or isn't shared any more.", nil
	case err != nil:
		return job, "", err
	case len(job.Steps) > 0:
		return job, "A rollout can't be a step of another one.", nil
	}
	return job, "", nil
}

// PrepareRollout answers the surveys and returns the steps as they will run, so that later changes
// of the jobs and playbooks don't reach a rollout that already started. Instead, it can return what
// is wrong. What the steps may use depends on how the rollout starts, because others would otherwise
// get the user's rights.
func PrepareRollout(ctx context.Context, database *gorm.DB, user model.AuthUser, rollout model.JobTemplate, answers map[string]any, start Start) ([]model.RunStep, string, error) {
	values, problem := survey.Resolve(rollout.Survey, answers)
	if problem != "" {
		return nil, problem, nil
	}
	// The steps check the answers again, so they get them as they were given.
	given := map[string]any{}
	for _, question := range rollout.Survey {
		if _, ok := values[question.Variable]; !ok {
			continue
		}
		if answer := answers[question.Variable]; answer != nil && answer != "" {
			given[question.Variable] = answer
		} else {
			given[question.Variable] = question.Default
		}
	}
	steps := make([]model.RunStep, 0, len(rollout.Steps))
	for i, step := range rollout.Steps {
		if step.Tgt != "" {
			step.Tgt = survey.Command(model.JobCommand{Tgt: step.Tgt}, rollout.Survey, values).Tgt
		}
		prepared, problem, err := prepareStep(ctx, database, user, i, step, given, start)
		if err != nil {
			return nil, "", err
		}
		if problem != "" {
			return nil, fmt.Sprintf("Step %d: %s", i+1, problem), nil
		}
		steps = append(steps, prepared)
	}
	return steps, "", nil
}

func prepareStep(ctx context.Context, database *gorm.DB, user model.AuthUser, index int, step model.RolloutStep, given map[string]any, start Start) (model.RunStep, string, error) {
	job, problem, err := stepJob(ctx, database, user, step)
	if err != nil || problem != "" {
		return model.RunStep{}, problem, err
	}
	if problem := start.CheckJob(user, job); problem != "" {
		return model.RunStep{}, problem, nil
	}
	answers := map[string]any{}
	for _, question := range job.Survey {
		if answer, ok := given[question.Variable]; ok {
			answers[question.Variable] = answer
		} else if answer, ok := step.Answers[question.Variable]; ok {
			answers[question.Variable] = answer
		}
	}
	command, playbook, problem := survey.Apply(job, answers)
	if problem != "" {
		return model.RunStep{}, job.Name + ": " + problem, nil
	}
	prepared := model.RunStep{
		JobID: job.ID, Name: job.Name, Command: command, Playbook: playbook, After: conditions(index, step.After), Any: step.Any,
		Wait: step.Wait, Approval: step.Approval, ApprovalByOther: step.ApprovalByOther, TimeLimit: step.TimeLimit, ApprovalTimeout: step.ApprovalTimeout,
	}
	if playbook == nil {
		switch {
		case step.Tgt != "" && !targeted(command):
			return prepared, noTarget(job.Name), nil
		case step.Tgt != "":
			prepared.Command.Tgt, prepared.Command.TgtType = step.Tgt, step.TgtType
		}
		if strings.TrimSpace(command.Fun) == "" || (targeted(command) && strings.TrimSpace(prepared.Command.Tgt) == "") {
			return prepared, job.Name + ": The command needs a function and a target.", nil
		}
		problem, err := ResolveTarget(ctx, database, user, &prepared.Command, nil, start)
		return prepared, problem, err
	}
	for _, question := range job.Survey {
		// What someone answered for the whole rollout wins.
		if _, ok := given[question.Variable]; !ok {
			prepared.Accepts = append(prepared.Accepts, question)
		}
	}
	if step.Tgt != "" {
		retarget(playbook, step)
	}
	if problem := ValidatePlaybook(*playbook); problem != "" {
		return prepared, job.Name + ": " + problem, nil
	}
	if problem, err := ResolveTarget(ctx, database, user, &prepared.Command, playbook, start); err != nil || problem != "" {
		return prepared, problem, err
	}
	stored, err := playbooks.Load(ctx, database, user, playbook.PlaybookID, playbook.Version)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return prepared, "", err
		}
		return prepared, job.Name + ": " + sentence(err), nil
	}
	if err := start.checkPlaybook(user, *playbook, stored); err != nil {
		return prepared, job.Name + ": " + sentence(err), nil
	}
	playbook.Version = stored.ContentVersion
	problem, err = CheckCredentials(ctx, database, user, playbook)
	if problem != "" {
		problem = job.Name + ": Credentials: " + problem
	}
	return prepared, problem, err
}

// NeedsMaster tells whether a step runs a playbook from the Salt master.
func NeedsMaster(steps []model.RunStep) bool {
	return slices.ContainsFunc(steps, func(step model.RunStep) bool {
		return step.Playbook != nil && step.Playbook.Place == model.OnMaster
	})
}

// StartRollout stores a rollout. The service then runs its steps as their conditions are met. It signs in to
// Salt as the user for each, because the rollout can take longer than a browser session. While another
// run of the job goes on, the rollout can be queued, or refused with ErrBusy. A change
// freeze can do the same, with a FrozenError.
func (s *Service) StartRollout(ctx context.Context, user model.AuthUser, job model.JobTemplate, steps []model.RunStep, request *Request, start Start) (model.JobRun, error) {
	limit := slack
	for _, step := range steps {
		limit += time.Duration(step.Wait+step.TimeLimit) * time.Minute
	}
	run := model.JobRun{
		UserID: user.ID, SavedJobID: &job.ID, NotifiesJob: true, Name: job.Name, State: model.RunRunning, Steps: steps, ByHand: start == ByHand,
		Minions: []string{}, Problems: []model.RunProblem{}, Deadline: time.Now().Add(limit),
	}
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := place(tx, &run); err != nil {
			return err
		}
		return create(tx, &run, request)
	})
	if err != nil {
		return run, fmt.Errorf("store the rollout: %w", err)
	}
	if run.State == model.RunQueued {
		return run, nil
	}
	s.pending.Go(func() { s.report("advance rollouts", s.advance(s.work)) })
	return run, nil
}

// StopRollout keeps the remaining steps of a rollout from starting. It returns false if the rollout
// was over already.
func (s *Service) StopRollout(run model.JobRun, username string) bool {
	if !s.finish(run, model.RunFailed, username+" stopped the rollout. Steps that had already started go on.") {
		return false
	}
	s.pending.Go(func() { s.report("end queued steps", s.dispatch(s.work)) })
	return true
}

// ErrNotWaiting tells that a rollout doesn't wait for this approval, or not any more.
var ErrNotWaiting = errors.New("the rollout isn't waiting for this approval")

// ErrOwnRollout tells that a step needs the approval of someone other than who started the rollout.
var ErrOwnRollout = errors.New("you started this rollout, and this step needs the approval of someone else")

// Approve lets a rollout go on with a step, counted from 0. Whether the user may approve the steps of
// the rollout at all is up to the caller.
func (s *Service) Approve(ctx context.Context, id uint, step int, user model.AuthUser) error {
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var run model.JobRun
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("state = ? AND waiting_since IS NOT NULL", model.RunRunning).First(&run, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotWaiting
		}
		if err != nil {
			return err
		}
		asked := func(step int) bool {
			return slices.ContainsFunc(run.Asked, func(asked model.Asked) bool { return asked.Step == step }) && !approved(run, step)
		}
		if !asked(step) {
			return ErrNotWaiting
		}
		if !MayApprove(run, step, user.ID) {
			return ErrOwnRollout
		}
		// A step whose approval timed out has a failed run already.
		var ran int64
		if err := tx.Model(&model.JobRun{}).Where("parent_id = ? AND step = ?", run.ID, step).Count(&ran).Error; err != nil {
			return err
		}
		if ran > 0 {
			return ErrNotWaiting
		}
		now := time.Now()
		run.Approvals = append(run.Approvals, model.Approval{Step: step, By: user.Username, At: now})
		if !slices.ContainsFunc(run.Asked, func(other model.Asked) bool { return asked(other.Step) }) {
			run.Deadline, run.WaitingSince = deadline(run, now), nil
		}
		return tx.Model(&run).Select("Deadline", "WaitingSince", "Approvals").UpdateColumns(&run).Error
	})
	if err == nil {
		s.pending.Go(func() { s.report("advance rollouts", s.advance(s.work)) })
	}
	return err
}

// scheduleRollout turns the run of a schedule into a rollout.
func (s *Service) scheduleRollout(run model.JobRun, schedule model.JobSchedule) {
	entry := audit.StartJob(s.work, s.database, schedule.User, "schedule.run", schedule.Job.Name+": rollout"+triggered(run), nil)
	fail := func(message string) {
		audit.FinishJob(context.WithoutCancel(s.work), s.database, entry, 500, message, "")
		s.finish(run, model.RunFailed, message)
	}
	steps, problem, err := PrepareRollout(s.work, s.database, schedule.User, schedule.Job, Answers(schedule.Answers, run.Trigger), Unattended)
	if err != nil {
		s.report("prepare a rollout", err)
		fail("The rollout can't be loaded.")
		return
	}
	if problem != "" {
		fail(problem)
		return
	}
	run.State, run.Steps = model.RunRunning, steps
	err = s.database.WithContext(s.work).Model(&run).Where("state = ?", model.RunStarting).Select("State", "Steps").Updates(&run).Error
	if err != nil {
		s.report("start a rollout", err)
		fail("The rollout can't be started.")
		return
	}
	audit.FinishJob(context.WithoutCancel(s.work), s.database, entry, 200, "", "")
	s.report("advance rollouts", s.advance(s.work))
}

// advance starts the steps of rollouts whose conditions are met, and ends the rollouts where nothing is left to do.
func (s *Service) advance(ctx context.Context) error {
	type ending struct {
		run  model.JobRun
		what decision
	}
	var ended []ending
	var started, asking, expired []model.JobRun
	queued := false
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ended, started, asking, expired, queued = nil, nil, nil, nil, false
		var rollouts []model.JobRun
		// Other servers skip the locked rows, so that a step starts only once.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("state = ? AND steps IS NOT NULL", model.RunRunning).Order("id").Find(&rollouts).Error
		if err != nil {
			return err
		}
		for _, run := range rollouts {
			var steps []model.JobRun
			if err := tx.Where("parent_id = ?", run.ID).Order("step").Find(&steps).Error; err != nil {
				return err
			}
			now := time.Now()
			what := decide(run, steps, now)
			if what.state != "" {
				ended = append(ended, ending{run, what})
			}
			if len(what.ask) > 0 {
				for _, step := range what.ask {
					run.Asked = append(run.Asked, model.Asked{Step: step, At: now})
				}
				if run.WaitingSince == nil {
					run.WaitingSince = &now
				}
				if err := tx.Model(&run).Select("WaitingSince", "Asked").UpdateColumns(&run).Error; err != nil {
					return err
				}
				asking = append(asking, run)
			}
			if len(what.expire) > 0 {
				for _, index := range what.expire {
					step := newStep(run, index, now)
					step.State, step.FinishedAt, step.Deadline = model.RunFailed, &now, now
					step.Message = "Nobody approved it within " + span(approvalWait(run.Steps[index])) + "."
					if err := tx.Omit("User", "Schedule", "Parent").Create(&step).Error; err != nil {
						return err
					}
					steps = append(steps, step)
				}
				if !stillAsking(run, steps) {
					run.Deadline, run.WaitingSince = deadline(run, now), nil
					if err := tx.Model(&run).Select("Deadline", "WaitingSince").UpdateColumns(&run).Error; err != nil {
						return err
					}
				}
				expired = append(expired, run)
			}
			run.Deadline = run.Deadline.Add(queuedFor(steps, now))
			for _, index := range what.start {
				step := newStep(run, index, now)
				rules, err := loadRules(tx, step)
				if err != nil {
					return err
				}
				// Whether it has to wait is decided afterwards: nobody may take the lock of the queue
				// while holding a rollout.
				if rules.concern(step, &run) {
					step.State, step.QueuedSince, queued = model.RunQueued, &now, true
				}
				if err := tx.Omit("User", "Schedule", "Parent").Create(&step).Error; err != nil {
					return err
				}
				if step.State != model.RunQueued {
					started = append(started, step)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, item := range ended {
		item.run.Problems = append([]model.RunProblem{}, item.what.problems...)
		s.finish(item.run, item.what.state, item.what.message)
	}
	for _, run := range asking {
		s.pending.Go(func() { s.tell(run) })
	}
	for _, run := range started {
		s.pending.Go(func() { s.runStep(run) })
	}
	if queued {
		s.pending.Go(func() { s.report("start queued runs", s.dispatch(s.work)) })
	}
	if len(expired) > 0 {
		// The failed steps may let others start, or end the rollout.
		s.pending.Go(func() { s.report("advance rollouts", s.advance(s.work)) })
	}
	return nil
}

func newStep(rollout model.JobRun, index int, now time.Time) model.JobRun {
	step := rollout.Steps[index]
	end := now.Add(time.Duration(step.TimeLimit) * time.Minute)
	if last := deadline(rollout, now); last.Before(end) {
		end = last
	}
	run := model.JobRun{
		UserID: rollout.UserID, ParentID: &rollout.ID, Step: index, Name: step.Name, State: model.RunStarting,
		Playbook: step.Playbook, Command: &step.Command,
		Minions: []string{}, Problems: []model.RunProblem{}, Deadline: end,
	}
	if step.JobID != 0 {
		run.StepJobID = &step.JobID
	}
	book(&run, step.Playbook)
	return run
}

func (s *Service) runStep(run model.JobRun) {
	var user model.AuthUser
	if err := s.database.WithContext(s.work).First(&user, run.UserID).Error; err != nil {
		s.report("load the user of a rollout", err)
		s.finish(run, model.RunFailed, "The user can't be loaded.")
		return
	}
	if !user.IsActive {
		s.finish(run, model.RunFailed, "The account of the owner is disabled.")
		return
	}
	problem, err := s.receive(s.work, &run)
	if err != nil {
		s.report("read the values of earlier steps", err)
		problem = "The values of earlier steps can't be loaded."
	}
	if problem != "" {
		s.finish(run, model.RunFailed, problem)
		return
	}
	job := Job{Name: run.Name, Playbook: run.Playbook}
	summary, payload := job.Name, map[string]any(nil)
	if job.Playbook == nil {
		job.Command = *run.Command
		payload = saltapi.Payload(job.Command)
	} else {
		summary = Summary(job.Name, *job.Playbook)
	}
	entry := audit.StartJob(s.work, s.database, user, "rollout.step", summary, payload)
	s.execute(run, user, job, entry, Unattended, s.signInAs(user))
}
