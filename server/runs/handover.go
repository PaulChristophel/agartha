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
	"gorm.io/gorm"
)

// Salt may get the job of a run without Agartha learning its ID, if Agartha stops at that moment. So
// Agartha chooses the ID and stores it first. Afterwards, endAbandoned finds the job with it.

const (
	notHanded    = "Agartha was stopped while it prepared this run. As far as it knows, Salt didn't get the job."
	notAtSalt    = "Agartha was stopped while it gave the job to Salt, and Salt has no record of the job."
	maybeRan     = "Agartha was stopped while Salt worked on this. The job may have run, so look at its effects before you run it again."
	unknownWhere = "Agartha was stopped before it learned which minions got the job. Salt has the job, so look at its results before you run it again."
)

// errHandover means that Agartha stops and doesn't know whether Salt got the job.
var errHandover = errors.New("Agartha was stopped while it gave the job to Salt") //nolint:staticcheck // Agartha is a name.

type handoverKey struct{}

// handover stores what is known about a job before Salt gets it. It returns the ID for the job, or
// nothing if Salt has to choose it.
type handover func(command model.JobCommand, known launch) (string, error)

// handOver gives Salt the command that is the job of a run, unlike those that only prepare it.
func (s *Service) handOver(ctx context.Context, salt *saltapi.Session, command model.JobCommand, known launch) (saltapi.Started, error) {
	announce, ok := ctx.Value(handoverKey{}).(handover)
	if !ok {
		return salt.Start(ctx, command)
	}
	jid, err := announce(command, known)
	if err != nil {
		return saltapi.Started{}, err
	}
	started, err := salt.StartAs(ctx, command, jid)
	if err != nil && s.work.Err() != nil && !saltapi.Refused(err) {
		return started, errHandover
	}
	return started, err
}

// announce is the handover of a stored run.
func (s *Service) announce(ctx context.Context, run *model.JobRun) handover {
	return func(command model.JobCommand, known launch) (string, error) {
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
			return "", fmt.Errorf("store the job before it starts: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return "", errors.New("the run is over already")
		}
		return planned.PlannedJID, nil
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
	found, minions, err := s.records.job(ctx, run.PlannedJID)
	if err != nil {
		// The next round tries again.
		return err
	}
	if !found {
		s.finish(run, model.RunFailed, notAtSalt)
		return nil
	}
	run.JID = run.PlannedJID
	if len(minions) > 0 {
		run.Minions = minions
	}
	if len(run.Minions) == 0 {
		s.finish(run, model.RunFailed, unknownWhere)
		return nil
	}
	// From here on, watch follows it like any other.
	run.State = model.RunRunning
	return s.database.WithContext(ctx).Model(&run).Where("state IN ? AND jid = ''", active).
		Select("State", "JID", "Minions").Updates(&run).Error
}

// job tells whether Salt has a job, and which minions it was for, if Salt recorded its events.
func (s saltReturns) job(ctx context.Context, jid string) (bool, []string, error) {
	database := s.database.WithContext(ctx)
	var count int64
	if err := database.Table(s.jids).Where("jid = ?", jid).Count(&count).Error; err != nil {
		return false, nil, fmt.Errorf("look for job %s: %w", jid, err)
	}
	if count == 0 {
		return false, nil, nil
	}
	var event struct{ Data custom.JSON }
	err := database.Table(s.events).Select("data").Where("tag = ?", "salt/job/"+jid+"/new").Limit(1).Take(&event).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true, nil, nil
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
