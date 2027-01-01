package config

import (
	"errors"
	"fmt"
)

// Who needs a second factor with a local or LDAP account. Others can turn it on themselves.
const (
	TwoFactorOff        = "off"
	TwoFactorSuperusers = "superusers"
	TwoFactorAll        = "all"
)

type AuthOptions struct {
	Methods []string `mapstructure:"methods" yaml:"methods"`
	// SingleLogout also ends the session of CAS or the OpenID Connect provider.
	SingleLogout bool `mapstructure:"single_logout" yaml:"single_logout"`
	// MaxFailedSignIns is how many wrong passwords are allowed before Agartha makes users wait.
	MaxFailedSignIns int `mapstructure:"max_failed_sign_ins" yaml:"max_failed_sign_ins"`
	// RequireTwoFactor is TwoFactorOff, TwoFactorSuperusers, which includes staff, or TwoFactorAll.
	RequireTwoFactor string `mapstructure:"require_two_factor" yaml:"require_two_factor"`
}

func (o AuthOptions) validateTwoFactor(credentials CredentialOptions) error {
	switch o.RequireTwoFactor {
	case "", TwoFactorOff:
		return nil
	case TwoFactorSuperusers, TwoFactorAll:
	default:
		return fmt.Errorf("auth.require_two_factor must be off, superusers or all, not %q", o.RequireTwoFactor)
	}
	if credentials.KeyBytes() == nil || credentials.DeliveryKeyBytes() == nil {
		return errors.New("auth.require_two_factor needs credentials.key and credentials.delivery_key, which encrypt the secrets of the authenticator apps")
	}
	return nil
}
