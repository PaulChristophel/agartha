package config

// UpdateOptions set whether Agartha looks for newer releases.
type UpdateOptions struct {
	// Check has Agartha ask GitHub once a day for the latest release, so that the overview can tell
	// when a newer one is out and what changed in it. Turn it off where Agartha can't or mustn't
	// reach github.com.
	Check bool `mapstructure:"check" yaml:"check"`
}
