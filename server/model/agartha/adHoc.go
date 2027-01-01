package model

// AdHocCommand is one Ansible module that a runner runs on the devices of an inventory, like the
// ansible command does, without a playbook.
type AdHocCommand struct {
	InventoryID uint   `json:"inventory_id" example:"3"`
	Module      string `json:"module" example:"ansible.builtin.shell"`
	// Args are what follows -a: free-form text for modules such as shell, or key=value pairs.
	Args string `json:"args" example:"uptime"`
	// Limit takes names of devices or groups, as --limit does.
	Limit string `json:"limit,omitempty" example:"displays"`
	// Become runs the module as root, as --become does.
	Become bool `json:"become,omitempty"`
	// Check only reports what the module would change.
	Check     bool `json:"check,omitempty"`
	Forks     int  `json:"forks,omitempty" example:"20"`
	Verbosity int  `json:"verbosity,omitempty"`
	// Environment names one of the Ansible versions of the runner, as for playbooks.
	Environment string `json:"environment,omitempty" example:"2.16"`
	Credentials []uint `json:"credentials"`
}
