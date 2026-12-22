package runs

import (
	"encoding/json"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

const sampleOutput = `{
  "plays": [{"tasks": [
    {"hosts": {
      "pi1": {"action": "gather_facts", "ansible_facts": {"ansible_architecture": "aarch64", "ansible_env": {"TOKEN": "x"}}},
      "pi2": {"action": "gather_facts", "_ansible_no_log": true, "ansible_facts": {"ansible_architecture": "armv7l"}}
    }},
    {"hosts": {"pi1": {"action": "set_fact", "ansible_facts": {"password": "hidden"}}}},
    {"hosts": {"pi1": {"action": "ansible.builtin.setup", "ansible_facts": {"ansible_memtotal_mb": 3906}}}}
  ]}],
  "stats": {
    "pi2": {"ok": 1, "changed": 0, "failures": 0, "unreachable": 1, "skipped": 0, "rescued": 0, "ignored": 0},
    "pi1": {"ok": 4, "changed": 2, "failures": 0, "unreachable": 0, "skipped": 1, "rescued": 0, "ignored": 0}
  }
}`

func TestOutputIn(t *testing.T) {
	stdout, err := json.Marshal(sampleOutput)
	require.NoError(t, err)
	for name, value := range map[string]any{
		"ansible.playbooks on a minion": decoded(t, sampleOutput),
		"program on a runner":           decoded(t, `{"retcode": 2, "stdout": `+string(stdout)+`, "stderr": ""}`),
		"runner on the master":          decoded(t, `{"fun": "runner.salt.cmd", "success": true, "return": {"retcode": 0, "stdout": `+string(stdout)+`}}`),
	} {
		t.Run(name, func(t *testing.T) {
			output, ok := outputIn(value)
			require.True(t, ok)
			recaps := output.recaps("runner1")
			require.Equal(t, []model.HostRecap{
				{Host: "pi1", Minion: "runner1", Ok: 4, Changed: 2, Skipped: 1},
				{Host: "pi2", Minion: "runner1", Ok: 1, Unreachable: 1},
			}, recaps)
			require.False(t, recaps[0].Failed())
			require.True(t, recaps[1].Failed())
			// Facts come only from gather_facts and setup, without the environment or hidden results.
			require.Equal(t, map[string]map[string]any{
				"pi1": {"ansible_architecture": "aarch64", "ansible_memtotal_mb": float64(3906)},
			}, output.facts())
		})
	}
	for name, value := range map[string]any{
		"text":                "done",
		"stdout without JSON": map[string]any{"retcode": 1, "stdout": "ERROR! no playbook"},
		"state results":       map[string]any{"file_|-x_|-x_|-managed": map[string]any{"result": true}},
	} {
		_, ok := outputIn(value)
		require.False(t, ok, name)
	}
}

func TestDeviceInventory(t *testing.T) {
	require.Equal(t, uint(3), deviceInventory(model.JobRun{Playbook: &model.PlaybookJob{Place: model.OnRunner, TgtType: model.TargetInventory, Tgt: "3"}}))
	require.Zero(t, deviceInventory(model.JobRun{Playbook: &model.PlaybookJob{Place: model.OnMinions, TgtType: model.TargetInventory, Tgt: "3"}}))
	require.Zero(t, deviceInventory(model.JobRun{}))
}

func TestFactsOfMinions(t *testing.T) {
	onMinions := model.JobRun{Playbook: &model.PlaybookJob{Place: model.OnMinions}}
	// A minion runs the playbook on itself, as localhost.
	local := map[string]map[string]any{"localhost": {"ansible_architecture": "x86_64"}}
	for _, place := range []string{model.OnMinions, ""} {
		run := model.JobRun{Playbook: &model.PlaybookJob{Place: place}}
		require.Equal(t, map[string]map[string]any{"web1": local["localhost"]}, factsOfMinions(run, "web1", local), place)
	}
	require.Nil(t, factsOfMinions(onMinions, "web1", nil), "without gather_facts there is nothing to keep")

	// The master names the minions that it reaches through Salt. Hosts that the playbook added aren't
	// minions of the run, and a minion that gathered nothing has nothing to keep.
	fromMaster := map[string]map[string]any{
		"web1":   {"ansible_architecture": "x86_64"},
		"web2":   {"ansible_architecture": "aarch64"},
		"added1": {"ansible_architecture": "armv7l"},
	}
	reached := []string{"web1", "web2", "web3"}
	want := map[string]map[string]any{"web1": fromMaster["web1"], "web2": fromMaster["web2"]}
	require.Equal(t, want, factsOfMinions(model.JobRun{Reached: reached, Playbook: &model.PlaybookJob{Place: model.OnMaster}}, "", fromMaster))
	require.Equal(t, want, factsOfMinions(model.JobRun{OnMaster: true, Reached: reached, Playbook: &model.PlaybookJob{Place: model.OnMinions}}, "", fromMaster))
	require.Empty(t, factsOfMinions(model.JobRun{Playbook: &model.PlaybookJob{Place: model.OnMaster}}, "", fromMaster), "a run from before Reached was stored")

	// A runner works on devices, and other jobs aren't playbooks.
	require.Nil(t, factsOfMinions(model.JobRun{Playbook: &model.PlaybookJob{Place: model.OnRunner}}, "runner1", fromMaster))
	require.Nil(t, factsOfMinions(model.JobRun{}, "web1", local))
}
