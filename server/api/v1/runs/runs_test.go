package runs

import (
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/stretchr/testify/require"
)

func TestHideMinions(t *testing.T) {
	stored := model.JobRun{Minions: []string{"db1", "web1"}, Problems: []model.RunProblem{{Minion: "db1", Message: "x"}, {Minion: "web1", Message: "y"}}}
	run := ToRun(stored)
	run.hideMinions(saltaccess.Parse([]any{map[string]any{"web*": []any{"test.*"}}}))
	require.Equal(t, []string{"web1"}, run.Minions)
	require.Equal(t, []model.RunProblem{{Minion: "web1", Message: "y"}}, run.Problems)
	require.Len(t, stored.Minions, 2)
	run = ToRun(stored)
	run.hideMinions(saltaccess.Everything())
	require.Len(t, run.Minions, 2)
	require.Len(t, run.Problems, 2)
}
