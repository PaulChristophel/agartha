package config

type AuthOptions struct {
	Methods []string `mapstructure:"methods" yaml:"methods"`
	// SingleLogout also ends the session of CAS or the OpenID Connect provider.
	SingleLogout bool `mapstructure:"single_logout" yaml:"single_logout"`
	// MaxFailedSignIns is how many wrong passwords are allowed before Agartha makes users wait.
	MaxFailedSignIns int `mapstructure:"max_failed_sign_ins" yaml:"max_failed_sign_ins"`
}
