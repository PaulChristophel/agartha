package transfer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PaulChristophel/agartha/server/devices"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/survey"
	"github.com/PaulChristophel/agartha/server/teams"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// This reads what "awx export" writes for Ansible Tower, AWX and the Automation Controller, and turns
// it into a File. What Agartha can't take over is left out with a reason, rather than keeping the
// rest from being imported. Someone can solve that and import the same file again.

// Note tells something about one or more things in an export of Tower.
type Note struct {
	Text  string   `json:"text"`
	Names []string `json:"names"`
}

// noteList groups names by text, in the order in which the texts came up.
type noteList []Note

func (l *noteList) add(name, text string) {
	i := slices.IndexFunc(*l, func(note Note) bool { return note.Text == text })
	if i < 0 {
		*l = append(*l, Note{Text: text, Names: []string{name}})
	} else if !slices.Contains((*l)[i].Names, name) {
		(*l)[i].Names = append((*l)[i].Names, name)
	}
}

// without drops what is about things that were left out.
func (l noteList) without(names map[string]bool) noteList {
	kept := noteList{}
	for _, note := range l {
		note.Names = slices.DeleteFunc(slices.Clone(note.Names), func(name string) bool { return names[name] })
		if len(note.Names) > 0 {
			kept = append(kept, note)
		}
	}
	return kept
}

// followed is a playbook here that follows a Git repository.
type followed struct {
	ID    uint
	Name  string
	Own   bool
	URL   string
	Ref   string
	Entry string
}

// followedPlaybooks returns those that the user may use, the user's own first.
func followedPlaybooks(tx *gorm.DB, user uint) ([]followed, error) {
	var stored []model.Playbook
	if err := tx.Select("id", "name", "user_id").Where(teams.Visible(model.SharedPlaybook, user)).Order("id").Find(&stored).Error; err != nil {
		return nil, err
	}
	ids := make([]uint, len(stored))
	for i, playbook := range stored {
		ids[i] = playbook.ID
	}
	var sources []model.PlaybookSource
	if err := tx.Where("playbook_id IN ?", ids).Find(&sources).Error; err != nil {
		return nil, err
	}
	found := []followed{}
	for _, own := range []bool{true, false} {
		for _, playbook := range stored {
			i := slices.IndexFunc(sources, func(source model.PlaybookSource) bool { return source.PlaybookID == playbook.ID })
			if i < 0 || (playbook.UserID == user) != own {
				continue
			}
			found = append(found, followed{
				ID: playbook.ID, Name: playbook.Name, Own: own,
				URL: sources[i].URL, Ref: sources[i].Ref, Entry: path.Join(sources[i].Folder, sources[i].Entry),
			})
		}
	}
	return found, nil
}

// key is the natural key of something in the export, by which other things refer to it.
type key struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Organization *key   `json:"organization"`
	Inventory    *key   `json:"inventory"`
}

func (k *key) is(other *key) bool {
	if k == nil || other == nil {
		return false
	}
	organization := func(k *key) string {
		if k.Organization == nil {
			return ""
		}
		return k.Organization.Name
	}
	return k.Name == other.Name && organization(k) == organization(other)
}

type towerProject struct {
	Key    *key   `json:"natural_key"`
	Name   string `json:"name"`
	Kind   string `json:"scm_type"`
	URL    string `json:"scm_url"`
	Branch string `json:"scm_branch"`
}

type towerGroup struct {
	Name      string `json:"name"`
	Variables any    `json:"variables"`
	Related   struct {
		Hosts    []key `json:"hosts"`
		Children []key `json:"children"`
	} `json:"related"`
}

type towerHost struct {
	Name      string `json:"name"`
	Enabled   *bool  `json:"enabled"`
	Variables any    `json:"variables"`
	Related   struct {
		Groups []key `json:"groups"`
	} `json:"related"`
}

type towerInventory struct {
	Key         *key   `json:"natural_key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Variables   any    `json:"variables"`
	Related     struct {
		Hosts  []towerHost  `json:"hosts"`
		Groups []towerGroup `json:"groups"`
	} `json:"related"`
}

type towerSource struct {
	Inventory *key `json:"inventory"`
}

type towerQuestion struct {
	Label    string   `json:"question_name"`
	Help     string   `json:"question_description"`
	Variable string   `json:"variable"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Default  any      `json:"default"`
	Choices  any      `json:"choices"`
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
}

type towerJob struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	JobType     string  `json:"job_type"`
	Inventory   *key    `json:"inventory"`
	Project     *key    `json:"project"`
	Playbook    string  `json:"playbook"`
	Branch      string  `json:"scm_branch"`
	Forks       int     `json:"forks"`
	Limit       string  `json:"limit"`
	Verbosity   int     `json:"verbosity"`
	Variables   any     `json:"extra_vars"`
	Tags        string  `json:"job_tags"`
	SkipTags    string  `json:"skip_tags"`
	StartAt     string  `json:"start_at_task"`
	Handlers    bool    `json:"force_handlers"`
	Timeout     int     `json:"timeout"`
	Become      bool    `json:"become_enabled"`
	Diff        bool    `json:"diff_mode"`
	Slices      int     `json:"job_slice_count"`
	Survey      bool    `json:"survey_enabled"`
	Webhook     string  `json:"webhook_service"`
	Environment *key    `json:"execution_environment"`
	Related     related `json:"related"`

	AskVariables bool `json:"ask_variables_on_launch"`
}

type related struct {
	Credentials []key `json:"credentials"`
	Schedules   []struct {
		Name string `json:"name"`
	} `json:"schedules"`
	Survey struct {
		Spec []towerQuestion `json:"spec"`
	} `json:"survey_spec"`
	OnError   []key `json:"notification_templates_error"`
	OnSuccess []key `json:"notification_templates_success"`
	OnStart   []key `json:"notification_templates_started"`
}

// isTower tells whether a file is an export of Tower.
func isTower(fields map[string]any) bool {
	if _, ours := fields["agartha"]; ours {
		return false
	}
	for _, name := range []string{"job_templates", "inventory", "projects", "workflow_job_templates"} {
		if _, ok := fields[name].([]any); ok {
			return true
		}
	}
	return false
}

// tower converts an export.
type tower struct {
	runner    string
	followed  []followed
	projects  []towerProject
	inventory []towerInventory
	file      File
	// playbooks has the IDs of the playbooks here that the jobs use, by name.
	playbooks map[string]uint
	left      noteList
	notes     noteList
}

const (
	encrypted = "$encrypted$"
	maxForks  = 100
	maxDetail = 4

	// Things of different kinds can have the same name.
	inventoryLabel = "Inventory "
	jobLabel       = "Saved job "
)

// assets decodes a list of the export. Those that can't be read are left out.
func assets[T any](t *tower, fields map[string]any, name string) []T {
	list, _ := fields[name].([]any)
	read := make([]T, 0, len(list))
	for _, item := range list {
		var asset T
		encoded, err := json.Marshal(item)
		if err == nil {
			err = json.Unmarshal(encoded, &asset)
		}
		if err != nil {
			label := name
			if values, ok := item.(map[string]any); ok {
				if text, ok := values["name"].(string); ok {
					label = text
				}
			}
			t.left.add(label, "The export has it in a form that Agartha can't read.")
			continue
		}
		read = append(read, asset)
	}
	return read
}

func convertTower(fields map[string]any, runner string, followed []followed) *tower {
	t := &tower{runner: runner, followed: followed, file: File{Agartha: format}, playbooks: map[string]uint{}, left: noteList{}, notes: noteList{}}
	t.projects = assets[towerProject](t, fields, "projects")
	t.inventory = assets[towerInventory](t, fields, "inventory")
	sources := assets[towerSource](t, fields, "inventory_sources")
	for _, item := range t.inventory {
		if slices.ContainsFunc(sources, func(source towerSource) bool { return source.Inventory.is(item.Key) }) {
			t.notes.add(inventoryLabel+item.Name, "Tower filled this inventory from another system. The import has the hosts as they were. To keep it up to date, choose “Fill from another system…” on its page.")
		}
		t.convertInventory(item)
	}
	for _, item := range assets[towerJob](t, fields, "job_templates") {
		if err := t.convertJob(item); err != nil {
			t.left.add(jobLabel+item.Name, err.Error())
		}
	}
	for _, item := range assets[key](t, fields, "workflow_job_templates") {
		t.left.add("Workflow "+item.Name, "Workflows can't be imported yet. Create a rollout from the saved jobs instead.")
	}
	return t
}

// outcome returns what was left out, and the notes about the rest.
func (t *tower) outcome() ([]Note, []Note) {
	left := map[string]bool{}
	for _, note := range t.left {
		for _, name := range note.Names {
			left[name] = true
		}
	}
	slices.SortStableFunc(t.notes, func(a, b Note) int { return strings.Compare(a.Text, b.Text) })
	return t.left, t.notes.without(left)
}

// variables reads the texts that Tower keeps variables in, as YAML or JSON.
func (t *tower) variables(name string, value any) (map[string]any, error) {
	var read any
	switch value := value.(type) {
	case nil:
		return map[string]any{}, nil
	case string:
		if err := yaml.Unmarshal([]byte(value), &read); err != nil {
			return nil, problem("Its variables are neither YAML nor JSON.")
		}
	default:
		read = value
	}
	if read == nil {
		return map[string]any{}, nil
	}
	// Numbers become the same as in files of Agartha.
	encoded, err := json.Marshal(read)
	var variables map[string]any
	if err != nil || json.Unmarshal(encoded, &variables) != nil || bytes.Contains(encoded, []byte(`\u0000`)) {
		return nil, problem("Its variables can't be stored in Agartha.")
	}
	for key, value := range variables {
		text, _ := json.Marshal(value)
		if bytes.Contains(text, []byte(encrypted)) {
			delete(variables, key)
			t.notes.add(name, "Left out the variable "+key+", because Tower doesn't export its secret value. Put it in a credential.")
		}
	}
	return variables, nil
}

func (t *tower) convertInventory(item towerInventory) {
	if item.Kind != "" {
		t.left.add(inventoryLabel+item.Name, "Tower's smart and constructed inventories can't be imported. Create a device list with “Chosen from other lists” instead.")
		return
	}
	list, warnings, err := t.devices(item)
	if err != nil {
		t.left.add(inventoryLabel+item.Name, sentence(err))
		return
	}
	for _, warning := range warnings {
		t.notes.add(inventoryLabel+item.Name, warning)
	}
	if files := devices.KeyFiles(list); len(files) > 0 {
		t.notes.add(inventoryLabel+item.Name, "It names files with SSH keys, which have to be on the runner. You can use an SSH key from Credentials instead.")
	}
	t.file.Inventories = append(t.file.Inventories, Inventory{
		Name: item.Name, Description: item.Description, Tgt: t.runner, TgtType: model.TargetDevices, Devices: &list,
	})
}

// devices writes an inventory as "ansible-inventory --list" does, and reads that as any other one.
func (t *tower) devices(item towerInventory) (model.DeviceList, []string, error) {
	type group struct {
		Hosts    []string       `json:"hosts"`
		Children []string       `json:"children"`
		Vars     map[string]any `json:"vars"`
	}
	none := model.DeviceList{}
	all, err := t.variables(inventoryLabel+item.Name, item.Variables)
	if err != nil {
		return none, nil, err
	}
	hosts, off := map[string]any{}, map[string]bool{}
	names := []string{}
	groups := map[string]*group{}
	for _, entry := range item.Related.Groups {
		variables, err := t.variables(inventoryLabel+item.Name, entry.Variables)
		if err != nil {
			return none, nil, err
		}
		groups[entry.Name] = &group{Vars: variables}
	}
	for _, host := range item.Related.Hosts {
		if host.Enabled != nil && !*host.Enabled {
			off[host.Name] = true
			t.notes.add(inventoryLabel+item.Name, "Left out hosts that are turned off in Tower.")
			continue
		}
		if hosts[host.Name], err = t.variables(inventoryLabel+item.Name, host.Variables); err != nil {
			return none, nil, err
		}
		names = append(names, host.Name)
		for _, member := range host.Related.Groups {
			if found := groups[member.Name]; found != nil {
				found.Hosts = append(found.Hosts, host.Name)
			}
		}
	}
	for _, entry := range item.Related.Groups {
		found := groups[entry.Name]
		for _, host := range entry.Related.Hosts {
			if _, known := hosts[host.Name]; known && !slices.Contains(found.Hosts, host.Name) {
				found.Hosts = append(found.Hosts, host.Name)
			}
		}
		for _, child := range entry.Related.Children {
			found.Children = append(found.Children, child.Name)
		}
	}
	if len(hosts) == 0 {
		return none, nil, errors.New("it has no hosts that are turned on")
	}
	listed := map[string]any{"_meta": map[string]any{"hostvars": hosts}}
	for name, found := range groups {
		if name == "_meta" || name == "all" || name == "ungrouped" {
			return none, nil, fmt.Errorf("it has a group called %s, which Ansible has itself", name)
		}
		listed[name] = found
	}
	listed["all"] = &group{Hosts: names, Vars: all}
	encoded, err := json.Marshal(listed)
	if err != nil {
		return none, nil, err
	}
	return devices.Parse(string(encoded))
}

func (t *tower) convertJob(item towerJob) error {
	switch {
	case item.JobType == "scan":
		return problem("Scan jobs don't exist in Agartha.")
	case item.Inventory == nil:
		return problem("Tower asks for its inventory when it starts. In Agartha, create a saved job for each inventory.")
	}
	if !slices.ContainsFunc(t.inventory, func(found towerInventory) bool { return item.Inventory.is(found.Key) }) {
		return problemf("The export doesn't have its inventory %s.", item.Inventory.Name)
	}
	if slices.ContainsFunc(t.inventory, func(found towerInventory) bool {
		return found.Name == item.Inventory.Name && !item.Inventory.is(found.Key)
	}) {
		return problemf("Several organizations have an inventory called %s. Rename them in Tower and export again.", item.Inventory.Name)
	}
	playbook, err := t.playbook(item)
	if err != nil {
		return err
	}
	variables, err := t.variables(jobLabel+item.Name, item.Variables)
	if err != nil {
		return err
	}
	for name := range variables {
		if looksSecret.MatchString(name) {
			t.notes.add(jobLabel+item.Name, "The variable "+name+" looks like a secret, and everyone who can use the job can read it. Move it into a credential.")
		}
	}
	if item.Become {
		if _, set := variables["ansible_become"]; !set {
			variables["ansible_become"] = true
			t.notes.add(jobLabel+item.Name, "Privilege escalation is now the variable ansible_become. It also wins over tasks that turn it off.")
		}
	}
	job := Job{Name: item.Name, Description: item.Description, Playbook: &Run{
		Playbook: playbook, Place: model.OnRunner, Tgt: item.Inventory.Name, TgtType: model.TargetInventory, Variables: variables,
		Tags: strings.ReplaceAll(item.Tags, " ", ""), SkipTags: strings.ReplaceAll(item.SkipTags, " ", ""), Limit: strings.TrimSpace(item.Limit),
		Check: item.JobType == "check", Diff: item.Diff, Forks: min(item.Forks, maxForks), Verbosity: min(item.Verbosity, maxDetail),
	}}
	for _, credential := range item.Related.Credentials {
		job.Playbook.Credentials = append(job.Playbook.Credentials, credential.Name)
	}
	if item.Survey {
		job.Survey = t.survey(item)
	}
	t.file.Jobs = append(t.file.Jobs, job)
	t.explain(item)
	return nil
}

var looksSecret = regexp.MustCompile(`(?i)(passw|passphrase|secret|token|api_?key|private_?key)`)

// explain notes what works differently from Tower.
func (t *tower) explain(item towerJob) {
	for text, applies := range map[string]bool{
		"Tower runs it on a schedule. Add that under Schedules, and turn the one in Tower off first.":                                                                                                        len(item.Related.Schedules) > 0,
		"Tower starts it with a webhook. Set that up under Schedules.":                                                                                                                                       item.Webhook != "",
		"Tower sends notifications for it. Saved jobs and schedules have that under Notify.":                                                                                                                 len(item.Related.OnError)+len(item.Related.OnSuccess)+len(item.Related.OnStart) > 0,
		"Tower asks for extra variables when it starts. Add the ones that people use to its survey.":                                                                                                         item.AskVariables,
		"It had a time limit in Tower. In Agartha, schedules and rollouts have one.":                                                                                                                         item.Timeout > 0,
		"Tower splits it into slices. In Agartha, it runs as one.":                                                                                                                                           item.Slices > 1,
		"Tower starts it at a certain task, or runs handlers even after failures. Agartha has neither.":                                                                                                      item.StartAt != "" || item.Handlers,
		"It had an execution environment in Tower. The runner needs the same version of Ansible, the collections and the Python packages. If it has several versions, choose one under Ansible environment.": item.Environment != nil,
		fmt.Sprintf("It used more than %d forks, which is the most in Agartha.", maxForks):                                                                                                                   item.Forks > maxForks,
	} {
		if applies {
			t.notes.add(jobLabel+item.Name, text)
		}
	}
}

// playbook finds the playbook here that follows the same file in Git.
func (t *tower) playbook(item towerJob) (string, error) {
	i := slices.IndexFunc(t.projects, func(project towerProject) bool { return project.Key.is(item.Project) })
	if i < 0 {
		return "", problem("The export doesn't have its project.")
	}
	project := t.projects[i]
	if project.Kind != "git" {
		return "", problemf("Its project %s isn't in Git, so Agartha can't find the playbook.", project.Name)
	}
	branch := project.Branch
	if item.Branch != "" {
		branch = item.Branch
	}
	var other *followed
	for n := range t.followed {
		found := &t.followed[n]
		if repository(found.URL) != repository(project.URL) || found.Entry != path.Clean(item.Playbook) {
			continue
		}
		if found.Ref == branch {
			return t.use(*found)
		}
		// One of them doesn't tell which branch it is.
		if other == nil && (found.Ref == "" || branch == "") {
			other = found
		}
	}
	if other != nil {
		name, err := t.use(*other)
		if err == nil {
			t.notes.add(jobLabel+item.Name, fmt.Sprintf("Its playbook follows %s of the repository here, and %s in Tower. Check that this is the same.", branchName(other.Ref), branchName(branch)))
		}
		return name, err
	}
	return "", problemf("No playbook here follows %s in %s, %s. Create one with “Follow a Git repository…”.", item.Playbook, repository(project.URL), branchName(branch))
}

func (t *tower) use(found followed) (string, error) {
	if id, known := t.playbooks[found.Name]; known && id != found.ID {
		return "", problemf("It needs one of two playbooks that are both called %s. Rename one.", found.Name)
	}
	t.playbooks[found.Name] = found.ID
	return found.Name, nil
}

func branchName(ref string) string {
	if ref == "" {
		return "the default branch"
	}
	return "the branch " + ref
}

var shortSSH = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):([^/].*)$`)

// repository returns the host and the path of a repository, which are the same for HTTPS and SSH. It
// leaves out users and passwords.
func repository(address string) string {
	host, folder := "", ""
	if parsed, err := url.Parse(address); err == nil && parsed.Host != "" {
		host, folder = parsed.Hostname(), parsed.Path
	} else if match := shortSSH.FindStringSubmatch(address); match != nil {
		host, folder = match[1], match[2]
	} else {
		return "an address that can't be read"
	}
	return strings.ToLower(host) + "/" + strings.TrimSuffix(strings.Trim(folder, "/"), ".git")
}

func (t *tower) survey(item towerJob) []Question {
	kinds := map[string]string{
		"text": model.SurveyText, "textarea": model.SurveyTextarea, "integer": model.SurveyInteger, "float": model.SurveyFloat,
		"multiplechoice": model.SurveyChoice, "multiselect": model.SurveyMultichoice,
	}
	questions := []Question{}
	for _, asked := range item.Related.Survey.Spec {
		if asked.Type == "password" {
			t.notes.add(jobLabel+item.Name, "Its survey asks for the secret "+asked.Variable+", which Agartha's surveys don't do. Put it in a credential.")
			continue
		}
		question := Question{
			Variable: asked.Variable, Label: asked.Label, Help: asked.Help, Type: kinds[asked.Type], Required: asked.Required, Min: asked.Min, Max: asked.Max,
		}
		if question.Type == model.SurveyChoice || question.Type == model.SurveyMultichoice {
			question.Min, question.Max = nil, nil
			for _, choice := range lines(asked.Choices) {
				if !slices.Contains(question.Choices, choice) {
					question.Choices = append(question.Choices, choice)
				}
			}
		}
		question.Default = towerDefault(question.Type, asked.Default)
		if question.Default != nil {
			with := survey.Validate([]model.SurveyQuestion{model.SurveyQuestion(question)})
			plain := question
			plain.Default = nil
			if with != "" && survey.Validate([]model.SurveyQuestion{model.SurveyQuestion(plain)}) == "" {
				question = plain
				t.notes.add(jobLabel+item.Name, "Left out the default of "+asked.Variable+" in its survey, because it doesn't fit the question.")
			}
		}
		questions = append(questions, question)
	}
	return questions
}

// lines reads a list, which Tower also writes as a text with a line for each item.
func lines(value any) []string {
	found := []string{}
	switch value := value.(type) {
	case string:
		for line := range strings.Lines(value) {
			if line = strings.TrimRight(line, "\r\n"); line != "" {
				found = append(found, line)
			}
		}
	case []any:
		for _, item := range value {
			if text := fmt.Sprint(item); text != "" {
				found = append(found, text)
			}
		}
	}
	return found
}

func towerDefault(kind string, value any) any {
	if value == nil || value == "" {
		return nil
	}
	switch kind {
	case model.SurveyInteger, model.SurveyFloat:
		if text, ok := value.(string); ok {
			if number, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) {
				return number
			}
		}
		return value
	case model.SurveyMultichoice:
		chosen := []any{}
		for _, line := range lines(value) {
			chosen = append(chosen, line)
		}
		if len(chosen) == 0 {
			return nil
		}
		return chosen
	}
	if _, ok := value.(string); !ok {
		return fmt.Sprint(value)
	}
	return value
}
