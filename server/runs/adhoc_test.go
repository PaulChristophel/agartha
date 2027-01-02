package runs

import (
	"encoding/json"
	"strings"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestValidateAdHoc(t *testing.T) {
	good := model.AdHocCommand{InventoryID: 3, Module: "ansible.builtin.shell", Args: "uptime", Limit: "displays:!pi2"}
	require.Empty(t, ValidateAdHoc(good))
	require.Empty(t, ValidateAdHoc(model.AdHocCommand{InventoryID: 3, Module: "ping"}))
	for name, change := range map[string]func(*model.AdHocCommand){
		"no inventory":    func(c *model.AdHocCommand) { c.InventoryID = 0 },
		"no module":       func(c *model.AdHocCommand) { c.Module = "" },
		"bad module":      func(c *model.AdHocCommand) { c.Module = "shell; rm" },
		"deep module":     func(c *model.AdHocCommand) { c.Module = "a.b.c.d" },
		"long args":       func(c *model.AdHocCommand) { c.Args = strings.Repeat("x", maxArgs+1) },
		"null in args":    func(c *model.AdHocCommand) { c.Args = "a\x00b" },
		"bad limit":       func(c *model.AdHocCommand) { c.Limit = "a b" },
		"bad environment": func(c *model.AdHocCommand) { c.Environment = "../2.16" },
		"many forks":      func(c *model.AdHocCommand) { c.Forks = maxForks + 1 },
		"too verbose":     func(c *model.AdHocCommand) { c.Verbosity = maxVerbosity + 1 },
		"negative fork":   func(c *model.AdHocCommand) { c.Forks = -1 },
	} {
		command := good
		change(&command)
		require.NotEmpty(t, ValidateAdHoc(command), name)
	}
}

func TestAdHocPlaybook(t *testing.T) {
	content, err := adHocPlaybook(model.AdHocCommand{Module: "ansible.builtin.apt", Args: "name=htop state=present", Become: true})
	require.NoError(t, err)
	var plays []map[string]any
	require.NoError(t, json.Unmarshal([]byte(content), &plays))
	require.Len(t, plays, 1)
	require.Equal(t, "all", plays[0]["hosts"])
	require.Equal(t, true, plays[0]["become"])
	require.Equal(t, false, plays[0]["gather_facts"])
	require.Equal(t, []any{map[string]any{"name": "ansible.builtin.apt name=htop state=present", "ansible.builtin.apt": "name=htop state=present"}}, plays[0]["tasks"])

	// Text that looks like YAML or Jinja stays a string.
	content, err = adHocPlaybook(model.AdHocCommand{Module: "ping"})
	require.NoError(t, err)
	require.Contains(t, content, `"ping":null`)
	content, err = adHocPlaybook(model.AdHocCommand{Module: "shell", Args: "echo '{{ x }}'\n- y: z"})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(content), &plays))
	require.Equal(t, "echo '{{ x }}'\n- y: z", plays[0]["tasks"].([]any)[0].(map[string]any)["shell"])
	require.Equal(t, "shell echo '{{ x }}' - y: z", AdHocName(model.AdHocCommand{Module: "shell", Args: "echo '{{ x }}'\n- y: z"}))
}

func TestAdHocDevices(t *testing.T) {
	require.Equal(t, uint(4), deviceInventory(model.JobRun{AdHoc: &model.AdHocCommand{InventoryID: 4}}))
}
