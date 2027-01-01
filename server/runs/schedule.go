package runs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // The container has no time zones of its own.

	"github.com/PaulChristophel/agartha/server/audit"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/PaulChristophel/agartha/server/survey"
	"github.com/PaulChristophel/agartha/server/webhooks"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// maxDelay is how late a job may start, for example after an outage. It shouldn't start in the
	// middle of the day if it was meant for the night.
	maxDelay = 10 * time.Minute
	// maxClaimed limits what one server starts at once.
	maxClaimed = 20
)

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// Next returns when a cron expression comes up next after a time, or an error to show.
func Next(expression, zone string, after time.Time) (time.Time, error) {
	// "Local" is the time zone of the server, which says nothing to users.
	location, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		return time.Time{}, errors.New("the time zone is not known")
	}
	// The parser would accept another time zone in front of the expression.
	if strings.Contains(expression, "=") {
		return time.Time{}, errors.New("the cron expression is not valid")
	}
	schedule, err := cronParser.Parse(sundays(expression))
	if err != nil {
		return time.Time{}, errors.New("the cron expression is not valid")
	}
	next := schedule.Next(after.In(location))
	if next.IsZero() {
		return next, errors.New("the cron expression never comes up")
	}
	return next, nil
}

// sundays writes the weekday 7 as 0, because cron takes both for Sunday and the parser only 0.
func sundays(expression string) string {
	fields := strings.Fields(expression)
	if len(fields) != 5 {
		return expression
	}
	days := strings.Split(fields[4], ",")
	for i, day := range days {
		if from, ok := strings.CutSuffix(day, "-7"); ok && from != "7" {
			days[i] = from + "-6,0"
		} else if day == "7" {
			days[i] = "0"
		}
	}
	fields[4] = strings.Join(days, ",")
	return strings.Join(fields, " ")
}

// startDue starts the jobs whose time has come.
func (s *Service) startDue(ctx context.Context) error {
	var claimed []model.JobRun
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		claimed = nil
		var due []model.JobSchedule
		// Other servers skip the locked rows, and see the next time afterwards.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("enabled AND next_run <= ?", time.Now()).Order("next_run").Limit(maxClaimed).Find(&due).Error
		if err != nil {
			return err
		}
		for _, schedule := range due {
			run, err := s.claim(tx, schedule)
			if err != nil {
				return err
			}
			claimed = append(claimed, run)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, run := range claimed {
		s.begin(run)
	}
	return nil
}

// begin goes on with the stored run of a schedule. If it is queued, there is nothing to do yet.
func (s *Service) begin(run model.JobRun) {
	switch run.State {
	case model.RunMissed:
		// Everyone knows about a freeze, and a frequent schedule would tell about it all the time.
		if !run.Frozen {
			s.pending.Go(func() { s.tell(run) })
		}
	case model.RunStarting:
		s.pending.Go(func() { s.runSchedule(run) })
	}
}

// hold locks a schedule, so that two servers don't both find that nothing of it runs.
func hold(tx *gorm.DB, id uint) error {
	var locked model.JobSchedule
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&locked, id).Error
}

// claim stores the run and when the schedule comes up next.
func (s *Service) claim(tx *gorm.DB, schedule model.JobSchedule) (model.JobRun, error) {
	now := time.Now()
	due := *schedule.NextRun
	var job model.JobTemplate
	if err := tx.Select("id", "name").First(&job, schedule.JobID).Error; err != nil {
		return model.JobRun{}, fmt.Errorf("load the job of schedule %d: %w", schedule.ID, err)
	}
	run := newRun(schedule, job.Name)
	if now.Sub(due) > maxDelay {
		miss(&run, "Agartha wasn't running at the time.")
	} else if err := placeScheduled(tx, &run); err != nil {
		return run, err
	}
	if err := tx.Omit("User", "Schedule", "Parent").Create(&run).Error; err != nil {
		return run, err
	}
	schedule.NextRun = nil
	if schedule.Cron != "" {
		if next, err := Next(schedule.Cron, schedule.TimeZone, now); err == nil {
			schedule.NextRun = &next
		}
	}
	schedule.Enabled = schedule.NextRun != nil
	return run, tx.Model(&schedule).Select("NextRun", "Enabled").UpdateColumns(&schedule).Error
}

func miss(run *model.JobRun, message string) {
	now := time.Now()
	run.State, run.FinishedAt, run.Message = model.RunMissed, &now, message
}

// placeScheduled is place for a run whose time has come. It is missed if the one before hasn't
// finished, even if that one is only queued, so that a slow job doesn't pile up. The caller has to
// hold a lock on the schedule.
func placeScheduled(tx *gorm.DB, run *model.JobRun) error {
	var before int64
	if err := tx.Model(&model.JobRun{}).Where("schedule_id = ? AND state IN ?", *run.ScheduleID, unfinished).Count(&before).Error; err != nil {
		return err
	}
	if before > 0 {
		miss(run, "The previous run hadn't finished.")
		rules, err := loadRules(tx, *run)
		if err != nil {
			return err
		}
		run.Frozen = rules.frozenBy(*run, nil) != nil
		return nil
	}
	err := place(tx, run)
	if frozen, ok := errors.AsType[*FrozenError](err); ok {
		miss(run, frozen.Error())
		run.Frozen = true
		return nil
	}
	if errors.Is(err, ErrBusy) {
		miss(run, "Another run of the same job hadn't finished.")
		return nil
	}
	return err
}

func newRun(schedule model.JobSchedule, name string) model.JobRun {
	return model.JobRun{
		UserID: schedule.UserID, ScheduleID: &schedule.ID, SavedJobID: &schedule.JobID, Name: name, State: model.RunStarting,
		Minions: []string{}, Problems: []model.RunProblem{},
		Deadline: time.Now().Add(time.Duration(schedule.TimeLimit) * time.Minute),
	}
}

// Answers fills what a webhook told into the answers of a schedule. Without a webhook, such as when
// the owner runs the schedule by hand, the placeholders become empty.
func Answers(answers map[string]any, trigger map[string]string) map[string]any {
	questions := make([]model.SurveyQuestion, len(webhooks.Names))
	values := map[string]any{}
	for i, name := range webhooks.Names {
		questions[i].Variable = name
		values[name] = trigger[name]
	}
	filled := survey.Command(model.JobCommand{Kwargs: answers}, questions, values).Kwargs
	if filled == nil {
		filled = map[string]any{}
	}
	return filled
}

func triggered(run model.JobRun) string {
	if len(run.Trigger) == 0 {
		return ""
	}
	return ", after " + webhooks.Describe(run.Trigger)
}

// Trigger runs the job of a schedule after a webhook. If the previous run hasn't finished, the run
// only shows as missed.
func (s *Service) Trigger(ctx context.Context, schedule model.JobSchedule, trigger map[string]string) (model.JobRun, error) {
	run := newRun(schedule, schedule.Job.Name)
	run.Trigger = trigger
	s.wantReport(&run, schedule)
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := hold(tx, schedule.ID); err != nil {
			return err
		}
		if err := placeScheduled(tx, &run); err != nil {
			return err
		}
		return create(tx, &run, nil)
	})
	if err != nil {
		return run, fmt.Errorf("store the run: %w", err)
	}
	s.begin(run)
	return run, nil
}

// StartSchedule runs the job of a schedule now, in the same way as when its time comes. It can return
// ErrBusy or a FrozenError, because whoever asked for it is there to try again.
func (s *Service) StartSchedule(ctx context.Context, schedule model.JobSchedule, name string, start Start) (model.JobRun, error) {
	run := newRun(schedule, name)
	run.ByHand = start == ByHand
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := hold(tx, schedule.ID); err != nil {
			return err
		}
		if err := place(tx, &run); err != nil {
			return err
		}
		return create(tx, &run, nil)
	})
	if err != nil {
		return run, fmt.Errorf("store the run: %w", err)
	}
	s.begin(run)
	return run, nil
}

func (s *Service) runSchedule(run model.JobRun) {
	var schedule model.JobSchedule
	err := s.database.WithContext(s.work).Preload("User").Preload("Job").First(&schedule, *run.ScheduleID).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		s.finish(run, model.RunFailed, "The schedule was deleted.")
		return
	case err != nil:
		s.report("load a schedule", err)
		s.finish(run, model.RunFailed, "The schedule can't be loaded.")
		return
	case schedule.Job.UserID != schedule.UserID:
		// Someone else could change the job, and would so get the rights of this user.
		s.finish(run, model.RunFailed, "The saved job belongs to someone else.")
		return
	case !schedule.User.IsActive:
		s.finish(run, model.RunFailed, "The account of the owner is disabled.")
		return
	}
	if problem := Unattended.CheckJob(schedule.User, schedule.Job); problem != "" {
		s.finish(run, model.RunFailed, problem)
		return
	}
	if len(schedule.Job.Steps) > 0 {
		s.scheduleRollout(run, schedule)
		return
	}
	command, playbook, problem := survey.Apply(schedule.Job, Answers(schedule.Answers, run.Trigger))
	if problem != "" {
		s.finish(run, model.RunFailed, "The answers of the schedule don't fit the survey of the job any more: "+problem)
		return
	}
	problem, err = ResolveTarget(s.work, s.database, schedule.User, &command, playbook, Unattended)
	if err != nil {
		s.report("load the inventory of a schedule", err)
		problem = "The inventory can't be loaded."
	}
	if problem != "" {
		s.finish(run, model.RunFailed, problem)
		return
	}
	ready, err := s.settle(s.work, &run, playbook)
	if err != nil {
		s.report("find a slot on a runner", err)
		s.finish(run, model.RunFailed, "The limit of the runner can't be checked.")
		return
	}
	if !ready {
		return
	}
	job := Job{Name: schedule.Job.Name, Command: command, Playbook: playbook}
	summary, payload := job.Name, map[string]any(nil)
	if job.Playbook == nil {
		payload = saltapi.Payload(job.Command)
	} else {
		summary = Summary(job.Name, *job.Playbook)
	}
	entry := audit.StartJob(s.work, s.database, schedule.User, "schedule.run", summary+triggered(run), payload)
	s.execute(run, schedule.User, job, entry, Unattended, s.signInAs(schedule.User))
}

// Summary describes a playbook run for the audit log.
func Summary(name string, job model.PlaybookJob) string {
	version, verb, place := "latest version", "run", ""
	if job.Version > 0 {
		version = fmt.Sprintf("version %d", job.Version)
	}
	if job.Check {
		verb = "check"
	}
	if job.Place == model.OnMaster {
		place = " from the master"
	}
	target := job.Tgt
	if job.Devices != nil {
		target, place = fmt.Sprintf("the %d devices of inventory %s", len(job.Devices.List.Devices), job.Tgt), " from "+job.Devices.Runner
		if job.Limit != "" {
			place = ", limited to " + shorten(job.Limit) + "," + place
		}
	}
	if job.Inventory != nil {
		place += fmt.Sprintf(", with the variables and groups of inventory %d", job.InventoryID)
	}
	return fmt.Sprintf("%s: %s playbook %d, %s, on %s%s", name, verb, job.PlaybookID, version, target, place)
}

// shorten keeps long lists of hosts from filling the audit log.
func shorten(text string) string {
	if len(text) > 200 {
		return text[:200] + "…"
	}
	return text
}
