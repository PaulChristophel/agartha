package runs

import (
	"strings"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/gitreport"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestMarkOf(t *testing.T) {
	minions, now := []string{"web1", "web2", "web3"}, time.Now()
	problems := []model.RunProblem{{Minion: "web1", Message: "secret"}, {Minion: "web1", Message: "again"}, {Minion: "elsewhere"}}
	for _, test := range []struct {
		run   model.JobRun
		state string
		text  string
	}{
		{model.JobRun{State: model.RunQueued}, gitreport.Pending, "Waits to start"},
		{model.JobRun{State: model.RunQueued, Frozen: true}, gitreport.Pending, "Waits for the end of a change freeze"},
		{model.JobRun{State: model.RunStarting}, gitreport.Pending, "Starts"},
		{model.JobRun{State: model.RunRunning}, gitreport.Running, "Runs"},
		{model.JobRun{State: model.RunRunning, WaitingSince: &now}, gitreport.Running, "Waits for an approval"},
		{model.JobRun{State: model.RunMissed, Message: "web1 is busy"}, gitreport.Skipped, "Didn't run"},
		{model.JobRun{State: model.RunMissed, Frozen: true}, gitreport.Skipped, "Didn't run because of a change freeze"},
		{model.JobRun{State: model.RunSucceeded, Minions: minions}, gitreport.Passed, "Succeeded on 3 minions"},
		{model.JobRun{State: model.RunSucceeded, Minions: minions[:1]}, gitreport.Passed, "Succeeded on 1 minion"},
		{model.JobRun{State: model.RunSucceeded, Minions: minions[:1], Runner: "web1"}, gitreport.Passed, "Succeeded"},
		{model.JobRun{State: model.RunFailed, Minions: minions, Problems: problems}, gitreport.Failed, "Failed on 1 of 3 minions"},
		{model.JobRun{State: model.RunFailed, Message: "web1 is gone"}, gitreport.Failed, "Failed"},
	} {
		require.Equal(t, gitreport.Mark{State: test.state, Description: test.text}, markOf(test.run))
	}
}

func TestReportLabel(t *testing.T) {
	require.Equal(t, "deploy", reportLabel(model.GitReport{Label: "deploy"}, "Job"))
	require.Equal(t, "agartha/Job", reportLabel(model.GitReport{}, "Job"))
	require.Len(t, []rune(reportLabel(model.GitReport{}, strings.Repeat("ö", 200))), 100)
}
