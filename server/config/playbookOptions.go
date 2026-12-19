package config

// PlaybookOptions configures the Ansible playbooks that Agartha stores.
type PlaybookOptions struct {
	// ImportHosts lists the hosts that the server may download playbooks from. Redirects must stay
	// within the list. An empty list turns the import off.
	ImportHosts []string `mapstructure:"import_hosts" yaml:"import_hosts"`
}
