// Package transfer moves saved jobs, playbooks and inventories between installations as YAML files.
package transfer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gopkg.in/yaml.v3"
)

// format is the version of the file format.
const format = 1

// File is what an export holds. Things refer to each other by name, because every installation has
// its own IDs. It never holds secrets, and it doesn't tell who may use what.
type File struct {
	Agartha     int         `json:"agartha" example:"1"`
	Inventories []Inventory `json:"inventories,omitempty"`
	Playbooks   []Playbook  `json:"playbooks,omitempty"`
	Jobs        []Job       `json:"jobs,omitempty"`
}

// Inventory is a named target.
type Inventory struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Tgt         string `json:"tgt"`
	TgtType     string `json:"tgtType"`
	// Devices are set for the target type devices. The target is then the runner.
	Devices *model.DeviceList `json:"devices,omitempty"`
	// Ansible holds the variables and groups of minions.
	Ansible *model.InventoryAnsible `json:"ansible,omitempty"`
	// Smart chooses the devices from other device lists, which it names.
	Smart *SmartFilter `json:"smart,omitempty"`
	// MaxRuns limits how many playbooks the runner works on at once. Without it, there is no limit.
	MaxRuns int `json:"max_runs,omitempty"`
}

// SmartFilter is the filter of a smart device list, with the names of the lists to look in.
type SmartFilter struct {
	Sources   []string          `json:"sources,omitempty"`
	Names     []string          `json:"names,omitempty"`
	Groups    []string          `json:"groups,omitempty"`
	Variables []model.Condition `json:"variables,omitempty"`
	Facts     []model.Condition `json:"facts,omitempty"`
}

// Playbook is one version of a playbook: either a single file, or a project with an entry. A file can
// hold several versions, each with its number. The highest is the latest.
type Playbook struct {
	Name        string           `json:"name"`
	Version     int              `json:"version,omitempty"`
	Description string           `json:"description,omitempty"`
	Content     string           `json:"content,omitempty"`
	Entry       string           `json:"entry,omitempty"`
	Files       []playbooks.File `json:"files,omitempty"`
}

// Job is a saved job: a command, a playbook run or a rollout.
type Job struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Command     *Command   `json:"command,omitempty"`
	Playbook    *Run       `json:"playbook,omitempty"`
	Steps       []Step     `json:"steps,omitempty"`
	Survey      []Question `json:"survey,omitempty"`
	// Notify is failure or always. Without it, the job tells nobody. The channels are those of the
	// configuration, by name, and @me.
	Notify   string   `json:"notify,omitempty"`
	Channels []string `json:"channels,omitempty"`
	// Overlap is refuse or queue. Without it, runs of the job may overlap.
	Overlap string `json:"overlap,omitempty"`
}

// Command is a model.JobCommand without its empty fields. An inventory is given by name.
type Command struct {
	Client  string         `json:"client"`
	Async   bool           `json:"async,omitempty"`
	Batch   string         `json:"batch,omitempty"`
	Timeout string         `json:"timeout,omitempty"`
	Tgt     string         `json:"tgt,omitempty"`
	TgtType string         `json:"tgtType,omitempty"`
	Fun     string         `json:"fun"`
	Args    []any          `json:"args,omitempty"`
	Kwargs  map[string]any `json:"kwargs,omitempty"`
}

// Run is a model.PlaybookJob that names the playbook, the inventory and the credentials.
type Run struct {
	Playbook string `json:"playbook"`
	// Version is the number that the version has in the file. Without it, the job follows the latest.
	Version     int            `json:"version,omitempty"`
	Place       string         `json:"place"`
	Tgt         string         `json:"tgt"`
	TgtType     string         `json:"tgtType"`
	Groups      []string       `json:"groups,omitempty"`
	Variables   map[string]any `json:"variables,omitempty"`
	Tags        string         `json:"tags,omitempty"`
	SkipTags    string         `json:"skipTags,omitempty"`
	Limit       string         `json:"limit,omitempty"`
	Check       bool           `json:"check,omitempty"`
	Diff        bool           `json:"diff,omitempty"`
	Forks       int            `json:"forks,omitempty"`
	Verbosity   int            `json:"verbosity,omitempty"`
	Environment string         `json:"environment,omitempty"`
	// RestartSilent and SSHFallback are for minions that don't answer.
	RestartSilent bool     `json:"restartSilent,omitempty"`
	SSHFallback   bool     `json:"sshFallback,omitempty"`
	Credentials   []string `json:"credentials,omitempty"`
}

// Step is a model.RolloutStep that names the job and the inventory.
type Step struct {
	Job     string         `json:"job"`
	Answers map[string]any `json:"answers,omitempty"`
	Tgt     string         `json:"tgt,omitempty"`
	TgtType string         `json:"tgtType,omitempty"`
	// After is missing if the step before has to succeed. An empty list starts with the rollout.
	After    *[]model.StepAfter `json:"after,omitempty"`
	Any      bool               `json:"any,omitempty"`
	Wait     int                `json:"wait,omitempty"`
	Approval bool               `json:"approval,omitempty"`
	// ApprovalByOther keeps whoever started the rollout from approving the step.
	ApprovalByOther bool `json:"approval_by_other,omitempty"`
	TimeLimit       int  `json:"time_limit"`
	// ApprovalTimeout is in minutes; 0 is 7 days.
	ApprovalTimeout int `json:"approval_timeout,omitempty"`
}

// Question is a model.SurveyQuestion without its empty fields.
type Question struct {
	Variable string   `json:"variable"`
	Label    string   `json:"label,omitempty"`
	Help     string   `json:"help,omitempty"`
	Type     string   `json:"type"`
	Required bool     `json:"required,omitempty"`
	Default  any      `json:"default,omitempty"`
	Choices  []string `json:"choices,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
}

// escapes are for characters that JSON texts can hold as they are, but that YAML takes for ends of
// lines or doesn't allow.
var escapes = strings.NewReplacer("\u0085", `\u0085`, "\u2028", `\u2028`, "\u2029", `\u2029`, "\uFEFF", `\uFEFF`, "\u007f", `\u007f`)

// encode writes a file as YAML, with the fields in the order of the structures above.
func encode(file File) ([]byte, error) {
	var plain bytes.Buffer
	encoder := json.NewEncoder(&plain)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(file); err != nil {
		return nil, err
	}
	// JSON is YAML too, so this keeps the order. Without the styles, it becomes easy to read.
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(escapes.Replace(plain.String())), &node); err != nil {
		return nil, err
	}
	for _, quoted := range []bool{false, true} {
		restyle(&node, quoted)
		var text bytes.Buffer
		writer := yaml.NewEncoder(&text)
		writer.SetIndent(2)
		if err := writer.Encode(&node); err != nil {
			return nil, err
		}
		// Some texts don't survive as blocks, such as those that start with empty lines.
		if read, err := decode(text.String()); err == nil && same(read, file) {
			return text.Bytes(), nil
		}
	}
	return nil, errors.New("the export can't be written as YAML")
}

func restyle(node *yaml.Node, quoted bool) {
	node.Style = 0
	if quoted && node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		node.Style = yaml.DoubleQuotedStyle
	}
	for _, child := range node.Content {
		restyle(child, quoted)
	}
}

// decode reads a file of Agartha. Its errors are for the user.
func decode(text string) (File, error) {
	fields, err := read(text)
	if err != nil {
		return File{}, err
	}
	return fileOf(fields)
}

// read returns the fields of a file, either of Agartha or of Tower. Its errors are for the user.
func read(text string) (map[string]any, error) {
	var content any
	reader := yaml.NewDecoder(strings.NewReader(text))
	if err := reader.Decode(&content); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the file is empty")
		}
		return nil, fmt.Errorf("the file is not valid YAML: %w", err)
	}
	if err := reader.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file holds more than one YAML document")
	}
	fields, ok := content.(map[string]any)
	if _, known := fields["agartha"]; !ok || (!known && !isTower(fields)) {
		return nil, errors.New("this is not an export of Agartha, Tower or AWX")
	}
	return fields, nil
}

func fileOf(fields map[string]any) (File, error) {
	var file File
	encoded, err := json.Marshal(fields)
	if err != nil {
		return file, errors.New("the file holds values that Agartha can't store")
	}
	if bytes.Contains(encoded, []byte(`\u0000`)) {
		return file, errors.New("the file holds null characters, which the database can't store")
	}
	strict := json.NewDecoder(bytes.NewReader(encoded))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&file); err != nil {
		if mismatch, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
			return file, fmt.Errorf("%s can't be a %s", mismatch.Field, mismatch.Value)
		}
		return file, errors.New(strings.TrimPrefix(err.Error(), "json: "))
	}
	if file.Agartha != format {
		return file, fmt.Errorf("the file has format %d, and this version of Agartha reads format %d", file.Agartha, format)
	}
	return file, nil
}

// same compares things as a file holds them.
func same(a, b any) bool {
	first, errFirst := json.Marshal(a)
	second, errSecond := json.Marshal(b)
	return errFirst == nil && errSecond == nil && bytes.Equal(first, second)
}
