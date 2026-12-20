package config

type OIDCOptions struct {
	// Name is what the sign-in button calls the service.
	Name         string   `mapstructure:"name" yaml:"name"`
	Issuer       string   `mapstructure:"issuer" yaml:"issuer"`
	ClientID     string   `mapstructure:"client_id" yaml:"client_id"`
	ClientSecret string   `mapstructure:"client_secret" yaml:"client_secret"`
	RedirectURL  string   `mapstructure:"redirect_url" yaml:"redirect_url"`
	Scopes       []string `mapstructure:"scopes" yaml:"scopes"`
	// UsernameClaim must hold a name that users can't choose themselves.
	UsernameClaim string `mapstructure:"username_claim" yaml:"username_claim"`
	// UsernameDomain is removed from usernames like user@example.com. Other domains are refused.
	UsernameDomain string `mapstructure:"username_domain" yaml:"username_domain"`
}
