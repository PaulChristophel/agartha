package runs

import (
	"encoding/json"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/stretchr/testify/require"
)

func TestHideMinions(t *testing.T) {
	stored := model.JobRun{Minions: []string{"db1", "web1"}, Problems: []model.RunProblem{{Minion: "db1", Message: "x"}, {Minion: "web1", Message: "y"}},
		Recovered: []model.RecoveredMinion{{Minion: "db1", How: model.RecoveredBySSH}, {Minion: "web1", How: model.RecoveredByRestart}}}
	run := ToRun(stored)
	run.hideMinions(saltaccess.Parse([]any{map[string]any{"web*": []any{"test.*"}}}))
	require.Equal(t, []string{"web1"}, run.Minions)
	require.Equal(t, []model.RunProblem{{Minion: "web1", Message: "y"}}, run.Problems)
	require.Equal(t, []model.RecoveredMinion{{Minion: "web1", How: model.RecoveredByRestart}}, run.Recovered)
	require.Len(t, stored.Minions, 2)
	require.Len(t, stored.Recovered, 2)
	run = ToRun(stored)
	run.hideMinions(saltaccess.Everything())
	require.Len(t, run.Minions, 2)
	require.Len(t, run.Problems, 2)
}

// The page of a rollout can't show steps whose arguments are null.
func TestStepsWithoutArguments(t *testing.T) {
	stored := model.JobRun{Steps: []model.RunStep{{Name: "ping", Command: model.JobCommand{Client: "local", Tgt: "web1", Fun: "test.ping"}}}}
	command, err := json.Marshal(ToRun(stored).Steps[0].Command)
	require.NoError(t, err)
	require.Contains(t, string(command), `"args":[]`)
	require.Contains(t, string(command), `"kwargs":{}`)
	require.Nil(t, stored.Steps[0].Command.Kwargs)
}
