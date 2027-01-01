package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PaulChristophel/agartha/server/gitreport"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A run that a webhook started can mark its commit on the Git server. ReportDue says when to look at such
// a run next, and ReportedState what the commit shows already. Both are stored, so that reports survive
// restarts, and only the newest state gets sent.

const (
	// reportTime is how long a server may work on a report before another one takes over.
	reportTime = 2 * time.Minute
	// reportsAtOnce is how many reports one server sends together.
	reportsAtOnce = 10
	// reportPatience is how long after the end of a run to go on trying.
	reportPatience = 24 * time.Hour
	firstRetry     = 30 * time.Second
	lastRetry      = 30 * time.Minute
)

// wantReport prepares the report about a run that a webhook started.
func (s *Service) wantReport(run *model.JobRun, schedule model.JobSchedule) {
	if schedule.Report == nil || s.Reporter == nil {
		return
	}
	if !s.Reporter.Same(*schedule.Report, run.Trigger["repository"]) {
		run.ReportError = "The webhook came from another repository than the one to report to."
		return
	}
	report, now := *schedule.Report, time.Now()
	report.Label = reportLabel(report, run.Name)
	run.Report, run.ReportDue = &report, &now
}

func reportLabel(report model.GitReport, job string) string {
	if report.Label != "" {
		return report.Label
	}
	// Git servers refuse long ones.
	label := []rune("agartha/" + job)
	return strings.TrimSpace(string(label[:min(len(label), 100)]))
}

// markOf describes a run for everyone who can see the repository. It names no minions and no output.
func markOf(run model.JobRun) gitreport.Mark {
	switch run.State {
	case model.RunQueued:
		if run.Frozen {
			return gitreport.Mark{State: gitreport.Pending, Description: "Waits for the end of a change freeze"}
		}
		return gitreport.Mark{State: gitreport.Pending, Description: "Waits to start"}
	case model.RunStarting:
		return gitreport.Mark{State: gitreport.Pending, Description: "Starts"}
	case model.RunRunning:
		if run.WaitingSince != nil {
			return gitreport.Mark{State: gitreport.Running, Description: "Waits for an approval"}
		}
		return gitreport.Mark{State: gitreport.Running, Description: "Runs"}
	case model.RunMissed:
		if run.Frozen {
			return gitreport.Mark{State: gitreport.Skipped, Description: "Didn't run because of a change freeze"}
		}
		return gitreport.Mark{State: gitreport.Skipped, Description: "Didn't run"}
	}
	minions := len(run.Minions)
	// From a runner or the master, the minions are not what the job changed.
	counts := minions > 0 && run.Runner == "" && !run.OnMaster && len(run.Steps) == 0
	if run.State == model.RunSucceeded {
		if counts {
			return gitreport.Mark{State: gitreport.Passed, Description: "Succeeded on " + plural(minions, "minion")}
		}
		return gitreport.Mark{State: gitreport.Passed, Description: "Succeeded"}
	}
	failed := map[string]bool{}
	for _, problem := range run.Problems {
		if slices.Contains(run.Minions, problem.Minion) {
			failed[problem.Minion] = true
		}
	}
	if counts && len(failed) > 0 {
		return gitreport.Mark{State: gitreport.Failed, Description: fmt.Sprintf("Failed on %d of %s", len(failed), plural(minions, "minion"))}
	}
	return gitreport.Mark{State: gitreport.Failed, Description: "Failed"}
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

// reportRuns sends reports until the context ends. It doesn't share the loop of Run, because a slow Git server
// must not hold up jobs.
func (s *Service) reportRuns(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		more, err := s.sendReports(ctx)
		s.report("report runs to Git servers", err)
		if more && err == nil && ctx.Err() == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// sendReports sends what is due, and tells whether there can be more.
func (s *Service) sendReports(ctx context.Context) (bool, error) {
	var due []model.JobRun
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Other servers skip the locked rows, and see the later time afterwards.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("report_due <= ?", time.Now()).Order("report_due").Limit(reportsAtOnce).Find(&due).Error
		if err != nil || len(due) == 0 {
			return err
		}
		ids := make([]uint, len(due))
		for i, run := range due {
			ids[i] = run.ID
		}
		return tx.Model(&model.JobRun{}).Where("id IN ?", ids).UpdateColumn("report_due", time.Now().Add(reportTime)).Error
	})
	if err != nil {
		return false, err
	}
	problems := make([]error, len(due))
	var sending sync.WaitGroup
	for i, run := range due {
		sending.Go(func() { problems[i] = s.sendReport(ctx, run) })
	}
	sending.Wait()
	return len(due) == reportsAtOnce, errors.Join(problems...)
}

// sendReport marks the commit of a run if it doesn't show the state yet, and stores when to look again.
func (s *Service) sendReport(ctx context.Context, run model.JobRun) error {
	if run.Report == nil {
		return s.reported(run, nil)
	}
	other, err := s.reportsInstead(ctx, run)
	if err != nil {
		return err
	}
	if other {
		return s.reported(run, nil)
	}
	now := time.Now()
	next := new(now.Add(interval))
	if run.FinishedAt != nil {
		next = nil
	}
	mark := markOf(run)
	key := mark.Key(*run.Report)
	if key == run.ReportedState {
		return s.reported(run, next)
	}
	err = s.mark(ctx, run, mark)
	if ctx.Err() != nil {
		// Agartha stops, and looks again after the start.
		return s.reported(run, &now)
	}
	if err == nil {
		run.ReportedState, run.ReportError, run.ReportTries = key, "", 0
		return s.reported(run, next)
	}
	s.log.Warn("Failed to report a run to its Git server", zap.Uint("run", run.ID), zap.Error(gitreport.Cause(err)))
	run.ReportError = sentence(err)
	if _, again := errors.AsType[gitreport.RetryError](err); !again {
		// Only the next state is worth another try.
		run.ReportedState, run.ReportTries = key, 0
		return s.reported(run, next)
	}
	wait := min(firstRetry<<min(run.ReportTries, 10), lastRetry)
	run.ReportTries++
	next = new(now.Add(wait))
	if run.FinishedAt != nil && next.Sub(*run.FinishedAt) > reportPatience {
		next = nil
	}
	return s.reported(run, next)
}

func (s *Service) mark(ctx context.Context, run model.JobRun, mark gitreport.Mark) error {
	var user model.AuthUser
	if err := s.database.WithContext(ctx).First(&user, run.UserID).Error; err != nil {
		return gitreport.Retry(errors.New("the owner of the schedule can't be loaded"))
	}
	if !user.IsActive {
		return errors.New("the account of the owner is disabled")
	}
	mark.Link = s.notifier.Link(describe(run).Path)
	ref := run.Trigger["branch"]
	if ref == "" {
		ref = run.Trigger["tag"]
	}
	return s.Reporter.Send(ctx, user, *run.Report, run.Trigger["commit"], ref, mark)
}

// reportsInstead tells whether another run decides what the commit shows: the newest one that did run. One that
// was missed, such as because the same commit came twice, says nothing about the commit then.
func (s *Service) reportsInstead(ctx context.Context, run model.JobRun) (bool, error) {
	query := s.database.WithContext(ctx).Model(&model.JobRun{}).
		Where("user_id = ? AND id <> ? AND state <> ? AND report IS NOT NULL", run.UserID, run.ID, model.RunMissed).
		Where("trigger->>'commit' = ? AND report->>'server' = ?", run.Trigger["commit"], run.Report.Server).
		Where("lower(report->>'url') = ? AND report->>'label' = ?", strings.ToLower(run.Report.URL), run.Report.Label)
	if run.State != model.RunMissed {
		query = query.Where("id > ?", run.ID)
	}
	var others int64
	err := query.Limit(1).Count(&others).Error
	return others > 0, err
}

// reported stores what became of a report, and when to look at the run again, if at all.
func (s *Service) reported(run model.JobRun, next *time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	run.ReportDue = next
	return s.database.WithContext(ctx).Model(&run).
		Select("ReportDue", "ReportedState", "ReportError", "ReportTries").UpdateColumns(&run).Error
}
