package config

import "errors"

// minMetricsToken is how long the token must be at least, since nothing limits attempts at it.
const minMetricsToken = 32

// MetricsOptions set who can read the metrics. They cover all minions, whatever users may see.
type MetricsOptions struct {
	// Token is what a monitoring system sends as a bearer token. Without one, there are no metrics.
	Token string `mapstructure:"token" yaml:"token"`
}

func (o MetricsOptions) validate() error {
	if o.Token != "" && (len(o.Token) < minMetricsToken || isPlaceholder(o.Token)) {
		return errors.New("metrics.token must be empty or a non-placeholder secret of at least 32 characters")
	}
	return nil
}
