package config

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

// ForwardOptions sends the audit log and the results of runs to other systems as they happen, as
// one JSON object per event.
type ForwardOptions struct {
	// Stdout writes each event to the standard output, for a log collector of the cluster.
	Stdout bool `mapstructure:"stdout" yaml:"stdout"`
	// URL receives each event by HTTP POST, such as an HTTP input of Logstash or Fluent Bit.
	URL string `mapstructure:"url" yaml:"url"`
	// Authorization is sent as the Authorization header to the URL, such as "Bearer …".
	Authorization string `mapstructure:"authorization" yaml:"authorization"`
	// Syslog is udp://host:port or tcp://host:port of a syslog server.
	Syslog string `mapstructure:"syslog" yaml:"syslog"`
}

// Enabled tells whether events go anywhere.
func (f ForwardOptions) Enabled() bool { return f.Stdout || f.URL != "" || f.Syslog != "" }

func (f ForwardOptions) validate() error {
	var errs []error
	if f.URL != "" && !isWebAddress(f.URL, "http", "https") {
		errs = append(errs, errors.New("forward.url must be an absolute http or https URL"))
	}
	if f.Authorization != "" && f.URL == "" {
		errs = append(errs, errors.New("forward.authorization needs forward.url"))
	}
	if strings.ContainsAny(f.Authorization, "\r\n") {
		errs = append(errs, errors.New("forward.authorization can't contain line breaks"))
	}
	if f.Syslog != "" {
		address, err := url.Parse(f.Syslog)
		if err != nil || (address.Scheme != "udp" && address.Scheme != "tcp") || address.Port() == "" ||
			address.Hostname() == "" || address.Path != "" {
			errs = append(errs, errors.New("forward.syslog must be udp://host:port or tcp://host:port"))
		} else if _, _, err := net.SplitHostPort(address.Host); err != nil {
			errs = append(errs, errors.New("forward.syslog must be udp://host:port or tcp://host:port"))
		}
	}
	return errors.Join(errs...)
}
