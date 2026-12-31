package config

type SaltOptions struct {
	Auth        string `mapstructure:"auth" yaml:"auth"`
	URL         string `mapstructure:"url" yaml:"url"`
	ExternalURL string `mapstructure:"external_url" yaml:"external_url"`
	Insecure    bool   `mapstructure:"insecure" yaml:"insecure"`
	// RestrictMinions doesn't count functions that only try the connection or show documentation, such
	// as test.ping, when it comes to which minions and jobs users can see.
	RestrictMinions bool `mapstructure:"restrict_minions" yaml:"restrict_minions"`
	// RestrictPillar only shows pillar to users whose Salt permissions let them run a function that
	// shows it, instead of to everyone who can read the minion.
	RestrictPillar bool `mapstructure:"restrict_pillar" yaml:"restrict_pillar"`
}
