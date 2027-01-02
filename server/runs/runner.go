package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/devices"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
)

// ErrRunnerDenied means that Salt doesn't let the user run commands on the runner.
var ErrRunnerDenied = errors.New("your Salt permissions don't let you run commands (cmd.run_all) on the runner of these devices")

// errLoginPlace keeps passwords of devices from places where nothing would use them.
var errLoginPlace = errors.New("device logins are only for runs from a runner")

// Elsewhere, Ansible takes one key.
var errKeysPlace = errors.New("a run can use only one SSH key, except from a runner")

// startOnRunner runs a playbook on a minion that reaches the devices of an inventory. Salt checks
// whether the user may run commands there. The devices need no Salt.
func (s *Service) startOnRunner(ctx context.Context, salt *saltapi.Session, playbook playbooks.Detail, job model.PlaybookJob, bundle credentials.Bundle, test bool) (launch, error) {
	if job.Devices == nil {
		return launch{}, errors.New("the run has no devices")
	}
	input := programInput(playbook, job, devices.Inventory(job.Devices.List))
	input["host_keys"], input["test"] = devices.HostKeys(job.Devices.List), test
	title := playbookTitle(playbook)
	if test {
		title = "connection test"
	}
	return s.startProgram(ctx, salt, job.Devices.Runner, title, job.Environment, input, bundle)
}

// startProgram starts program.py on a runner, with the Ansible of one of its environments or, without a
// name, the one on its path.
func (s *Service) startProgram(ctx context.Context, salt *saltapi.Session, runner, title, environment string, input map[string]any, bundle credentials.Bundle) (launch, error) {
	copying := copying{service: s, salt: salt}
	ready, err := copying.step(ctx, onMinions([]string{runner}, "test.ping", nil, nil), firstAnswer, func(answer any) bool { return answer == true })
	if errors.Is(err, saltapi.ErrDenied) {
		return launch{}, ErrRunnerDenied
	}
	if err != nil {
		return launch{}, err
	}
	if len(ready) == 0 {
		return launch{}, fmt.Errorf("the runner %s didn't answer", runner)
	}

	// The program deletes the files as soon as it has read them.
	secrets := ""
	input["credentials"], input["user"], input["users_differ"] = nil, bundle.User, bundle.UsersDiffer
	if !bundle.Empty() {
		if ready, secrets, _, err = copying.deliverToMinions(ctx, bundle, ready, false); err != nil {
			return launch{}, err
		}
		if len(ready) == 0 {
			return launch{problems: copying.problems, minions: []string{runner}, secrets: secrets}, nil
		}
		input["credentials"] = secrets
	}
	input["galaxy_server"] = s.galaxyServer()
	stdin, err := json.Marshal(input)
	if err != nil {
		return launch{}, fmt.Errorf("encode the playbook: %w", err)
	}
	script := programScript(title, randomHex(16), model.OnRunner, environment)
	started, err := s.handOver(ctx, salt, onMinions(ready, "cmd.run_all", []any{script}, shellOptions(stdin)), launch{minions: ready, secrets: secrets})
	switch {
	case errors.Is(err, saltapi.ErrDenied):
		err = ErrRunnerDenied
	case err == nil && started.JID == "":
		err = errors.New("Salt did not start the playbook") //nolint:staticcheck // Salt is a name.
	}
	if err != nil {
		if secrets != "" && !unanswered(err) {
			_, removing := salt.Start(context.WithoutCancel(ctx), onMinions(ready, "file.remove", []any{secrets}, nil))
			s.report("remove credentials from a runner", removing)
		}
		return launch{}, err
	}
	return launch{jid: started.JID, minions: started.Minions, secrets: secrets}, nil
}

// DeviceTest finds out whether a runner reaches the devices of an inventory, and with which SSH keys
// they answer.
type DeviceTest struct {
	Devices     model.DeviceTarget
	Credentials []uint
}

// Devices without Python can run this too.
const testPlaybook = `- name: Sign in to the devices
  hosts: all
  gather_facts: false
  tasks:
    - name: Run a command
      ansible.builtin.raw: echo agartha
      changed_when: false
`

func (s *Service) launchTest(ctx context.Context, user model.AuthUser, test DeviceTest, signIn func(context.Context) (session, func(), error)) (launch, error) {
	bundle, err := credentials.Prepare(ctx, s.database, s.credentials, user, test.Credentials)
	if err != nil {
		return launch{}, fmt.Errorf("credentials: %w", err)
	}
	signedIn, end, err := signIn(ctx)
	if err != nil {
		return launch{}, err
	}
	defer end()
	job := model.PlaybookJob{Place: model.OnRunner, Devices: &test.Devices, Forks: testForks}
	return s.startOnRunner(ctx, signedIn.salt, playbooks.Detail{Content: testPlaybook}, job, bundle, true)
}

const testForks = 25

// StopOnRunner stops a playbook that startOnRunner started. Unlike a signal from Salt, this lets the
// job return, so that its run ends too. It returns false if the runner doesn't run it any more.
func (s *Service) StopOnRunner(ctx context.Context, token, runner, run string) (bool, error) {
	if !masterRunID.MatchString(run) || !devices.ValidRunner(runner) {
		return false, errors.New("the run has no valid ID")
	}
	answers, err := s.ask(ctx, s.salt.Session(token), onMinions([]string{runner}, "cmd.run_all", []any{stopScript(run)}, shellOptions(nil)), firstAnswer)
	switch {
	case errors.Is(err, saltapi.ErrDenied):
		return false, ErrRunnerDenied
	case err != nil:
		return false, err
	case answers[runner] == nil:
		return false, fmt.Errorf("the runner %s didn't answer", runner)
	}
	return stopped(answers[runner], "runner")
}
