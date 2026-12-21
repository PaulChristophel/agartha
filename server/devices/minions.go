package devices

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

const (
	maxMinionGroups = 100
	// Salt keeps what minions receive in its job history.
	maxAnsibleSize = 64 << 10
)

var minionPattern = regexp.MustCompile(`^[^\s,\pC]{1,255}$`)

// ValidateMinions returns what is wrong with the variables and groups of minions, or an empty text.
func ValidateMinions(ansible model.InventoryAnsible) string {
	if problem := checkMinionVariables(ansible.Variables); problem != "" {
		return "Variables of all minions: " + problem
	}
	if len(ansible.Groups) > maxMinionGroups {
		return fmt.Sprintf("An inventory can have at most %d groups.", maxMinionGroups)
	}
	seen := map[string]bool{}
	for _, group := range ansible.Groups {
		problem := checkGroupName(group.Name)
		switch {
		case problem != "":
			return problem
		case group.Name == "localhost":
			return "A group can't be called localhost."
		case seen[group.Name]:
			return fmt.Sprintf("The group %s is there twice.", group.Name)
		}
		seen[group.Name] = true
		for _, pattern := range group.Minions {
			if _, err := path.Match(goPattern(pattern), ""); err != nil || !minionPattern.MatchString(pattern) {
				return fmt.Sprintf("Group %s: %q is no minion ID. It can hold the wildcards *, ? and [].", group.Name, pattern)
			}
		}
		if problem := checkMinionVariables(group.Variables); problem != "" {
			return "Group " + group.Name + ": " + problem
		}
	}
	if encoded, err := json.Marshal(ansible); err != nil || len(encoded) > maxAnsibleSize {
		return "The variables and groups are larger than 64 KB."
	}
	return ""
}

func checkMinionVariables(variables map[string]any) string {
	for _, name := range []string{"ansible_connection", "ansible_host"} {
		if _, found := variables[name]; found {
			return name + " can't be set, because Ansible reaches minions through Salt."
		}
	}
	return checkVariables(variables)
}

// goPattern turns a pattern of Salt into one of Go, which differ in how they negate characters.
func goPattern(pattern string) string { return strings.ReplaceAll(pattern, "[!", "[^") }

// Holds reports whether a minion belongs to a group.
func Holds(group model.MinionGroup, minion string) bool {
	return len(group.Minions) == 0 || slices.ContainsFunc(group.Minions, func(pattern string) bool {
		matched, err := path.Match(goPattern(pattern), minion)
		return err == nil && matched
	})
}
