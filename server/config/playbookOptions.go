package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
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
	// GalaxyServer is where the requirements of projects are installed from, instead of the public
	// Ansible Galaxy or what the configuration of Ansible says.
	GalaxyServer string `mapstructure:"galaxy_server" yaml:"galaxy_server"`
	// PipIndex is where Python packages, such as Ansible, are installed from, instead of PyPI or what
	// the configuration of pip says.
	PipIndex string `mapstructure:"pip_index" yaml:"pip_index"`
}

// mirrorPattern leaves out everything that a shell, YAML or Jinja could read as more than text,
// because the addresses become part of commands and states. That also excludes passwords, which
// everyone who can read the jobs of Salt would see.
var mirrorPattern = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~/+-]*)?$`)

func (o PlaybookOptions) validate() error {
	if o.SyncInterval != 0 && o.SyncInterval < time.Minute {
		return errors.New("playbooks.sync_interval must be 0 or at least 1m")
	}
	return o.validateMirrors()
}

func (o PlaybookOptions) validateMirrors() error {
	for _, mirror := range []struct{ name, address string }{{"galaxy_server", o.GalaxyServer}, {"pip_index", o.PipIndex}} {
		if mirror.address == "" {
			continue
		}
		parsed, err := url.Parse(mirror.address)
		if err != nil || parsed.Hostname() == "" || !mirrorPattern.MatchString(mirror.address) {
			return fmt.Errorf("playbooks.%s must be an address like https://mirror.example.com/path, without a user, password, query or special characters", mirror.name)
		}
	}
	return nil
}
