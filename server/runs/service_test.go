package runs

import (
	"encoding/json"
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/model/custom"
	"github.com/stretchr/testify/require"
)

func TestNext(t *testing.T) {
	after := time.Date(2026, time.March, 28, 12, 0, 0, 0, time.UTC)
	// Clocks in Berlin change during the night.
	next, err := Next("30 3 * * *", "Europe/Berlin", after)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, time.March, 29, 1, 30, 0, 0, time.UTC), next.UTC())
	for _, expression := range []string{"", "* * * *", "@every 1s", "TZ=UTC * * * * *", "0 0 30 2 *", "61 * * * *"} {
		_, err := Next(expression, "UTC", after)
		require.Error(t, err, expression)
	}
	for _, zone := range []string{"", "Local", "Mars/Base"} {
		_, err := Next("* * * * *", zone, after)
		require.Error(t, err, zone)
	}
}

func decoded(t *testing.T, text string) any {
	var value any
	require.NoError(t, json.Unmarshal([]byte(text), &value))
	return value
}

func TestJudge(t *testing.T) {
	got, err := judge([]any{
		decoded(t, `{"a":{"pkg_|-x":{"result":true}}}`),
		decoded(t, `{"b":{"pkg_|-x":{"result":true},"pkg_|-y":{"result":false}},"c":false}`),
		decoded(t, `{"d":{"retcode":2},"e":"text"}`),
	}, false)
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b", "c", "d", "e"}, got.minions)
	failed := []string{}
	for _, problem := range got.problems {
		failed = append(failed, problem.Minion)
	}
	require.Equal(t, []string{"b", "c", "d"}, failed)
	_, err = judge([]any{map[string]any{}}, false)
	require.ErrorIs(t, err, errNoMatch)

	// As Salt 3008 answers.
	got, err = judge([]any{decoded(t, `{
		"works":{"return":"Debian","retcode":0},
		"fails":{"return":{"test_|-a_|-a_|-nop":{"result":false}},"retcode":2},
		"is down":{"_error":"Failed","return":"refused","retcode":255},
		"can't render":["Rendering SLS failed"],
		"says nothing":"Target did not return any data"
	}`)}, true)
	require.NoError(t, err)
	failed = []string{}
	for _, problem := range got.problems {
		failed = append(failed, problem.Minion)
	}
	require.Equal(t, []string{"can't render", "fails", "is down", "says nothing"}, failed)
}

func TestRunnerSucceeded(t *testing.T) {
	for text, expected := range map[string]bool{
		`{"fun":"runner.salt.cmd","success":true,"return":{"retcode":0}}`: true,
		`{"fun":"runner.salt.cmd","success":true,"return":{"retcode":2}}`: false,
		`{"fun":"runner.jobs.active","success":true,"return":{}}`:         true,
		`{"fun":"runner.x","success":false,"return":"Exception"}`:         false,
	} {
		require.Equal(t, expected, runnerSucceeded(result{Success: true, Return: custom.JSON{Data: decoded(t, text)}}), text)
	}
	require.False(t, runnerSucceeded(result{}))
}

func TestDescribe(t *testing.T) {
	schedule := uint(4)
	run := model.JobRun{Name: "Patch", ScheduleID: &schedule, State: model.RunFailed, JID: "7", Problems: []model.RunProblem{{Minion: "web1", Message: "password=x"}}}
	message := describe(run)
	require.Equal(t, "Patch failed", message.Title)
	require.Equal(t, "/job/7", message.Path)
	// Output can hold secrets.
	require.Equal(t, []string{"Minions with problems (1): web1"}, message.Lines)
	waiting := time.Now()
	message = describe(model.JobRun{ID: 9, Name: "Patch", ScheduleID: &schedule, State: model.RunRunning, WaitingSince: &waiting, Steps: []model.RunStep{{}, {Approval: true}}})
	require.Equal(t, "approval", message.Event)
	require.Equal(t, "Patch waits for your approval", message.Title)
	require.Equal(t, "/rollout/9", message.Path)

	message = describe(model.JobRun{Name: "Patch", ScheduleID: &schedule, State: model.RunRunning, WaitingSince: &waiting, Asked: []model.Asked{{Step: 0, At: waiting}}, Steps: []model.RunStep{{Approval: true, ApprovalByOther: true}}})
	require.Equal(t, "approval", message.Event)
	require.Equal(t, "Patch waits for someone else's approval", message.Title)
	require.Contains(t, message.Lines[0], "other than the owner of the schedule")

	message = describe(model.JobRun{Name: "Patch", State: model.RunRunning, WaitingSince: &waiting, Asked: []model.Asked{{Step: 0, At: waiting}}, Steps: []model.RunStep{{Approval: true, ApprovalByOther: true}}})
	require.Equal(t, "Patch waits for someone else's approval", message.Title)
	require.Contains(t, message.Lines[0], "other than whoever started it")

	message = describe(model.JobRun{Name: "Patch", ScheduleID: &schedule, State: model.RunMissed, Message: "Late."})
	require.Equal(t, "Patch didn't run", message.Title)
	require.Equal(t, "/schedules?schedule=4", message.Path)
}

func TestValidatePlaybook(t *testing.T) {
	valid := model.PlaybookJob{PlaybookID: 1, Place: model.OnMinions, Tgt: "*", TgtType: "glob", Tags: "a,b-c", Groups: []string{"web"}}
	require.Empty(t, ValidatePlaybook(valid))
	for name, change := range map[string]func(*model.PlaybookJob){
		"option as tag":          func(job *model.PlaybookJob) { job.Tags = "-e" },
		"command in tag":         func(job *model.PlaybookJob) { job.SkipTags = "a;id" },
		"line in tag":            func(job *model.PlaybookJob) { job.Tags = "a\nb" },
		"path in group":          func(job *model.PlaybookJob) { job.Groups = []string{"../x"} },
		"unknown target":         func(job *model.PlaybookJob) { job.TgtType = "x" },
		"missing target":         func(job *model.PlaybookJob) { job.Tgt = " " },
		"unknown place":          func(job *model.PlaybookJob) { job.Place = "" },
		"missing playbook":       func(job *model.PlaybookJob) { job.PlaybookID = 0 },
		"forks on minions":       func(job *model.PlaybookJob) { job.Forks = 5 },
		"details of minion":      func(job *model.PlaybookJob) { job.Verbosity = 1 },
		"devices given":          func(job *model.PlaybookJob) { job.Devices = &model.DeviceTarget{} },
		"limit on minions":       func(job *model.PlaybookJob) { job.Limit = "a" },
		"environment on minions": func(job *model.PlaybookJob) { job.Environment = "2.16" },
		"runner on target":       func(job *model.PlaybookJob) { job.Place, job.Groups = model.OnRunner, nil },
		"too many forks":         func(job *model.PlaybookJob) { job.Place, job.Forks = model.OnMaster, 101 },
		"too many details":       func(job *model.PlaybookJob) { job.Place, job.Verbosity = model.OnMaster, 5 },
		"too many to write":      func(job *model.PlaybookJob) { job.Groups = make([]string, 300) },
	} {
		job := valid
		change(&job)
		require.NotEmpty(t, ValidatePlaybook(job), name)
	}
	valid.Place, valid.Forks, valid.Verbosity, valid.Diff = model.OnMaster, 100, 4, true
	require.Empty(t, ValidatePlaybook(valid))
	valid.Place, valid.Tgt, valid.TgtType, valid.Limit = model.OnRunner, "3", model.TargetInventory, "pis:!pi-1"
	require.NotEmpty(t, ValidatePlaybook(valid), "groups")
	valid.Groups = nil
	require.Empty(t, ValidatePlaybook(valid))
	for _, limit := range []string{"@/etc/passwd", "a b", "~a"} {
		valid.Limit = limit
		require.NotEmpty(t, ValidatePlaybook(valid), limit)
	}
}
