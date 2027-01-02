package transfer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

const site = "- hosts: all\n  tasks:\n    - ansible.builtin.ping:\n"

func TestEncodeIsReadable(t *testing.T) {
	text, err := encode(File{Agartha: format, Playbooks: []Playbook{{Name: "Site", Version: 2, Content: site}}, Jobs: []Job{{
		Name: "Update", Playbook: &Run{Playbook: "Site", Version: 2, Place: "minions", Tgt: "Web servers", TgtType: "inventory"},
	}}})
	require.NoError(t, err)
	require.Equal(t, `agartha: 1
playbooks:
  - name: Site
    version: 2
    content: |
      - hosts: all
        tasks:
          - ansible.builtin.ping:
jobs:
  - name: Update
    playbook:
      playbook: Site
      version: 2
      place: minions
      tgt: Web servers
      tgtType: inventory
`, string(text))
}

func TestEncodeKeepsEveryText(t *testing.T) {
	for _, text := range []string{
		"yes", "1.0", "007", "null", "~", "2026-01-01", "0x1F", "*", "web*", "{{ a }}", "a: b", "# x", "- a", "\n\nx", "  x\ny", "x\n\n\n", "x \ny\t\n",
		"a\r\nb\r\n", "\t", " ", "é\u2028😀", "'\"\\", "<<", "!!binary x", "%a", "@b", "`c", "\u0085x", "\ufeffx", "\u007f", "\u2029", strings.Repeat("long ", 100) + "\nx",
	} {
		file := File{Agartha: format, Jobs: []Job{{
			Name: "x" + text, Description: text,
			Command: &Command{Client: "local", Fun: "f", Args: []any{text, 1.0, 1e6, 1.5, 12345678901.0, true, nil}, Kwargs: map[string]any{text: map[string]any{"b": []any{text}}}},
		}}}
		encoded, err := encode(file)
		require.NoError(t, err, "%q", text)
		read, err := decode(string(encoded))
		require.NoError(t, err, "%q", text)
		require.True(t, same(file, read), "%q", text)
	}
}

func TestDecodeExplainsMistakes(t *testing.T) {
	for text, message := range map[string]string{
		"":                              "empty",
		"a: [":                          "not valid YAML",
		"- a":                           "not an export",
		"job_templates: []":             "unknown field",
		"name: x":                       "not an export",
		"agartha: 2":                    "format 2",
		"agartha: 1\n---\na: b":         "more than one",
		"agartha: 1\njob: []":           "unknown field \"job\"",
		"agartha: 1\njobs: [{name: 5}]": "name can't be a number",
		"agartha: 1\njobs: [{name: a, steps: [{wait: .nan}]}]": "values that Agartha can't store",
		"agartha: 1\njobs: [{name: \"a\\0\"}]":                 "null characters",
		"agartha: 1\njobs: [{name: a, shared: 1}]":             "unknown field \"shared\"",
	} {
		_, err := decode(text)
		require.ErrorContains(t, err, message, text)
	}
}

func TestProjectsSurvive(t *testing.T) {
	files := []playbooks.File{
		{Path: "files/logo.png", Base64: []byte{0x89, 'P', 0, 0xff}},
		{Path: "files/run.sh", Content: "#!/bin/sh\necho\n", Executable: true},
		{Path: "site.yml", Content: site},
	}
	archive, err := playbooks.Pack(files)
	require.NoError(t, err)
	unpacked, err := playbooks.Unpack(archive)
	require.NoError(t, err)
	require.Equal(t, files, unpacked)
	for name, bad := range map[string][]playbooks.File{
		"twice":           {files[2], files[2]},
		"can't be used":   {{Path: "../x"}},
		"content and bas": {{Path: "x", Content: "a", Base64: []byte("b")}},
	} {
		_, err := playbooks.Pack(bad)
		require.ErrorContains(t, err, name)
	}
}

// The fields of the file must follow those that are stored.
func TestJobOfKeepsEverything(t *testing.T) {
	stored := model.JobTemplate{
		Name: "Roll", Notify: "failure", Channels: []string{"ops"}, Overlap: "queue", Steps: []model.RolloutStep{
			{JobID: 7, TgtType: "glob", TimeLimit: 5},
			{JobID: 7, TimeLimit: 5, After: []model.StepAfter{}},
			{JobID: 7, TimeLimit: 5, After: []model.StepAfter{{Step: 1, When: "failure"}}, Any: true},
			{JobID: 8, Tgt: "3", TgtType: model.TargetInventory, Answers: map[string]any{"a": 1.0}, Wait: 2, Approval: true, ApprovalByOther: true, ApprovalTimeout: 30, TimeLimit: 9},
		},
	}
	shown, err := jobOf(stored, fakeNames{})
	require.NoError(t, err)
	require.Equal(t, []Step{
		{Job: "job", TimeLimit: 5},
		{Job: "job", TimeLimit: 5, After: &[]model.StepAfter{}},
		{Job: "job", TimeLimit: 5, After: &[]model.StepAfter{{Step: 1, When: "failure"}}, Any: true},
		{Job: "job", Tgt: "inventory", TgtType: "inventory", Answers: map[string]any{"a": 1.0}, Wait: 2, Approval: true, ApprovalByOther: true, ApprovalTimeout: 30, TimeLimit: 9},
	}, shown.Steps)
	// An empty list differs from a missing one, also in the file.
	text, err := encode(File{Agartha: format, Jobs: []Job{shown}})
	require.NoError(t, err)
	read, err := decode(string(text))
	require.NoError(t, err)
	require.Equal(t, shown.Steps, read.Jobs[0].Steps)
	require.Equal(t, "failure", read.Jobs[0].Notify)
	require.Equal(t, []string{"ops"}, read.Jobs[0].Channels)
	require.Equal(t, "queue", read.Jobs[0].Overlap)

	// Older versions of Agartha can read jobs with the defaults.
	shown, err = jobOf(model.JobTemplate{Notify: "never", Channels: []string{"ops"}, Overlap: "allow"}, fakeNames{})
	require.NoError(t, err)
	require.Empty(t, shown.Notify)
	require.Empty(t, shown.Channels)
	require.Empty(t, shown.Overlap)
	text, err = json.Marshal(inventoryOf(model.Inventory{Name: "Pis"}))
	require.NoError(t, err)
	require.NotContains(t, string(text), "max_runs")
	require.Equal(t, 2, inventoryOf(model.Inventory{MaxRuns: 2}).MaxRuns)

	shown, err = jobOf(model.JobTemplate{Playbook: &model.PlaybookJob{
		PlaybookID: 1, Version: 4, Place: "master", Tgt: "*", TgtType: "glob", Groups: []string{"g"}, Variables: map[string]any{"v": 1.0},
		Tags: "t", SkipTags: "s", Check: true, Diff: true, Forks: 3, Verbosity: 2, Environment: "2.16", Credentials: []uint{9},
	}}, fakeNames{})
	require.NoError(t, err)
	require.Equal(t, &Run{
		Playbook: "playbook", Version: 4, Place: "master", Tgt: "*", TgtType: "glob", Groups: []string{"g"}, Variables: map[string]any{"v": 1.0},
		Tags: "t", SkipTags: "s", Check: true, Diff: true, Forks: 3, Verbosity: 2, Environment: "2.16", Credentials: []string{"credential"},
	}, shown.Playbook)
}

type fakeNames struct{}

func (fakeNames) job(uint) (string, error)       { return "job", nil }
func (fakeNames) inventory(uint) (string, error) { return "inventory", nil }
func (fakeNames) playbook(_ uint, version int) (string, int, error) {
	return "playbook", version, nil
}
func (fakeNames) credential(uint) (string, error) { return "credential", nil }

func TestImportKeepsApprovals(t *testing.T) {
	i := &importer{jobs: map[string]uint{"Ping": 5}}
	for text, step := range map[string]model.RolloutStep{
		"approval: true": {Approval: true},
		"approval: true, approval_by_other: true": {Approval: true, ApprovalByOther: true},
	} {
		file, err := decode("agartha: 1\njobs: [{name: Roll, steps: [{job: Ping, time_limit: 5}, {job: Ping, time_limit: 5, " + text + "}]}]")
		require.NoError(t, err)
		input, err := i.input(file.Jobs[0])
		require.NoError(t, err)
		step.JobID, step.TimeLimit = 5, 5
		require.Equal(t, step, input.Steps[1], text)
		require.Empty(t, input.Validate())
	}
}
