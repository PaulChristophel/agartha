package runs

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/devices"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"go.uber.org/zap"
)

// The shell gets the first two between single quotes, so they may not contain any.
var (
	//go:embed master/program.py
	programSource string
	//go:embed master/stop.py
	stopSource string
	//go:embed master/reporter.py
	reporterSource string
	//go:embed master/agartha_salt.py
	connectionSource string
	//go:embed master/agartha_progress.py
	progressSource string
)

// ErrMasterDenied means that the user may not run commands on the Salt master.
var ErrMasterDenied = errors.New("your Salt permissions don't let you run any command on the master (salt.cmd) and on all minions")

// Salt's own pip puts Ansible in a folder that isn't on the path.
const ansiblePath = `for dir in /opt/saltstack/salt/extras-*/bin; do
  [ ! -x "$dir/ansible-playbook" ] || PATH="$PATH:$dir"
done
PATH="$PATH:/opt/saltstack/salt/bin"
export PATH`

// AnsibleVersionCommand asks the master for the version of the Ansible that runs there would use.
func AnsibleVersionCommand() model.JobCommand {
	script := ansiblePath + "\nansible-playbook --version"
	return model.JobCommand{Client: "runner", Fun: "salt.cmd", Args: []any{"cmd.run_all", script}, Kwargs: shellOptions(nil)}
}

// environmentsFolder is where runners keep other versions of Ansible, each in a Python environment of its
// own. The web pages install and list them there.
const environmentsFolder = "/opt/agartha/ansible"

// environmentPath puts the commands of an environment before all others. Only names that
// environmentName allows may get here.
func environmentPath(name string) string {
	if name == "" {
		return ""
	}
	return fmt.Sprintf(`
if [ ! -x '%[1]s/%[2]s/bin/ansible-playbook' ]; then
  echo 'The runner has no Ansible environment %[2]s. It has:' $(ls '%[1]s' 2>/dev/null || echo none) >&2
  exit 1
fi
PATH='%[1]s/%[2]s/bin':"$PATH"`, environmentsFolder, name)
}

// programScript starts with a line that masterRunOf and runnerRunOf in the web pages read. The place is
// master or runner.
func programScript(title, run, place, environment string) string {
	return fmt.Sprintf(`# Agartha %s run %s
%s
if ! command -v ansible-playbook >/dev/null; then
  echo 'Ansible is not installed on the %s.' >&2
  exit 1
fi
exec python3 -c '%s' %s %s`, title, run, ansiblePath+environmentPath(environment), map[string]string{model.OnMaster: "Salt master", model.OnRunner: "runner"}[place], programSource, run, place)
}

func playbookTitle(playbook playbooks.Detail) string {
	return fmt.Sprintf("playbook %d version %d", playbook.ID, playbook.ContentVersion)
}

// programInput is what program.py needs to run a playbook.
func programInput(playbook playbooks.Detail, job model.PlaybookJob, inventory map[string]any) map[string]any {
	variables, requirements := job.Variables, playbook.Requirements
	if variables == nil {
		variables = map[string]any{}
	}
	if requirements == nil {
		requirements = []playbooks.Requirement{}
	}
	input := map[string]any{
		"check": job.Check, "diff": job.Check || job.Diff, "forks": job.Forks, "verbosity": job.Verbosity,
		"tags": job.Tags, "skip-tags": job.SkipTags, "limit": job.Limit, "variables": variables,
		"inventory":    inventory,
		"requirements": requirements,
		"entry":        "playbook.yml", "content": playbook.Content, "archive": nil,
		"files": map[string]string{"reporter.py": reporterSource, "agartha_progress.py": progressSource, "agartha_salt.py": connectionSource},
	}
	if len(playbook.Archive) > 0 {
		input["entry"], input["content"], input["archive"] = playbook.Entry, "", playbook.Archive
	}
	return input
}

func randomHex(size int) string {
	random := make([]byte, size)
	_, _ = rand.Read(random)
	return hex.EncodeToString(random)
}

func onMaster(script string, stdin []byte) model.JobCommand {
	return model.JobCommand{Client: "runner", Fun: "salt.cmd", Args: []any{"cmd.run_all", script}, Kwargs: shellOptions(stdin)}
}

func shellOptions(stdin []byte) map[string]any {
	kwargs := map[string]any{"shell": "/bin/sh", "python_shell": true}
	if stdin != nil {
		kwargs["stdin"], kwargs["stdin_raw_newlines"] = string(stdin), true
	}
	return kwargs
}

// masterInventory is JSON, which Ansible reads as YAML.
func masterInventory(minions, groups []string, ansible *model.InventoryAnsible) map[string]any {
	hosts := make(map[string]any, len(minions))
	for _, id := range minions {
		hosts[id] = map[string]any{}
	}
	children := make(map[string]any, len(groups))
	for _, name := range groups {
		children[name] = map[string]any{"hosts": hosts}
	}
	variables := map[string]any{}
	if ansible != nil {
		maps.Copy(variables, ansible.Variables)
		for _, group := range ansible.Groups {
			addGroup(children, group, minions, hosts)
		}
	}
	variables["ansible_connection"] = "agartha_salt"
	return map[string]any{"all": map[string]any{
		"hosts":    hosts,
		"vars":     variables,
		"children": children,
	}}
}

// sshGroup holds the minions that Ansible reaches over SSH because they don't answer.
const sshGroup = "agartha_over_ssh"

// reachOverSSH changes how Ansible connects to some hosts of an inventory from masterInventory. What the
// user's inventory says about SSH, such as the user or the port, still counts.
func reachOverSSH(inventory map[string]any, minions []string, ansible *model.InventoryAnsible, user string) {
	all := object(inventory["all"])
	hosts, members := object(all["hosts"]), map[string]any{}
	for _, id := range minions {
		// Only variables of the host win over those of all groups.
		object(hosts[id])["ansible_connection"] = "ssh"
		members[id] = map[string]any{}
	}
	if user == "" {
		return
	}
	defaults := map[string]any{"ansible_user": user}
	if user != "root" {
		// Through Salt, all tasks run as root.
		defaults["ansible_become"] = true
	}
	if ansible != nil {
		for name := range ansible.Variables {
			delete(defaults, name)
		}
	}
	// The lowest priority lets all other groups win.
	defaults["ansible_group_priority"] = 0
	object(all["children"])[sshGroup] = map[string]any{"hosts": members, "vars": defaults}
}

// addGroup adds a group of an inventory, or its variables if all hosts are in the group already.
func addGroup(children map[string]any, group model.MinionGroup, minions []string, hosts map[string]any) {
	members := hosts
	if _, chosen := children[group.Name]; !chosen {
		members = map[string]any{}
		for _, id := range minions {
			if devices.Holds(group, id) {
				members[id] = map[string]any{}
			}
		}
	}
	added := map[string]any{"hosts": members}
	if len(group.Variables) > 0 {
		added["vars"] = group.Variables
	}
	children[group.Name] = added
}

// startOnMaster runs a playbook on the Salt master, from where Ansible reaches the minions through
// Salt, or over SSH if they don't answer and the job allows it. They need Python but not Ansible. The
// caller must check the permissions of the user.
func (s *Service) startOnMaster(ctx context.Context, salt *saltapi.Session, playbook playbooks.Detail, job model.PlaybookJob, bundle credentials.Bundle) (result launch, err error) {
	minions, problems, restarted, err := s.answering(ctx, salt, job)
	if err != nil {
		return launch{}, err
	}
	recovered := restarted
	defer func() {
		if result.recovered = recovered; err != nil {
			// Ansible never connected to the others.
			result.recovered = restarted
		}
	}()
	inventory := masterInventory(minions, sortedGroups(job.Groups), job.Inventory)
	if job.SSHFallback && len(problems) > 0 {
		overSSH := make([]string, 0, len(problems))
		for _, problem := range problems {
			overSSH = append(overSSH, problem.Minion)
			recovered = append(recovered, model.RecoveredMinion{Minion: problem.Minion, How: model.RecoveredBySSH, Message: problem.Message})
		}
		s.log.Info("Ansible reaches minions that don't answer over SSH", zap.Strings("minions", overSSH))
		minions, problems = append(minions, overSSH...), []model.RunProblem{}
		slices.Sort(minions)
		inventory = masterInventory(minions, sortedGroups(job.Groups), job.Inventory)
		reachOverSSH(inventory, overSSH, job.Inventory, bundle.User)
	}
	if len(minions) == 0 {
		return launch{problems: problems}, nil
	}

	input := programInput(playbook, job, inventory)
	// The run takes the credentials from the database and deletes them, so no job holds them.
	input["credentials"], input["user"] = nil, bundle.User
	delivery := ""
	if !bundle.Empty() {
		if delivery, _, err = s.credentials.Deliver(ctx, s.database, bundle, nil, nil); err != nil {
			return launch{}, err
		}
		input["credentials"] = delivery
	}
	started, err := s.startScript(ctx, salt, playbook, input, launch{problems: problems, recovered: recovered, onMaster: true, reached: minions})
	if err != nil && delivery != "" && !unanswered(err) {
		s.report("withdraw credentials", credentials.Withdraw(context.WithoutCancel(ctx), s.database, delivery))
	}
	if err != nil {
		return launch{}, err
	}
	return launch{jid: started, problems: problems, onMaster: true, reached: minions}, nil
}

func (s *Service) startScript(ctx context.Context, salt *saltapi.Session, playbook playbooks.Detail, input map[string]any, known launch) (string, error) {
	input["galaxy_server"] = s.galaxyServer()
	stdin, err := json.Marshal(input)
	if err != nil {
		return "", fmt.Errorf("encode the playbook: %w", err)
	}
	started, err := s.handOver(ctx, salt, onMaster(programScript(playbookTitle(playbook), randomHex(16), model.OnMaster, ""), stdin), known)
	if errors.Is(err, saltapi.ErrDenied) {
		return "", ErrMasterDenied
	}
	if err != nil {
		return "", err
	}
	if started.JID == "" {
		return "", errors.New("Salt did not start the playbook") //nolint:staticcheck // Salt is a name.
	}
	return started.JID, nil
}

var masterRunID = regexp.MustCompile(`^[0-9a-f]{1,64}$`)

// StopOnMaster stops a playbook that startOnMaster started. It returns false if the master doesn't
// run it, for example because it has finished. The caller must check the permissions of the user.
func (s *Service) StopOnMaster(ctx context.Context, token, run string) (bool, error) {
	if !masterRunID.MatchString(run) {
		return false, errors.New("the run has no valid ID")
	}
	answers, err := s.salt.Session(token).Call(ctx, onMaster(stopScript(run), nil))
	if errors.Is(err, saltapi.ErrDenied) {
		return false, ErrMasterDenied
	}
	if err != nil {
		return false, err
	}
	var answer any
	if len(answers) > 0 {
		answer = answers[0]
	}
	return stopped(answer, "Salt master")
}

func stopScript(run string) string {
	return fmt.Sprintf("# Agartha stop run %s\n%s\nexec python3 -c '%s' %s", run, ansiblePath, stopSource, run)
}

// stopped reads the answer of stop.py.
func stopped(answer any, place string) (bool, error) {
	output, _ := object(answer)["stdout"].(string)
	switch strings.TrimSpace(output) {
	case "stopping":
		return true, nil
	case "not running":
		return false, nil
	}
	return false, fmt.Errorf("the %s did not stop the playbook: %s", place, outputOf(answer))
}
