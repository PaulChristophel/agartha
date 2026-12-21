package config

import (
	"encoding/base64"
	"errors"
	"strings"
)

// CredentialOptions configure the encrypted store of credentials for playbooks.
type CredentialOptions struct {
	// Key encrypts the stored credentials: 32 random bytes in base64, for example from
	// "openssl rand -base64 32". Without it, the credential store is off. Changing it makes the
	// stored credentials unreadable.
	Key string `mapstructure:"key" yaml:"key"`
}

// KeyBytes returns the key, or nil if the store is off.
func (o CredentialOptions) KeyBytes() []byte {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(o.Key))
	if err != nil || len(key) != 32 {
		return nil
	}
	return key
}

func (o CredentialOptions) validate() error {
	if strings.TrimSpace(o.Key) == "" {
		return nil
	}
	if isPlaceholder(o.Key) || o.KeyBytes() == nil {
		return errors.New("credentials.key must be 32 random bytes in base64, for example from \"openssl rand -base64 32\"")
	}
	return nil
}
