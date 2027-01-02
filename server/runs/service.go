// Package runs starts playbooks and scheduled jobs through Salt and follows them to their end.
package runs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/forward"
	"github.com/PaulChristophel/agartha/server/gitreport"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/PaulChristophel/agartha/server/saltlogin"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// interval is how often the service looks for due schedules and new results.
	interval = 10 * time.Second
	// heartbeat must be much shorter than silence, after which a run counts as abandoned.
	heartbeat = 20 * time.Second
	silence   = 2 * time.Minute
	// late is when a server probably doesn't work on a run any more. It leaves room for a missed beat.
	late = 2*heartbeat + 5*time.Second
	// userLimit ends the watch over runs that users started themselves.
	userLimit = 24 * time.Hour
	// keepDays is how long finished runs stay in the history.
	keepDays = 90

	saveTimeout = 10 * time.Second
	// readTimeout is for the results of one run, so that a slow read doesn't hold up the others.
	readTimeout = 30 * time.Second
	// readTries is how often a run that ended reads what it learned about its hosts.
	readTries = 3
)

var errForeignPlaybook = errors.New("someone else saved the latest version of the playbook, so the saved job must name a fixed version")

var active = []string{model.RunStarting, model.RunRunning}

// Service runs jobs in the background. Several servers can share a database.
type Service struct {
	database     *gorm.DB
	records      records
	salt         *saltapi.Client
	notifier     *notify.Notifier
	log          *zap.Logger
	pollInterval time.Duration
	// patience is how long Salt may take to record a job after salt-api didn't answer.
	patience time.Duration
	// credentials is nil when the credential store is off.
	credentials *credentials.Box
	// GalaxyServer returns where to install requirements from. Without it, or if it returns nothing,
	// the configuration of Ansible decides. Set it before jobs start.
	GalaxyServer func() string
	// Reporter marks commits on Git servers. Without it, nothing is reported. Set it before jobs start.
	Reporter *gitreport.Reporter

	work    context.Context
	cancel  context.CancelFunc
	pending sync.WaitGroup
}

// New creates the service. Jobs can start right away, but only Run follows them.
func New(database *gorm.DB, tables config.SaltDBTables, salt config.SaltOptions, notifier *notify.Notifier, log *zap.Logger, box *credentials.Box) *Service {
	work, cancel := context.WithCancel(context.Background())
	return &Service{
		database: database, records: saltReturns{database: database, table: tables.SaltReturns, jids: tables.JIDs, events: tables.SaltEvents}, salt: saltapi.New(salt), notifier: notifier, log: log,
		pollInterval: time.Second, patience: silence, work: work, cancel: cancel, credentials: box,
	}
}

// Stopping is closed when Agartha stops, so that nobody goes on waiting for a run.
func (s *Service) Stopping() <-chan struct{} { return s.work.Done() }

func (s *Service) galaxyServer() string {
	if s.GalaxyServer == nil {
		return ""
	}
	return s.GalaxyServer()
}

// Run starts what is due and watches what runs, until the context ends. Jobs that Salt doesn't have
// yet are given up then.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	if s.Reporter != nil {
		s.pending.Go(func() { s.reportRuns(ctx) })
	}
	var cleaned time.Time
	for {
		s.report("start what is due", s.startDue(ctx))
		s.report("follow runs", s.watch(ctx))
		s.report("end abandoned runs", s.endAbandoned(ctx))
		s.report("advance rollouts", s.advance(ctx))
		s.report("start queued runs", s.dispatch(ctx))
		if time.Since(cleaned) > time.Hour {
			cleaned = time.Now()
			s.report("clean up the history", s.cleanUp(ctx))
		}
		select {
		case <-ctx.Done():
			s.cancel()
			s.pending.Wait()
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) report(task string, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		s.log.Error("Failed to "+task, zap.Error(err))
	}
}

// Job is what to run: a playbook, or otherwise a command.
type Job struct {
	Name     string
	Command  model.JobCommand
	Playbook *model.PlaybookJob
	// SavedJobID is the saved job that this came from, if any.
	SavedJobID *uint
	// Request is set if the job must start only once, however often the request is sent.
	Request *Request
	// Test is set instead of the others to find out whether a runner reaches its devices.
	Test *DeviceTest
	// Lookup is set instead of the others to run an inventory plugin on a runner.
	Lookup *Lookup
	// AdHoc is set instead of the others to run one module on devices.
	AdHoc *AdHoc
}

// Request identifies a request that may be sent again, such as after a timeout.
type Request struct {
	Key  string
	Hash string
}

// ErrRepeated tells that another request with the same key was faster.
var ErrRepeated = errors.New("a request with this key started a run already")

// create stores a new run.
func create(tx *gorm.DB, run *model.JobRun, request *Request) error {
	if request != nil {
		run.RequestKey, run.RequestHash = &request.Key, request.Hash
	}
	err := tx.Omit("User", "Schedule", "Parent").Create(run).Error
	if exists, ok := errors.AsType[*pgconn.PgError](err); ok && exists.ConstraintName == "idx_job_runs_request" {
		return ErrRepeated
	}
	return err
}

// direct reports whether Salt only runs the job while a request is open. Batches have no job ID, and
// the one of salt-ssh is that of a job that ended.
func (j Job) direct() bool {
	return j.Playbook == nil && j.Test == nil && j.Lookup == nil && j.AdHoc == nil && (j.Command.Client == "ssh" || (j.Command.Client == "local" && j.Command.Batch != ""))
}

// session is a signed-in user with the permission that Salt itself can't check completely.
type session struct {
	salt           *saltapi.Session
	masterCommands bool
}

// Start runs a job for a user. With the Salt token of the user's browser session, it runs with that
// session; without one, such as for API tokens, Agartha signs the user in to Salt as for schedules.
// It returns right away: copying a playbook and installing what it needs can take minutes. If the
// job or its runner is busy, the run may be queued, and Agartha signs in for it later. The token is
// never stored. It returns ErrBusy or a FrozenError, and stores nothing, if the job or a change freeze
// refuses to let it run then.
func (s *Service) Start(ctx context.Context, user model.AuthUser, job Job, token string, masterCommands bool, entry uint64) (model.JobRun, error) {
	run := model.JobRun{
		UserID: user.ID, SavedJobID: job.SavedJobID, NotifiesJob: job.SavedJobID != nil, Name: job.Name, State: model.RunStarting, Minions: []string{}, Problems: []model.RunProblem{},
		Playbook: job.Playbook.Short(), Deadline: time.Now().Add(userLimit),
	}
	if job.AdHoc != nil {
		run.AdHoc = &job.AdHoc.Command
	}
	book(&run, job.Playbook)
	signIn, start := s.signInAs(user), ByToken
	if token != "" {
		start, run.ByHand = ByHand, true
	}
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := place(tx, &run); err != nil {
			return err
		}
		if run.State == model.RunQueued {
			run.AuditID = entry
			if run.Playbook = pinned(ctx, tx, user, job.Playbook, start); run.Playbook == nil {
				run.Command = &job.Command
			}
		}
		return create(tx, &run, job.Request)
	})
	if err != nil {
		return run, fmt.Errorf("store the run: %w", err)
	}
	if run.State == model.RunQueued {
		return run, nil
	}
	if token != "" {
		signedIn := session{salt: s.salt.Session(token), masterCommands: masterCommands}
		signIn = func(context.Context) (session, func(), error) { return signedIn, func() {}, nil }
	}
	s.pending.Go(func() { s.execute(run, user, job, entry, start, signIn) })
	return run, nil
}

// pinned returns a playbook with the version that is the latest now, so that changes don't reach a
// run that waits. If the user can't run it, the run fails with the reason once it is its turn.
func pinned(ctx context.Context, tx *gorm.DB, user model.AuthUser, job *model.PlaybookJob, start Start) *model.PlaybookJob {
	if job == nil || job.Version != 0 {
		return job
	}
	stored, err := playbooks.Load(ctx, tx, user, job.PlaybookID, 0)
	if err != nil || start.checkPlaybook(user, *job, stored) != nil {
		return job
	}
	fixed := *job
	fixed.Version = stored.ContentVersion
	return &fixed
}

// signInAs signs the owner of a schedule in to Salt.
func (s *Service) signInAs(user model.AuthUser) func(context.Context) (session, func(), error) {
	return func(ctx context.Context) (session, func(), error) {
		salt, permissions, err := saltlogin.AsUser(ctx, s.database, s.salt, user)
		if err != nil {
			return session{}, nil, err
		}
		end := func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
			defer cancel()
			s.report("sign out of Salt", salt.Logout(ctx))
		}
		return session{salt: salt, masterCommands: saltaccess.Parse(permissions).MasterCommands}, end, nil
	}
}

// execute starts the job and stores what became of it. From then on, watch follows it.
func (s *Service) execute(run model.JobRun, user model.AuthUser, job Job, entry uint64, start Start, signIn func(context.Context) (session, func(), error)) {
	ctx, cancel := context.WithDeadline(s.work, run.Deadline)
	defer cancel()
	s.pending.Go(func() { s.beat(ctx, run.ID) })
	run.Playbook = job.Playbook.Short()

	started, err := s.launch(context.WithValue(ctx, handoverKey{}, s.announce(ctx, &run)), &run, user, job, start, signIn)
	if lost, ok := errors.AsType[*unansweredError](err); ok {
		failure, settled := s.seek(&lost.run, lost.cause)
		switch {
		case !settled:
			// The run stays as it is. The next server to look at it finds out whether Salt has the job.
			audit.FinishJob(context.WithoutCancel(ctx), s.database, entry, http.StatusInternalServerError, "Agartha was stopped while it gave the job to Salt.", "")
		case failure != "":
			audit.FinishJob(context.WithoutCancel(ctx), s.database, entry, http.StatusInternalServerError, failure, lost.run.JID)
			s.finish(lost.run, model.RunFailed, failure)
		default:
			audit.FinishJob(context.WithoutCancel(ctx), s.database, entry, http.StatusOK, "", lost.run.JID)
		}
		return
	}
	run.Recovered = started.recovered
	if err != nil {
		message := sentence(err)
		switch {
		case s.work.Err() != nil:
			message = "Agartha was stopped while it worked on this run."
		case errors.Is(err, context.DeadlineExceeded):
			message = "The time limit was reached."
		}
		audit.FinishJob(context.WithoutCancel(ctx), s.database, entry, http.StatusInternalServerError, message, run.JID)
		s.finish(run, model.RunFailed, message)
		return
	}
	audit.FinishJob(context.WithoutCancel(ctx), s.database, entry, http.StatusOK, "", started.jid)
	run.JID, run.OnMaster, run.Secrets, run.Reached = started.jid, started.onMaster, started.secrets, started.reached
	run.Minions, run.Problems = append([]string{}, started.minions...), append([]model.RunProblem{}, started.problems...)
	if started.jid == "" || job.direct() {
		state, message := model.RunSucceeded, ""
		if len(run.Problems) > 0 {
			state = model.RunFailed
			if !job.direct() {
				message = "The job didn't start, because no minion was ready."
			}
		}
		s.finish(run, state, message)
		return
	}
	run.State = model.RunRunning
	saving, done := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer done()
	s.report("store a started run", s.database.WithContext(saving).Model(&run).
		Where("state = ?", model.RunStarting).
		Select("State", "JID", "Minions", "Problems", "OnMaster", "Playbook", "Secrets", "Reached", "Recovered", "Message").Updates(&run).Error)
}

func (s *Service) launch(ctx context.Context, run *model.JobRun, user model.AuthUser, job Job, start Start, signIn func(context.Context) (session, func(), error)) (launch, error) {
	if job.Test != nil {
		// Like a playbook from here on, but not one that is stored.
		return s.launchTest(ctx, user, *job.Test, signIn)
	}
	if job.Lookup != nil {
		return s.launchLookup(ctx, user, *job.Lookup, signIn)
	}
	if job.AdHoc != nil {
		return s.launchAdHoc(ctx, user, *job.AdHoc, signIn)
	}
	var playbook playbooks.Detail
	if job.Playbook != nil {
		var err error
		if playbook, err = playbooks.Load(ctx, s.database, user, job.Playbook.PlaybookID, job.Playbook.Version); err != nil {
			return launch{}, err
		}
		if err := start.checkPlaybook(user, *job.Playbook, playbook); err != nil {
			return launch{}, err
		}
	}
	var bundle credentials.Bundle
	if job.Playbook != nil {
		// As the user who runs the job may use them now, which can differ from when it was saved.
		var err error
		if bundle, err = credentials.Prepare(ctx, s.database, s.credentials, user, job.Playbook.Credentials); err != nil {
			return launch{}, fmt.Errorf("credentials: %w", err)
		}
	}
	if len(bundle.Login) > 0 && job.Playbook.Place != model.OnRunner {
		return launch{}, errLoginPlace
	}
	if len(bundle.Environment) > 0 && job.Playbook.Place == model.OnMinions {
		return launch{}, errors.New("credentials: environment variables are only for runs from the master or a runner")
	}
	if len(bundle.MoreKeys) > 0 && job.Playbook.Place != model.OnRunner {
		return launch{}, errKeysPlace
	}
	signedIn, end, err := signIn(ctx)
	if err != nil {
		return launch{}, err
	}
	defer end()
	switch {
	case job.Playbook == nil:
		return s.startCommand(ctx, signedIn.salt, run, job)
	case job.Playbook.Place == model.OnRunner:
		return s.startOnRunner(ctx, signedIn.salt, playbook, *job.Playbook, bundle, false)
	case job.Playbook.Place != model.OnMaster:
		return s.startOnMinions(ctx, signedIn.salt, playbook, *job.Playbook, bundle)
	case !signedIn.masterCommands:
		return launch{}, ErrMasterDenied
	}
	return s.startOnMaster(ctx, signedIn.salt, playbook, *job.Playbook, bundle)
}

func (s *Service) startCommand(ctx context.Context, salt *saltapi.Session, run *model.JobRun, job Job) (launch, error) {
	if job.direct() {
		jid := ""
		if job.Command.Client == "ssh" {
			jid = saltapi.NextJID(time.Now())
		}
		s.report("store a started run", s.database.WithContext(ctx).Model(run).Updates(map[string]any{"state": model.RunRunning, "handed_over": true, "planned_jid": jid}).Error)
		answers, err := salt.CallAs(ctx, job.Command, jid)
		if err != nil {
			s.linkLost(ctx, run, jid, err)
			return launch{}, err
		}
		done, err := judge(answers, jid != "")
		done.jid = jid
		return done, err
	}
	started, err := s.handOver(ctx, salt, job.Command, launch{onMaster: job.Command.Client != "local"})
	if err != nil {
		return launch{}, err
	}
	if started.JID == "" {
		return launch{}, errNoMatch
	}
	return launch{jid: started.JID, minions: started.Minions, onMaster: job.Command.Client != "local"}, nil
}

// linkLost gives a run its job if salt-ssh may go on without an answer and Salt has a record of it.
func (s *Service) linkLost(ctx context.Context, run *model.JobRun, jid string, cause error) {
	if jid == "" || saltapi.NotStarted(cause) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
	defer cancel()
	found, _, err := s.records.job(ctx, jid)
	s.report("look for the job of a run", err)
	if found {
		run.JID = jid
	}
}

// judge reads the answers of a batch, or of salt-ssh. Each holds the results of some minions.
func judge(answers []any, ssh bool) (launch, error) {
	done := launch{problems: []model.RunProblem{}}
	for _, answer := range answers {
		results := object(answer)
		for _, minion := range sortedKeys(results) {
			if results[minion] == nil {
				continue
			}
			done.minions = append(done.minions, minion)
			// What salt-ssh returns is in an object, unless it never came to that.
			if answerFailed(results[minion]) || (ssh && object(results[minion]) == nil) {
				done.problems = append(done.problems, model.RunProblem{Minion: minion, Message: failedThere})
			}
		}
	}
	if len(done.minions) == 0 {
		return launch{}, errNoMatch
	}
	return done, nil
}

// beat shows other servers that this one still works on a run.
func (s *Service) beat(ctx context.Context, id uint) {
	for sleep(ctx, heartbeat) == nil {
		result := s.database.WithContext(ctx).Model(&model.JobRun{}).
			Where("id = ? AND state IN ?", id, active).Update("heartbeat", gorm.Expr("now()"))
		s.report("show that a run is in progress", result.Error)
	}
}

const (
	failedThere = "The job failed on this minion."
	tooLate     = "There was no result within the time limit."
)

// watch ends the runs whose results are complete, or whose time is up. A run whose results can't be
// read now is left for the next round.
func (s *Service) watch(ctx context.Context) error {
	var running []model.JobRun
	err := s.database.WithContext(ctx).Where("state = ? AND jid <> ''", model.RunRunning).Order("id").Find(&running).Error
	if err != nil {
		return err
	}
	var problems []error
	for _, run := range running {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		found, err := s.outcomes(ctx, run)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		late := time.Now().After(run.Deadline)
		if run.OnMaster {
			switch {
			case len(found) > 0 && runnerSucceeded(found[0]) && len(run.Problems) == 0:
				s.finish(run, model.RunSucceeded, "")
			case len(found) > 0 && runnerSucceeded(found[0]):
				s.finish(run, model.RunFailed, "")
			case len(found) > 0:
				s.finish(run, model.RunFailed, "The job failed.")
			case late:
				s.finish(run, model.RunFailed, tooLate)
			}
			continue
		}
		answered := make(map[string]result, len(found))
		for _, item := range found {
			answered[item.ID] = item
		}
		waiting := false
		for _, minion := range run.Minions {
			item, ok := answered[minion]
			if !ok {
				waiting = true
				run.Problems = append(run.Problems, model.RunProblem{Minion: minion, Message: tooLate})
			} else if !item.Success {
				run.Problems = append(run.Problems, model.RunProblem{Minion: minion, Message: failedThere})
			}
		}
		switch {
		case waiting && !late:
		case len(run.Problems) > 0:
			s.finish(run, model.RunFailed, "")
		default:
			s.finish(run, model.RunSucceeded, "")
		}
	}
	return errors.Join(problems...)
}

// outcomes tells who answered a run so far. What was returned is only there for a run on the master,
// where it decides whether the run succeeded.
func (s *Service) outcomes(ctx context.Context, run model.JobRun) ([]result, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	found, err := s.records.outcomes(ctx, run.JID)
	if err != nil || !run.OnMaster || len(found) == 0 {
		return found, err
	}
	return s.records.results(ctx, run.JID)
}

// endAbandoned takes care of runs whose server stopped before it stored the ID of the job. Rollouts are
// no work of a single server.
func (s *Service) endAbandoned(ctx context.Context) error {
	// Whoever looks at these sees why nothing happens until they count as abandoned.
	told := s.tellLooking(s.database.WithContext(ctx).
		Where("planned_jid <> '' AND message = '' AND heartbeat < now() - make_interval(secs => ?)", late.Seconds()))
	var abandoned []model.JobRun
	err := s.database.WithContext(ctx).
		Where("state IN ? AND jid = '' AND steps IS NULL AND heartbeat < now() - make_interval(secs => ?)", active, silence.Seconds()).
		Find(&abandoned).Error
	problems := []error{told, err}
	for _, run := range abandoned {
		problems = append(problems, s.recoverRun(ctx, run))
	}
	return errors.Join(problems...)
}

func (s *Service) cleanUp(ctx context.Context) error {
	s.report("delete unused credentials", credentials.Sweep(ctx, s.database))
	return s.database.WithContext(ctx).
		Where("state NOT IN ? AND created_at < now() - make_interval(days => ?)", unfinished, keepDays).
		Delete(&model.JobRun{}).Error
}

// finish stores the result and tells about it. If several servers come to the result at the same
// time, only one of them does, and gets true.
func (s *Service) finish(run model.JobRun, state, message string) bool {
	return s.end(run, state, message, active...)
}

// end is finish for runs that are in one of the given states.
func (s *Service) end(run model.JobRun, state, message string, from ...string) bool {
	now := time.Now()
	run.State, run.Message, run.FinishedAt = state, message, &now
	found := s.recapHosts(run)
	// Reading large results must not use up the time to save.
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	run.Hosts = found.recaps
	columns := []any{"JID", "Minions", "Problems", "Recovered", "OnMaster", "Message", "FinishedAt", "Hosts"}
	if slices.Contains(from, model.RunQueued) && run.ParentID == nil {
		// What was only stored to start the run later can hold secrets.
		run.Playbook, run.Command = run.Playbook.Short(), nil
		columns = append(columns, "Playbook", "Command")
	}
	result := s.database.WithContext(ctx).Model(&run).Where("state IN ?", from).Select("State", columns...).Updates(&run)
	if result.Error != nil {
		s.log.Error("Failed to store the result of a run", zap.Uint("run", run.ID), zap.Error(result.Error))
		return false
	}
	if result.RowsAffected == 1 {
		s.report("store how a playbook went on devices", storeDevices(ctx, s.database, run, found.recaps, found.facts, now))
		s.report("store the facts of minions", storeMinionFacts(ctx, s.database, run, found.minionFacts, now))
		forward.Send("run", Finished{
			ID: run.ID, Name: run.Name, State: run.State, Message: run.Message, UserID: run.UserID,
			ScheduleID: run.ScheduleID, ParentID: run.ParentID, SavedJobID: run.SavedJobID, JID: run.JID,
			Minions: len(run.Minions), Problems: len(run.Problems), Started: run.CreatedAt, Finished: now,
		})
	}
	if result.RowsAffected == 1 && notifies(run) {
		s.pending.Go(func() { s.tell(run) })
	}
	if result.RowsAffected == 1 && run.Secrets != "" && len(run.Minions) > 0 {
		s.pending.Go(func() { s.removeSecrets(run) })
	}
	if result.RowsAffected == 1 && run.ParentID != nil {
		s.pending.Go(func() { s.report("advance rollouts", s.advance(s.work)) })
	}
	if result.RowsAffected == 1 && (jobOf(run) != nil || run.Runner != "") {
		s.pending.Go(func() { s.report("start queued runs", s.dispatch(s.work)) })
	}
	return result.RowsAffected == 1
}

// Finished is the result of a run as it is forwarded. It leaves out the output, which can hold secrets.
type Finished struct {
	ID         uint      `json:"id"`
	Name       string    `json:"name"`
	State      string    `json:"state"`
	Message    string    `json:"message"`
	UserID     uint      `json:"user_id"`
	ScheduleID *uint     `json:"schedule_id"`
	ParentID   *uint     `json:"rollout_id"`
	SavedJobID *uint     `json:"saved_job_id"`
	JID        string    `json:"jid"`
	Minions    int       `json:"minions"`
	Problems   int       `json:"problems"`
	Started    time.Time `json:"started"`
	Finished   time.Time `json:"finished"`
}

const maxNamedMinions = 20

// notifies tells whether a schedule or a saved job may want to tell about a run. The steps of a rollout
// have neither: the rollout tells about them.
func notifies(run model.JobRun) bool {
	return run.ScheduleID != nil || (run.NotifiesJob && run.SavedJobID != nil)
}

// audience returns when to tell which channels about a run. Exactly one place decides that, so that
// nobody hears about a run twice.
func (s *Service) audience(ctx context.Context, run model.JobRun) (when string, channels []string, err error) {
	if run.ScheduleID != nil {
		var schedule model.JobSchedule
		err = s.database.WithContext(ctx).First(&schedule, *run.ScheduleID).Error
		return schedule.Notify, schedule.Channels, err
	}
	var job model.JobTemplate
	err = s.database.WithContext(ctx).First(&job, *run.SavedJobID).Error
	return job.Notify, job.Channels, err
}

// tell notifies the channels that the schedule or the saved job names. It leaves out the output of the
// job, which can hold secrets.
func (s *Service) tell(run model.JobRun) {
	if !notifies(run) {
		return
	}
	ctx := context.Background()
	when, channels, err := s.audience(ctx, run)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			s.report("load who hears about a run", err)
		}
		return
	}
	// Someone has to act on an approval, so it counts as much as a failure.
	if when != model.NotifyAlways && (when != model.NotifyFailure || run.State == model.RunSucceeded) {
		return
	}
	// The owner of a schedule is who its runs belong to, too.
	var user model.AuthUser
	if err := s.database.WithContext(ctx).First(&user, run.UserID).Error; err != nil {
		s.report("load the user of a run", err)
		return
	}
	problems := []string{}
	for _, channel := range channels {
		if err := s.notifier.Send(ctx, channel, user.Email, describe(run)); err != nil {
			s.log.Error("Failed to send a notification", zap.Uint("run", run.ID), zap.String("channel", channel), zap.Error(err))
			name := channel
			if channel == notify.OwnEmail {
				name = "Email"
			}
			problems = append(problems, name+": "+err.Error())
		}
	}
	if len(problems) > 0 {
		s.report("store why a notification failed", s.database.WithContext(ctx).Model(&run).
			Update("notification_error", strings.Join(problems, "\n")).Error)
	}
}

func describe(run model.JobRun) notify.Message {
	message := notify.Message{Event: run.State}
	switch {
	case run.ScheduleID != nil:
		message.Path = "/schedules?schedule=" + fmt.Sprint(*run.ScheduleID)
	case run.SavedJobID != nil:
		// The history of the job shows its runs to whoever started them and to those who share it.
		message.Path = "/saved-jobs?runs=" + fmt.Sprint(*run.SavedJobID)
	}
	if len(run.Steps) > 0 {
		message.Path = "/rollout/" + fmt.Sprint(run.ID)
	}
	if run.JID != "" {
		message.Path = "/job/" + run.JID
	}
	if run.State == model.RunRunning && run.WaitingSince != nil {
		message.Event, message.Title = "approval", run.Name+" waits for your approval"
		message.Lines = []string{"The rollout goes on with the next step once you approve it."}
		if asksOthers(run) {
			message.Title = run.Name + " waits for someone else's approval"
			starter := "whoever started it"
			if run.ScheduleID != nil {
				starter = "the owner of the schedule"
			}
			message.Lines = []string{"The rollout goes on with the next step once someone other than " + starter + " approves it."}
		}
		return message
	}
	switch run.State {
	case model.RunSucceeded:
		message.Title = run.Name + " succeeded"
		if count := len(run.Minions); count > 0 {
			message.Lines = append(message.Lines, fmt.Sprintf("Minions: %d", count))
		}
	case model.RunMissed:
		message.Title = run.Name + " didn't run"
	default:
		message.Title = run.Name + " failed"
	}
	if run.Message != "" {
		message.Lines = append(message.Lines, run.Message)
	}
	if count := len(run.Problems); count > 0 {
		names := make([]string, 0, maxNamedMinions)
		for _, problem := range run.Problems[:min(count, maxNamedMinions)] {
			names = append(names, problem.Minion)
		}
		line := fmt.Sprintf("Minions with problems (%d): %s", count, strings.Join(names, ", "))
		if count > maxNamedMinions {
			line += ", …"
		}
		message.Lines = append(message.Lines, line)
	}
	return message
}

// sentence turns an error into something to show.
func sentence(err error) string {
	message := err.Error()
	if message == "" {
		return "Unknown error."
	}
	message = strings.ToUpper(message[:1]) + message[1:]
	if !strings.HasSuffix(message, ".") {
		message += "."
	}
	return message
}
