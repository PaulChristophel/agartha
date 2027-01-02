package runs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/devices"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
)

// folder is where minions keep playbooks. Only root can write below it, so nobody else on a minion
// can swap files before they run. playbookFromPath in the web pages reads the names of the files.
const folder = "/var/cache/salt/agartha/playbooks"

const (
	// firstAnswer is how long to wait for minions that may be down. Others take a second or two.
	firstAnswer = 20 * time.Second
	// nextAnswer is for minions that answered before. Unpacking a large project can take a while.
	nextAnswer = 2 * time.Minute
	// installTime is how long installing the requirements may take.
	installTime = 15 * time.Minute
)

// launch is a job that was started.
type launch struct {
	// jid is empty if no minion was ready.
	jid      string
	minions  []string
	problems []model.RunProblem
	// recovered are the minions that didn't answer at first. It also counts if the launch failed.
	recovered []model.RecoveredMinion
	onMaster  bool
	// reached are the minions that a playbook from the master works on, through Salt or over SSH.
	reached []string
	// secrets is the folder of the credentials on the minions.
	secrets string
}

// pathOf names the files of a version on a minion, so that a job shows exactly what it ran.
func pathOf(playbook playbooks.Detail) string {
	return fmt.Sprintf("%s/%d-v%d-%s", folder, playbook.ID, playbook.ContentVersion, playbook.Checksum[:12])
}

func sortedGroups(groups []string) []string {
	sorted := slices.Clone(groups)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}

// copying prepares minions. Those where a step fails are reported and left out of the next ones.
type copying struct {
	service  *Service
	salt     *saltapi.Session
	problems []model.RunProblem
}

func (c *copying) step(ctx context.Context, command model.JobCommand, patience time.Duration, succeeded func(any) bool) ([]string, error) {
	answers, err := c.service.ask(ctx, c.salt, command, patience)
	if err != nil {
		return nil, err
	}
	ready := []string{}
	for _, minion := range sortedKeys(answers) {
		answer := answers[minion]
		if succeeded(answer) {
			ready = append(ready, minion)
			continue
		}
		message, _ := answer.(string)
		if fields := object(answer); fields != nil {
			message, _ = fields["comment"].(string)
		}
		if message == "" {
			message = stateProblem(answer)
		}
		if message == "" {
			message = noAnswer
		}
		c.problems = append(c.problems, model.RunProblem{Minion: minion, Message: message})
	}
	return ready, nil
}

func writeFile(file, contents string) (string, []any, map[string]any) {
	return "file.manage_file", []any{file}, map[string]any{
		"sfn": "", "ret": nil, "source": nil, "source_sum": nil, "user": nil, "group": nil,
		"mode": "0600", "attrs": nil, "saltenv": "base", "backup": "",
		"makedirs": true, "dir_mode": "0700",
		"contents": contents, "show_changes": false,
	}
}

func wasWritten(answer any) bool {
	written, _ := object(answer)["result"].(bool)
	return written
}

// copyProject puts the archive on the minions that don't have it yet, and unpacks it.
func (c *copying) copyProject(ctx context.Context, playbook playbooks.Detail, minions []string) ([]string, error) {
	base := pathOf(playbook)
	archive := base + ".zip"
	// Salt repeats the arguments of a job in every return, so the archive is sent only where needed.
	present, err := c.service.ask(ctx, c.salt, onMinions(minions, "file.find", []any{folder}, map[string]any{
		// The name holds the checksum. The size tells whether the file is complete.
		"name": path.Base(archive), "type": "f", "size": fmt.Sprintf("%db", len(playbook.Archive)), "maxdepth": 1,
	}), nextAnswer)
	if err != nil {
		return nil, err
	}
	ready, missing := []string{}, []string{}
	for _, minion := range minions {
		if found, _ := present[minion].([]any); slices.Contains(found, any(archive)) {
			ready = append(ready, minion)
		} else {
			missing = append(missing, minion)
		}
	}
	if len(missing) > 0 {
		received, err := c.step(ctx, onMinions(missing, "hashutil.base64_decodefile", nil, map[string]any{
			"instr": base64.StdEncoding.EncodeToString(playbook.Archive), "outfile": archive,
		}), nextAnswer, func(answer any) bool { return answer == true })
		if err != nil {
			return nil, err
		}
		ready = append(ready, received...)
		slices.Sort(ready)
	}
	if len(ready) == 0 {
		return ready, nil
	}
	return c.step(ctx, onMinions(ready, "archive.unzip", []any{archive, base}, nil), nextAnswer, func(answer any) bool {
		_, unpacked := answer.([]any)
		return unpacked
	})
}

// saltPython is a template for the Python that a minion uses for its own tasks. Like Ansible, it prefers
// a newer Python that has its version in its name. Only without one, it takes the Python that comes with
// Salt, because the one of the system may be too old for Ansible. The configuration of a project wins.
// It is read from its file, because lookup('config') returns this variable itself since Ansible 2.20.
const saltPython = `{% set wanted = lookup('env', 'ANSIBLE_PYTHON_INTERPRETER') or ` +
	`((lookup('ini', 'interpreter_python', section='defaults', file=ansible_config_file, default='auto') ` +
	`if ansible_config_file | default('') else 'auto').split(';')[0] | trim) or 'auto' %}` +
	`{{ wanted if not wanted.startswith('auto') else lookup('pipe', 'for name in ' ~ ` +
	`(lookup('config', 'INTERPRETER_PYTHON_FALLBACK') | reject('in', ['/usr/bin/python3', 'python3', '/usr/bin/python', 'python']) | join(' ')) ~ ` +
	`'; do command -v "$name" >/dev/null && echo auto && exit; done; ` +
	`command -v /opt/saltstack/salt/bin/python3 || echo auto') }}`

// minionGroup holds a minion that runs a playbook on itself.
const minionGroup = "agartha_minion"

// localInventory is the inventory of a minion that belongs to groups of an inventory. A minion runs the
// playbook on itself, so it is JSON about localhost. Without an inventory, it has only the groups.
func localInventory(minion string, groups []string, ansible *model.InventoryAnsible) (string, error) {
	host := map[string]any{"localhost": map[string]any{"ansible_connection": "local"}}
	member, children := map[string]any{"localhost": map[string]any{}}, map[string]any{}
	for _, name := range groups {
		children[name] = map[string]any{"hosts": member}
	}
	all := map[string]any{"hosts": host, "children": children}
	// A group of its own, because other devices that a playbook adds must look for Python themselves.
	// The lowest priority lets all other groups win.
	children[minionGroup] = map[string]any{"hosts": member, "vars": map[string]any{
		"ansible_python_interpreter": saltPython, "ansible_group_priority": 0,
	}}
	if ansible != nil {
		if len(ansible.Variables) > 0 {
			all["vars"] = ansible.Variables
		}
		if _, own := ansible.Variables["ansible_python_interpreter"]; own {
			delete(children, minionGroup)
		}
		for _, group := range ansible.Groups {
			_, chosen := children[group.Name]
			if !chosen && !devices.Holds(group, minion) {
				continue
			}
			children[group.Name] = map[string]any{"hosts": member, "vars": group.Variables}
		}
	}
	encoded, err := json.Marshal(map[string]any{"all": all})
	return string(encoded), err
}

// writeInventories tells minions about their groups and variables. The path is the same on all of them,
// because a job names only one, but what it holds depends on the groups that a minion belongs to.
func (c *copying) writeInventories(ctx context.Context, minions, groups []string, ansible *model.InventoryAnsible) (string, []string, error) {
	described, err := json.Marshal([]any{groups, ansible})
	if err != nil {
		return "", nil, err
	}
	file := fmt.Sprintf("%s/inventory-%x.json", folder, sha256.Sum256(described))
	receivers := map[string][]string{}
	for _, minion := range minions {
		contents, err := localInventory(minion, groups, ansible)
		if err != nil {
			return "", nil, err
		}
		receivers[contents] = append(receivers[contents], minion)
	}
	ready := []string{}
	for _, contents := range slices.Sorted(maps.Keys(receivers)) {
		function, args, kwargs := writeFile(file, contents)
		written, err := c.step(ctx, onMinions(receivers[contents], function, args, kwargs), nextAnswer, wasWritten)
		if err != nil {
			return "", nil, err
		}
		ready = append(ready, written...)
	}
	slices.Sort(ready)
	return file, ready, nil
}

// startOnMinions copies a playbook to the minions and starts it on those that received it. Each
// minion runs the playbook on itself, as a member of the chosen groups.
func (s *Service) startOnMinions(ctx context.Context, salt *saltapi.Session, playbook playbooks.Detail, job model.PlaybookJob, bundle credentials.Bundle) (result launch, err error) {
	var recovered []model.RecoveredMinion
	defer func() { result.recovered = recovered }()
	groups, base := sortedGroups(job.Groups), pathOf(playbook)
	var inventory strings.Builder
	inventory.WriteString(folder + "/inventory")
	for _, name := range groups {
		inventory.WriteString("+" + name)
	}
	inventory.WriteString(".json")
	isProject := len(playbook.Archive) > 0

	copying := copying{service: s, salt: salt}
	contents, err := localInventory("", groups, nil)
	if err != nil {
		return launch{}, err
	}
	function, args, kwargs := writeFile(inventory.String(), contents)
	first := model.JobCommand{Client: "local", Tgt: job.Tgt, TgtType: job.TgtType, Fun: function, Args: args, Kwargs: kwargs}
	if job.RestartSilent {
		answering, silent, restarted, err := s.answering(ctx, salt, job)
		if err != nil {
			return launch{}, err
		}
		recovered = restarted
		if len(answering) == 0 {
			return launch{problems: silent}, nil
		}
		copying.problems, first = silent, onMinions(answering, function, args, kwargs)
	}
	// This also creates the folder.
	ready, err := copying.step(ctx, first, firstAnswer, wasWritten)
	if err != nil {
		return launch{}, err
	}
	if len(ready) == 0 && len(copying.problems) == 0 {
		return launch{}, errNoMatch
	}
	inventoryFile := inventory.String()
	if len(ready) > 0 && job.Inventory != nil {
		if inventoryFile, ready, err = copying.writeInventories(ctx, ready, groups, job.Inventory); err != nil {
			return launch{}, err
		}
	}
	file := base + ".yml"
	if len(ready) > 0 {
		if isProject {
			file = base + "/" + playbook.Entry
			ready, err = copying.copyProject(ctx, playbook, ready)
		} else {
			function, args, kwargs = writeFile(file, playbook.Content)
			ready, err = copying.step(ctx, onMinions(ready, function, args, kwargs), nextAnswer, wasWritten)
		}
		if err != nil {
			return launch{}, err
		}
	}
	if len(ready) > 0 && isProject && len(playbook.Requirements) > 0 {
		if ready, err = copying.installRequirements(ctx, playbook, ready); err != nil {
			return launch{}, err
		}
	}
	secrets, playbookOptions := "", map[string]any{}
	if len(ready) > 0 && !bundle.Empty() {
		if ready, secrets, playbookOptions, err = copying.deliverToMinions(ctx, bundle, ready, true); err != nil {
			return launch{}, err
		}
	}
	if len(ready) == 0 {
		return launch{problems: copying.problems, secrets: secrets}, nil
	}

	options := map[string]any{"inventory": inventoryFile}
	if len(playbookOptions) > 0 {
		options["playbook_kwargs"] = playbookOptions
	}
	if isProject {
		options["rundir"] = base
	}
	variables := maps.Clone(job.Variables)
	if key, ok := playbookOptions["private_key"]; ok {
		// For tasks that use the key themselves, such as git, and plays that connect through SSH.
		variables = withVariable(variables, "agartha_ssh_key_file", key)
		if bundle.User != "" {
			variables = withVariable(variables, "agartha_ssh_user", bundle.User)
		}
	}
	if len(variables) > 0 {
		options["extra_vars"] = variables
	}
	if job.Tags != "" {
		options["tags"] = job.Tags
	}
	if job.SkipTags != "" {
		options["skip_tags"] = job.SkipTags
	}
	if job.Check {
		options["check"] = true
	}
	if job.Check || job.Diff {
		options["diff"] = true
	}
	started, err := s.handOver(ctx, salt, onMinions(ready, "ansible.playbooks", []any{file}, options),
		launch{minions: ready, problems: copying.problems, recovered: recovered, secrets: secrets})
	if err == nil && started.JID == "" {
		err = errors.New("Salt did not start the playbook") //nolint:staticcheck // Salt is a name.
	}
	if err != nil {
		if secrets != "" && !unanswered(err) {
			// Nothing will remove them at the end of the run.
			_, removing := salt.Start(context.WithoutCancel(ctx), onMinions(ready, "file.remove", []any{secrets}, nil))
			s.report("remove credentials from minions", removing)
		}
		return launch{}, err
	}
	return launch{jid: started.JID, minions: started.Minions, problems: copying.problems, secrets: secrets}, nil
}

// requirementsScript installs roles and collections next to the playbook, where Ansible always looks
// and where they can't affect other playbooks. A finished installation is kept for the next runs of
// this version. The configuration makes sure that the address of the server needs no quoting.
func requirementsScript(playbook playbooks.Detail, galaxyServer string) string {
	server := ""
	if galaxyServer != "" {
		server = " --server '" + galaxyServer + "'"
	}
	target := path.Dir(playbook.Entry)
	done := "'" + target + "/.agartha-requirements'"
	lines := []string{
		"set -e",
		"[ ! -e " + done + " ] || exit 0",
		// Ansible needs UTF-8, but Salt sets the C locale for commands.
		"unset LANG LANGUAGE LC_ALL LC_CTYPE LC_COLLATE LC_MESSAGES LC_MONETARY LC_NUMERIC LC_TIME",
		"unset LC_PAPER LC_NAME LC_ADDRESS LC_TELEPHONE LC_MEASUREMENT LC_IDENTIFICATION",
	}
	for _, item := range playbook.Requirements {
		lines = append(lines, fmt.Sprintf("ansible-galaxy %s install%s -r '%s' -p '%s/%ss' </dev/null", item.Type, server, item.File, target, item.Type))
	}
	return strings.Join(append(lines, "touch "+done), "\n")
}

func (c *copying) installRequirements(ctx context.Context, playbook playbooks.Detail, minions []string) ([]string, error) {
	started, err := c.salt.Start(ctx, onMinions(minions, "cmd.run_all", []any{requirementsScript(playbook, c.service.galaxyServer())}, map[string]any{
		"cwd": pathOf(playbook), "shell": "/bin/sh", "python_shell": true,
	}))
	if err != nil {
		return nil, err
	}
	if started.JID == "" {
		return nil, errors.New("Salt did not start installing the requirements") //nolint:staticcheck // Salt is a name.
	}
	answers := map[string]any{}
	for deadline := time.Now().Add(installTime); len(answers) < len(minions) && time.Now().Before(deadline); {
		if err := sleep(ctx, c.service.pollInterval); err != nil {
			return nil, err
		}
		// The output only matters once there is more of it.
		count, err := c.service.records.count(ctx, started.JID)
		if err == nil && count == int64(len(answers)) {
			continue
		}
		var found []result
		if err == nil {
			found, err = c.service.records.results(ctx, started.JID)
		}
		if err != nil {
			c.service.log.Sugar().Warnf("%v", err)
			continue
		}
		for _, result := range found {
			answers[result.ID] = result.Return.Data
		}
	}
	ready := []string{}
	for _, minion := range minions {
		answer, answered := answers[minion]
		code, known := exitCode(answer)
		switch {
		case !answered:
			c.problems = append(c.problems, model.RunProblem{Minion: minion, Message: "The requirements were not installed in time (job " + started.JID + ")."})
		case known && code == 0:
			ready = append(ready, minion)
		default:
			c.problems = append(c.problems, model.RunProblem{Minion: minion, Message: "The requirements can't be installed: " + outputOf(answer)})
		}
	}
	return ready, nil
}

func withVariable(variables map[string]any, name string, value any) map[string]any {
	if variables == nil {
		variables = map[string]any{}
	}
	variables[name] = value
	return variables
}
