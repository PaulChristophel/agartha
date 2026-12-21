package devices

import (
	"strings"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestValidateMinions(t *testing.T) {
	group := func(name string, minions ...string) model.InventoryAnsible {
		return model.InventoryAnsible{Groups: []model.MinionGroup{{Name: name, Minions: minions}}}
	}
	variables := func(name string, value any) model.InventoryAnsible {
		return model.InventoryAnsible{Variables: map[string]any{name: value}}
	}
	for problem, ansible := range map[string]model.InventoryAnsible{
		"":                             {Variables: map[string]any{"port": 80}, Groups: []model.MinionGroup{{Name: "web", Minions: []string{"web*", "db[!1]"}}, {Name: "all_of_them"}}},
		"group all of its own":         group("all"),
		"can't be called localhost":    group("localhost"),
		"is there twice":               {Groups: []model.MinionGroup{{Name: "web"}, {Name: "web"}}},
		`"web[" is no minion ID`:       group("web", "web["),
		`"a,b" is no minion ID`:        group("web", "a,b"),
		"no valid variable name":       variables("a-b", 1),
		"ansible_host can't be set":    variables("ansible_host", "other"),
		"Put it in a credential":       variables("ansible_become_password", "x"),
		"Group web: ansible_connectio": {Groups: []model.MinionGroup{{Name: "web", Variables: map[string]any{"ansible_connection": "ssh"}}}},
		"larger than 64 KB":            variables("a", strings.Repeat("a", 64<<10)),
	} {
		if problem == "" {
			require.Empty(t, ValidateMinions(ansible))
			continue
		}
		require.Contains(t, ValidateMinions(ansible), problem)
	}
}

func TestHolds(t *testing.T) {
	require.True(t, Holds(model.MinionGroup{}, "any"))
	web := model.MinionGroup{Minions: []string{"db1", "web[!9]*"}}
	for minion, expected := range map[string]bool{"db1": true, "db11": false, "web1.example": true, "web9": false} {
		require.Equal(t, expected, Holds(web, minion), minion)
	}
}
