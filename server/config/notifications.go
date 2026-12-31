package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"slices"
	"strings"
)

// The kinds of channels for notifications.
const (
	ChannelEmail   = "email"
	ChannelTeams   = "teams"
	ChannelSlack   = "slack"
	ChannelWebhook = "webhook"
)

// How the connection to the mail server is protected.
const (
	EmailStartTLS = "starttls"
	EmailTLS      = "tls"
	EmailPlain    = "none"
)

// NotificationOptions sets how Agartha can tell about the results of schedules and saved jobs.
type NotificationOptions struct {
	// URL is Agartha's own address, for links.
	URL      string                `mapstructure:"url" yaml:"url"`
	Email    EmailOptions          `mapstructure:"email" yaml:"email"`
	Channels []NotificationChannel `mapstructure:"channels" yaml:"channels"`
}

// EmailOptions names the mail server.
type EmailOptions struct {
	Server   string `mapstructure:"server" yaml:"server"`
	Security string `mapstructure:"security" yaml:"security"`
	From     string `mapstructure:"from" yaml:"from"`
	Username string `mapstructure:"username" yaml:"username"`
	Password string `mapstructure:"password" yaml:"password"`
}

// NotificationChannel is a destination that users choose by its name.
type NotificationChannel struct {
	Name string `mapstructure:"name" yaml:"name"`
	Type string `mapstructure:"type" yaml:"type"`
	// URL is for webhooks, and To for email.
	URL string   `mapstructure:"url" yaml:"url"`
	To  []string `mapstructure:"to" yaml:"to"`
}

func (n NotificationOptions) validate() error {
	var errs []error
	if n.URL != "" && !isWebAddress(n.URL, "http", "https") {
		errs = append(errs, errors.New("notifications.url must be an absolute URL"))
	}
	if n.Email.Server != "" {
		errs = append(errs, n.Email.validate())
	}
	names := map[string]bool{}
	for i, channel := range n.Channels {
		// Errors must not show the address of a webhook.
		label := fmt.Sprintf("notifications.channels[%d]", i)
		switch {
		case strings.TrimSpace(channel.Name) == "" || strings.HasPrefix(channel.Name, "@") || len(channel.Name) > 100:
			errs = append(errs, fmt.Errorf("%s.name must be set, not start with @ and have at most 100 characters", label))
		case names[channel.Name]:
			errs = append(errs, fmt.Errorf("%s.name %q is used twice", label, channel.Name))
		}
		names[channel.Name] = true
		switch channel.Type {
		case ChannelEmail:
			if n.Email.Server == "" {
				errs = append(errs, fmt.Errorf("%s needs notifications.email.server", label))
			}
			if len(channel.To) == 0 || slices.ContainsFunc(channel.To, func(address string) bool { return !isPlainAddress(address) }) {
				errs = append(errs, fmt.Errorf("%s.to must list email addresses", label))
			}
		case ChannelTeams, ChannelSlack:
			if !isWebAddress(channel.URL, "https") {
				errs = append(errs, fmt.Errorf("%s.url must be an absolute https URL", label))
			}
		case ChannelWebhook:
			if !isWebAddress(channel.URL, "http", "https") {
				errs = append(errs, fmt.Errorf("%s.url must be an absolute URL", label))
			}
		default:
			errs = append(errs, fmt.Errorf("%s.type must be email, teams, slack or webhook", label))
		}
	}
	return errors.Join(errs...)
}

func (e EmailOptions) validate() error {
	var errs []error
	if _, _, err := net.SplitHostPort(e.Server); err != nil {
		errs = append(errs, errors.New("notifications.email.server must be a host with a port"))
	}
	if !slices.Contains([]string{EmailStartTLS, EmailTLS, EmailPlain}, e.Security) {
		errs = append(errs, errors.New("notifications.email.security must be starttls, tls or none"))
	}
	if _, err := mail.ParseAddress(e.From); err != nil {
		errs = append(errs, errors.New("notifications.email.from must be an email address"))
	}
	if e.Username != "" && e.Security == EmailPlain {
		errs = append(errs, errors.New("notifications.email.security must not be none with a username, because the password would be readable on the network"))
	}
	return errors.Join(errs...)
}

func isPlainAddress(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}

func isWebAddress(value string, schemes ...string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Host != "" && slices.Contains(schemes, parsed.Scheme)
}
