package config

import (
	"errors"
	"time"
)

// PlaybookOptions configures the Ansible playbooks that Agartha stores.
type PlaybookOptions struct {
	// ImportHosts lists the hosts that the server may download playbooks and Git repositories from. SSH
	// on other ports than 22 needs an entry with the port. Redirects must stay within the list. An
	// empty list turns the import off.
	ImportHosts []string `mapstructure:"import_hosts" yaml:"import_hosts"`
	// SyncInterval is how often the server looks for new commits in the Git repositories that
	// playbooks and device lists follow automatically. 0 turns that off.
	SyncInterval time.Duration `mapstructure:"sync_interval" yaml:"sync_interval"`
}

func (o PlaybookOptions) validate() error {
	if o.SyncInterval != 0 && o.SyncInterval < time.Minute {
		return errors.New("playbooks.sync_interval must be 0 or at least 1m")
	}
	return nil
}
