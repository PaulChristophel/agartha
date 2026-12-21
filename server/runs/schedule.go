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
		if run.State == model.RunMissed {
			s.pending.Go(func() { s.tell(run) })
			continue
		}
		s.pending.Go(func() { s.runSchedule(run) })
	}
	return nil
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
	var unfinished int64
	if err := tx.Model(&model.JobRun{}).Where("schedule_id = ? AND state IN ?", schedule.ID, active).Count(&unfinished).Error; err != nil {
		return run, err
	}
	switch {
	case now.Sub(due) > maxDelay:
		run.Message = "Agartha wasn't running at the time."
	case unfinished > 0:
		run.Message = "The previous run hadn't finished."
	}
	if run.Message != "" {
		run.State, run.FinishedAt = model.RunMissed, &now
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
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Two webhooks at the same time must not both find nothing running.
		var locked model.JobSchedule
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&locked, schedule.ID).Error; err != nil {
			return err
		}
		var unfinished int64
		if err := tx.Model(&model.JobRun{}).Where("schedule_id = ? AND state IN ?", schedule.ID, active).Count(&unfinished).Error; err != nil {
			return err
		}
		if unfinished > 0 {
			now := time.Now()
			run.State, run.FinishedAt, run.Message = model.RunMissed, &now, "The previous run hadn't finished."
		}
		return tx.Omit("User", "Schedule", "Parent").Create(&run).Error
	})
	if err != nil {
		return run, fmt.Errorf("store the run: %w", err)
	}
	if run.State == model.RunMissed {
		s.pending.Go(func() { s.tell(run) })
	} else {
		s.pending.Go(func() { s.runSchedule(run) })
	}
	return run, nil
}

// StartSchedule runs the job of a schedule now, in the same way as when its time comes.
func (s *Service) StartSchedule(ctx context.Context, schedule model.JobSchedule, name string) (model.JobRun, error) {
	run := newRun(schedule, name)
	if err := s.database.WithContext(ctx).Omit("User", "Schedule", "Parent").Create(&run).Error; err != nil {
		return run, fmt.Errorf("store the run: %w", err)
	}
	s.pending.Go(func() { s.runSchedule(run) })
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
