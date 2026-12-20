package config

type AuthOptions struct {
	Methods []string `mapstructure:"methods" yaml:"methods"`
	// SingleLogout also ends the session of CAS or the OpenID Connect provider.
	SingleLogout bool `mapstructure:"single_logout" yaml:"single_logout"`
}
