package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A saved job can keep its runs from overlapping, a device list can limit how many playbooks its runner
// works on at once, and a change freeze can hold runs back. Runs that have to wait for that are stored
// as queued.
//
// All servers decide under one lock in the database, so that two of them never give away the same
// slot. A run gets everything that it needs at once and holds nothing while it waits, and a rollout
// only holds the slot of its own job, which none of its steps can need. So no runs can wait for each
// other.

const (
	// queueKey is the advisory lock for these decisions. Whoever locks a schedule too does that first.
	queueKey = 1634165921
	// queueLimit is how long a run waits. Nobody expects it to start after that.
	queueLimit = 24 * time.Hour
)

// unfinished are the states of runs that didn't end.
var unfinished = []string{model.RunQueued, model.RunStarting, model.RunRunning}

// ErrBusy tells that a saved job refuses to run while another run of it hasn't finished.
var ErrBusy = errors.New("another run of this job hasn't finished")

const (
	waitsForJob = "It waits until another run of the same job ends."
	tooLong     = "It waited 24 hours without a chance to start."
)

func waitsForRunner(runner string) string {
	return "It waits for the runner " + runner + ", which is busy with other playbooks."
}

// jobOf returns the saved job whose runs may not overlap with this one, if any.
func jobOf(run model.JobRun) *uint {
	if run.StepJobID != nil {
		return run.StepJobID
	}
	return run.SavedJobID
}

// book notes on a run which runner it needs, so that it counts there.
func book(run *model.JobRun, playbook *model.PlaybookJob) {
	run.Runner, run.DeviceListID = "", nil
	if playbook == nil || playbook.Place != model.OnRunner || playbook.Devices == nil {
		return
	}
	run.Runner = playbook.Devices.Runner
	if id, err := strconv.ParseUint(playbook.Tgt, 10, 63); err == nil {
		list := uint(id)
		run.DeviceListID = &list
	}
}

// rules are the settings of jobs and device lists that limit something.
type rules struct {
	overlap map[uint]string
	maxRuns map[uint]int
	freezes []activeFreeze
}

func loadRules(tx *gorm.DB, runs ...model.JobRun) (rules, error) {
	found := rules{overlap: map[uint]string{}, maxRuns: map[uint]int{}}
	var err error
	if found.freezes, err = loadFreezes(tx, time.Now()); err != nil {
		return found, err
	}
	var jobs, lists []uint
	for _, run := range runs {
		if job := jobOf(run); job != nil {
			jobs = append(jobs, *job)
		}
		if run.DeviceListID != nil {
			lists = append(lists, *run.DeviceListID)
		}
	}
	if len(jobs) > 0 {
		var stored []model.JobTemplate
		if err := tx.Select("id", "overlap").Where("id IN ? AND overlap <> ?", jobs, model.OverlapAllow).Find(&stored).Error; err != nil {
			return found, fmt.Errorf("load which jobs may overlap: %w", err)
		}
		for _, job := range stored {
			found.overlap[job.ID] = job.Overlap
		}
	}
	if len(lists) > 0 {
		var stored []model.Inventory
		if err := tx.Select("id", "max_runs").Where("id IN ? AND max_runs > 0", lists).Find(&stored).Error; err != nil {
			return found, fmt.Errorf("load the limits of runners: %w", err)
		}
		for _, list := range stored {
			found.maxRuns[list.ID] = list.MaxRuns
		}
	}
	return found, nil
}

func (r rules) alone(run model.JobRun) bool {
	job := jobOf(run)
	return job != nil && r.overlap[*job] != ""
}

func (r rules) limit(run model.JobRun) int {
	if run.DeviceListID == nil {
		return 0
	}
	return r.maxRuns[*run.DeviceListID]
}

// concern tells whether something may keep a run from starting. The rollout is that of a step.
func (r rules) concern(run model.JobRun, rollout *model.JobRun) bool {
	return r.alone(run) || r.limit(run) > 0 || r.frozenBy(run, rollout) != nil
}

// heldBack finds the freezes that the queued runs wait for. Steps find their rollouts among the runs.
func (r rules) heldBack(runs []model.JobRun) []*activeFreeze {
	held := make([]*activeFreeze, len(runs))
	if len(r.freezes) == 0 {
		return held
	}
	rollouts := map[uint]*model.JobRun{}
	for i := range runs {
		rollouts[runs[i].ID] = &runs[i]
	}
	for i, run := range runs {
		if run.State != model.RunQueued {
			continue
		}
		var rollout *model.JobRun
		if run.ParentID != nil {
			rollout = rollouts[*run.ParentID]
		}
		held[i] = r.frozenBy(run, rollout)
	}
	return held
}

// admit tells for each unfinished run why it has to wait, or nothing if it can start or did already.
// The runs come in the order in which they were created, and get their turn in that order. A run
// that waits for one thing doesn't hold up others that need something else, and one that waits for the
// end of a freeze holds up nobody.
func admit(runs []model.JobRun, rules rules) []string {
	busy, onRunner, full := map[uint]bool{}, map[string]int{}, map[string]bool{}
	take := func(run model.JobRun) {
		if job := jobOf(run); job != nil {
			busy[*job] = true
		}
		if run.Runner != "" {
			onRunner[run.Runner]++
		}
	}
	for _, run := range runs {
		if run.State != model.RunQueued {
			take(run)
		}
	}
	reasons := make([]string, len(runs))
	held := rules.heldBack(runs)
	for i, run := range runs {
		if run.State != model.RunQueued {
			continue
		}
		if held[i] != nil {
			reasons[i] = held[i].waiting()
			continue
		}
		limit := rules.limit(run)
		switch {
		case rules.alone(run) && busy[*jobOf(run)]:
			reasons[i] = waitsForJob
		case limit > 0 && (full[run.Runner] || onRunner[run.Runner] >= limit):
			reasons[i] = waitsForRunner(run.Runner)
			// Lists with a higher limit can't go first forever, and neither can later runs of the job.
			full[run.Runner] = true
			if job := jobOf(run); job != nil {
				busy[*job] = true
			}
		default:
			take(run)
		}
	}
	return reasons
}

// lockQueue makes other servers wait with their decisions until the transaction ends, and returns
// all runs that haven't finished.
func lockQueue(tx *gorm.DB) ([]model.JobRun, error) {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", queueKey).Error; err != nil {
		return nil, fmt.Errorf("lock the queue: %w", err)
	}
	var runs []model.JobRun
	err := tx.Select("id", "state", "message", "saved_job_id", "step_job_id", "parent_id", "runner", "device_list_id", "queued_since", "by_hand", "created_at", "frozen", "thawed_at").
		Where("state IN ?", unfinished).Order("id").Find(&runs).Error
	return runs, err
}

// place decides whether a new run can start. If it has to wait, it becomes queued. It returns ErrBusy
// if the job doesn't want to wait, and a FrozenError if a change freeze doesn't want it to. The caller
// stores the run in the same transaction.
func place(tx *gorm.DB, run *model.JobRun) error {
	rules, err := loadRules(tx, *run)
	if err != nil || !rules.concern(*run, nil) {
		return err
	}
	if freeze := rules.refusedBy(*run); freeze != nil {
		return &FrozenError{freeze.refusing()}
	}
	others, err := lockQueue(tx)
	if err != nil {
		return err
	}
	if rules, err = loadRules(tx, append(others, *run)...); err != nil {
		return err
	}
	job := jobOf(*run)
	if job != nil && rules.overlap[*job] == model.OverlapRefuse {
		held := rules.heldBack(others)
		for i, other := range others {
			// What waits for the end of a freeze may not keep someone from acting meanwhile.
			if held[i] == nil && jobOf(other) != nil && *jobOf(other) == *job {
				return ErrBusy
			}
		}
	}
	waiting := *run
	waiting.State = model.RunQueued
	reasons := admit(append(others, waiting), rules)
	if reason := reasons[len(reasons)-1]; reason != "" {
		now := time.Now()
		run.State, run.Message, run.QueuedSince = model.RunQueued, reason, &now
		run.Frozen = rules.frozenBy(*run, nil) != nil
	}
	return nil
}

// settle takes a slot on the runner for a run that has started, once it is known which runner it
// needs. If there is none, the run goes back to the queue, and settle returns false.
func (s *Service) settle(ctx context.Context, run *model.JobRun, playbook *model.PlaybookJob) (bool, error) {
	booked := *run
	book(&booked, playbook)
	sameList := (booked.DeviceListID == nil) == (run.DeviceListID == nil) &&
		(run.DeviceListID == nil || *booked.DeviceListID == *run.DeviceListID)
	if booked.Runner == run.Runner && sameList {
		return true, nil
	}
	ready := true
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ready = true
		rules, err := loadRules(tx, booked)
		if err != nil {
			return err
		}
		if rules.limit(booked) > 0 {
			runs, err := lockQueue(tx)
			if err != nil {
				return err
			}
			at := slices.IndexFunc(runs, func(other model.JobRun) bool { return other.ID == run.ID })
			if at < 0 {
				ready = false
				return nil
			}
			runs[at] = booked
			runs[at].State = model.RunQueued
			if rules, err = loadRules(tx, runs...); err != nil {
				return err
			}
			if reason := admit(runs, rules)[at]; reason != "" {
				now := time.Now()
				booked.State, booked.Message, booked.QueuedSince, ready = model.RunQueued, reason, &now, false
			}
		}
		return tx.Model(&booked).Where("state = ?", model.RunStarting).
			Select("State", "Message", "QueuedSince", "Runner", "DeviceListID").Updates(&booked).Error
	})
	if err == nil {
		*run = booked
	}
	return ready, err
}

// dispatch starts the queued runs whose turn it is, and ends those that waited in vain.
func (s *Service) dispatch(ctx context.Context) error {
	var waiting int64
	err := s.database.WithContext(ctx).Model(&model.JobRun{}).Where("state = ?", model.RunQueued).Count(&waiting).Error
	if err != nil || waiting == 0 {
		return err
	}
	var ready, late, stopped []model.JobRun
	err = s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ready, late, stopped = nil, nil, nil
		all, err := lockQueue(tx)
		if err != nil {
			return err
		}
		now := time.Now()
		going := map[uint]bool{}
		for _, run := range all {
			going[run.ID] = run.State == model.RunRunning
		}
		rules, err := loadRules(tx, all...)
		if err != nil {
			return err
		}
		held := rules.heldBack(all)
		runs := make([]model.JobRun, 0, len(all))
		for i, run := range all {
			if run.State == model.RunQueued && run.Frozen != (held[i] != nil) {
				run.Frozen = held[i] != nil
				if !run.Frozen {
					run.ThawedAt = &now
				}
				if err := tx.Model(&run).Where("state = ?", model.RunQueued).Select("Frozen", "ThawedAt").UpdateColumns(&run).Error; err != nil {
					return err
				}
			}
			switch {
			case run.State != model.RunQueued:
				runs = append(runs, run)
			case run.ParentID != nil && !going[*run.ParentID]:
				stopped = append(stopped, run)
			case !run.Frozen && waitedTooLong(run, now):
				late = append(late, run)
			default:
				runs = append(runs, run)
			}
		}
		for i, reason := range admit(runs, rules) {
			run := runs[i]
			switch {
			case run.State != model.RunQueued:
			case reason == "" && len(ready) < maxClaimed:
				released, ok, err := release(tx, run.ID, now)
				if err != nil {
					return err
				}
				if ok {
					ready = append(ready, released)
				}
			case reason != "" && reason != run.Message:
				if err := tx.Model(&run).Where("state = ?", model.RunQueued).UpdateColumn("message", reason).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, run := range ready {
		s.pending.Go(func() { s.resume(run) })
	}
	s.giveUp(ctx, late, tooLong)
	s.giveUp(ctx, stopped, stoppedBefore)
	return nil
}

// waitedTooLong tells whether a queued run should give up. The time of change freezes doesn't count.
func waitedTooLong(run model.JobRun, now time.Time) bool {
	since := run.QueuedSince
	if run.ThawedAt != nil {
		since = run.ThawedAt
	}
	return since != nil && now.Sub(*since) > queueLimit
}

const stoppedBefore = "The rollout ended before this step could start."

// giveUp ends runs that are still queued.
func (s *Service) giveUp(ctx context.Context, runs []model.JobRun, message string) {
	for _, queued := range runs {
		// Only a part of it was loaded.
		var run model.JobRun
		if err := s.database.WithContext(ctx).First(&run, queued.ID).Error; err != nil {
			s.report("load a queued run", err)
			continue
		}
		s.end(run, model.RunFailed, message, model.RunQueued)
	}
}

// release takes a run out of the queue. The time that it waited doesn't count for time limits,
// neither for its own nor for that of its rollout. It returns false if someone cancelled the run.
func release(tx *gorm.DB, id uint, now time.Time) (model.JobRun, bool, error) {
	var run model.JobRun
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&run, id).Error; err != nil {
		return run, false, err
	}
	if run.State != model.RunQueued {
		return run, false, nil
	}
	waited := queuedFor([]model.JobRun{run}, now)
	run.State, run.Message, run.QueuedSince, run.Deadline = model.RunStarting, "", nil, run.Deadline.Add(waited)
	run.Frozen, run.ThawedAt = false, nil
	if len(run.Steps) > 0 {
		run.State = model.RunRunning
	}
	kept, columns := run, []any{"Message", "QueuedSince", "Deadline", "Frozen", "ThawedAt"}
	if run.ParentID == nil {
		// They were only stored for this moment, and can hold secrets.
		kept.Playbook, kept.Command = run.Playbook.Short(), nil
		columns = append(columns, "Playbook", "Command")
	}
	if err := tx.Model(&kept).Select("State", columns...).UpdateColumns(&kept).Error; err != nil {
		return run, false, err
	}
	if err := tx.Model(&kept).UpdateColumn("heartbeat", gorm.Expr("now()")).Error; err != nil || run.ParentID == nil {
		return run, true, err
	}
	return run, true, tx.Model(&model.JobRun{}).Where("id = ?", *run.ParentID).
		UpdateColumn("deadline", gorm.Expr("deadline + make_interval(secs => ?)", waited.Seconds())).Error
}

// queuedFor is the longest time that one of the runs has been queued.
func queuedFor(runs []model.JobRun, now time.Time) time.Duration {
	longest := time.Duration(0)
	for _, run := range runs {
		if run.State == model.RunQueued && run.QueuedSince != nil {
			longest = max(longest, now.Sub(*run.QueuedSince))
		}
	}
	return longest
}

// resume starts a run that was queued. Whoever wanted it may be away, so Agartha signs in to Salt as
// that user, as for schedules.
func (s *Service) resume(run model.JobRun) {
	switch {
	case len(run.Steps) > 0:
		s.report("advance rollouts", s.advance(s.work))
		return
	case run.ParentID != nil:
		s.runStep(run)
		return
	case run.ScheduleID != nil:
		s.runSchedule(run)
		return
	case run.Playbook == nil && run.Command == nil:
		s.finish(run, model.RunFailed, "The schedule was deleted.")
		return
	}
	var user model.AuthUser
	if err := s.database.WithContext(s.work).First(&user, run.UserID).Error; err != nil {
		s.report("load the user of a run", err)
		s.finish(run, model.RunFailed, "The user can't be loaded.")
		return
	}
	if !user.IsActive {
		s.finish(run, model.RunFailed, "The account of the owner is disabled.")
		return
	}
	job := Job{Name: run.Name, Playbook: run.Playbook, SavedJobID: run.SavedJobID}
	if run.Command != nil {
		job.Command = *run.Command
	}
	s.execute(run, user, job, run.AuditID, ByToken, s.signInAs(user))
}

// Cancel ends a run that waits for its turn. It returns false if the run isn't queued any more.
func (s *Service) Cancel(run model.JobRun, username string) bool {
	return s.end(run, model.RunFailed, username+" cancelled it while it waited.", model.RunQueued)
}
