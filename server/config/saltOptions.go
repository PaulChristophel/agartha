package config

type SaltOptions struct {
	Auth        string `mapstructure:"auth" yaml:"auth"`
	URL         string `mapstructure:"url" yaml:"url"`
	ExternalURL string `mapstructure:"external_url" yaml:"external_url"`
	Insecure    bool   `mapstructure:"insecure" yaml:"insecure"`
	// RestrictPillar only shows pillar to users whose Salt permissions let them run a function that
	// shows it, instead of to everyone who can read the minion.
	RestrictPillar bool `mapstructure:"restrict_pillar" yaml:"restrict_pillar"`
}
