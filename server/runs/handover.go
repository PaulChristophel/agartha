package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/model/custom"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Salt may get the job of a run without Agartha learning its ID, if Agartha or salt-api stops at that
// moment. So Agartha chooses the ID and stores it first. Afterwards, it finds the job with it.

const (
	notHanded    = "Agartha was stopped while it prepared this run. As far as it knows, Salt didn't get the job."
	notAtSalt    = "Agartha didn't learn whether Salt got the job, and Salt has no record of it."
	maybeRan     = "Agartha didn't learn what became of the job. It may have run, so look at its effects before you run it again."
	looking      = "Agartha didn't learn whether Salt got the job, so it looks for the job in Salt's records. This can take a few minutes."
	unknownWhere = "Agartha didn't learn which minions got the job. Salt has the job, so look at its results before you run it again."
)

// unansweredError means that Agartha gave a job to Salt and doesn't know whether Salt got it.
type unansweredError struct {
	// run has what was stored about the job.
	run   model.JobRun
	cause error
}

func (e *unansweredError) Error() string { return e.cause.Error() }

func (e *unansweredError) Unwrap() error { return e.cause }

// unanswered tells whether a job may still run, so that nothing it needs may be removed.
func unanswered(err error) bool {
	_, found := errors.AsType[*unansweredError](err)
	return found
}

type handoverKey struct{}

// handover stores what is known about a job before Salt gets it, and returns the run as stored.
type handover func(command model.JobCommand, known launch) (model.JobRun, error)

// handOver gives Salt the command that is the job of a run, unlike those that only prepare it.
func (s *Service) handOver(ctx context.Context, salt *saltapi.Session, command model.JobCommand, known launch) (saltapi.Started, error) {
	announce, ok := ctx.Value(handoverKey{}).(handover)
	if !ok {
		return salt.Start(ctx, command)
	}
	planned, err := announce(command, known)
	if err != nil {
		return saltapi.Started{}, err
	}
	started, err := salt.StartAs(ctx, command, planned.PlannedJID)
	if err != nil && !saltapi.NotStarted(err) {
		return started, &unansweredError{run: planned, cause: err}
	}
	return started, err
}

// announce is the handover of a stored run.
func (s *Service) announce(ctx context.Context, run *model.JobRun) handover {
	return func(command model.JobCommand, known launch) (model.JobRun, error) {
		// A copy, because the caller cleans up after a job that Salt didn't take.
		planned := *run
		planned.HandedOver, planned.PlannedJID = true, ""
		// Runners and wheel functions get their ID from Salt.
		if command.Client == "local" {
			planned.PlannedJID = nextJID(time.Now())
		}
		planned.OnMaster, planned.Secrets, planned.Reached = known.onMaster, known.secrets, known.reached
		planned.Minions, planned.Problems = append([]string{}, known.minions...), append([]model.RunProblem{}, known.problems...)
		result := s.database.WithContext(ctx).Model(&planned).Where("state = ?", model.RunStarting).
			Select("HandedOver", "PlannedJID", "OnMaster", "Secrets", "Reached", "Minions", "Problems", "Playbook").Updates(&planned)
		if result.Error != nil {
			return planned, fmt.Errorf("store the job before it starts: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return planned, errors.New("the run is over already")
		}
		return planned, nil
	}
}

var lastJID struct {
	sync.Mutex
	at time.Time
}

// nextJID returns an ID as Salt makes them: the time in UTC, to the microsecond. No two are the same.
func nextJID(now time.Time) string {
	lastJID.Lock()
	defer lastJID.Unlock()
	now = now.UTC().Truncate(time.Microsecond)
	if !now.After(lastJID.at) {
		now = lastJID.at.Add(time.Microsecond)
	}
	lastJID.at = now
	return now.Format("20060102150405") + fmt.Sprintf("%06d", now.Nanosecond()/1000)
}

// recoverRun finds out what became of a run whose server stopped while it started the job.
func (s *Service) recoverRun(ctx context.Context, run model.JobRun) error {
	switch {
	case !run.HandedOver:
		s.finish(run, model.RunFailed, notHanded)
		return nil
	case run.PlannedJID == "":
		s.finish(run, model.RunFailed, maybeRan)
		return nil
	}
	// After an error, the next round tries again.
	message, err := s.adopt(ctx, &run)
	if err == nil && message != "" {
		s.finish(run, model.RunFailed, message)
	}
	return err
}

// seek finds out what became of a job when salt-api didn't answer. Salt can take a while to record a
// job, such as when the master was busy. It returns why the job counts as failed, or nothing if watch
// follows it now, and false if Agartha stops before that is known.
func (s *Service) seek(run *model.JobRun, cause error) (string, bool) {
	if s.work.Err() != nil {
		return "", false
	}
	if run.PlannedJID == "" {
		return sentence(cause) + " " + maybeRan, true
	}
	s.log.Warn("Salt didn't answer whether it got a job", zap.Uint("run", run.ID), zap.String("jid", run.PlannedJID), zap.Error(cause))
	giveUp := time.Now().Add(s.patience)
	for told := false; ; {
		message, err := s.adopt(s.work, run)
		switch {
		case err != nil:
			s.report("look for the job of a run", err)
		case message == "":
			return "", true
		case time.Now().After(giveUp):
			return sentence(cause) + " " + message, true
		}
		if !told {
			err := s.tellLooking(s.database.WithContext(s.work).Where("id = ?", run.ID))
			s.report("tell that a run is looked for", err)
			told = err == nil
		}
		if sleep(s.work, s.pollInterval) != nil {
			return "", false
		}
	}
}

// tellLooking explains why runs take so long to start. Once it is known what became of them, the message goes.
func (s *Service) tellLooking(runs *gorm.DB) error {
	return runs.Model(&model.JobRun{}).Where("state = ? AND jid = ''", model.RunStarting).Update("message", looking).Error
}

// adopt looks for the job of a run in Salt's records, and lets watch follow it from then on. Otherwise
// it returns what is missing for that, which Salt may still record.
func (s *Service) adopt(ctx context.Context, run *model.JobRun) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	found, minions, err := s.records.job(ctx, run.PlannedJID)
	if err != nil {
		return "", err
	}
	if !found {
		return notAtSalt, nil
	}
	run.JID = run.PlannedJID
	if len(minions) > 0 {
		run.Minions = minions
	}
	if len(run.Minions) == 0 {
		return unknownWhere, nil
	}
	adopted := *run
	adopted.State, adopted.Message = model.RunRunning, ""
	return "", s.database.WithContext(ctx).Model(&adopted).Where("state IN ? AND jid = ''", active).
		Select("State", "JID", "Minions", "Message").Updates(&adopted).Error
}

// job tells whether Salt has a job, and which minions it was for, if Salt recorded its events. Salt
// runs a job even if it can't store it, so each record of it counts.
func (s saltReturns) job(ctx context.Context, jid string) (bool, []string, error) {
	database := s.database.WithContext(ctx)
	var event struct{ Data custom.JSON }
	err := database.Table(s.events).Select("data").Where("tag = ?", "salt/job/"+jid+"/new").Limit(1).Take(&event).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		for _, table := range []string{s.jids, s.table} {
			var count int64
			if err := database.Table(table).Where("jid = ?", jid).Count(&count).Error; err != nil {
				return false, nil, fmt.Errorf("look for job %s: %w", jid, err)
			}
			if count > 0 {
				return true, nil, nil
			}
		}
		return false, nil, nil
	}
	if err != nil {
		return false, nil, fmt.Errorf("read the start of job %s: %w", jid, err)
	}
	var start struct {
		Minions []string `json:"minions"`
	}
	encoded, err := json.Marshal(event.Data)
	if err == nil {
		err = json.Unmarshal(encoded, &start)
	}
	if err != nil {
		return false, nil, fmt.Errorf("read the minions of job %s: %w", jid, err)
	}
	return true, start.Minions, nil
}
