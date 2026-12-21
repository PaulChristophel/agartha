package model

// InventoryAnsible is what Ansible gets to know about the minions of an inventory.
type InventoryAnsible struct {
	// Variables are for all minions.
	Variables map[string]any `json:"variables,omitempty" swaggertype:"object"`
	Groups    []MinionGroup  `json:"groups,omitempty"`
}

// MinionGroup is a group of minions with its variables.
type MinionGroup struct {
	Name string `json:"name" example:"web"`
	// Minions are minion IDs with the wildcards *, ? and []. Without any, all minions belong to it.
	Minions   []string       `json:"minions,omitempty" example:"web*"`
	Variables map[string]any `json:"variables,omitempty" swaggertype:"object"`
}

// Empty reports whether there is nothing to tell.
func (a *InventoryAnsible) Empty() bool {
	return a == nil || (len(a.Variables) == 0 && len(a.Groups) == 0)
}
