package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
)

// CredentialOptions configure the encrypted store of credentials for playbooks.
type CredentialOptions struct {
	// Key encrypts the stored credentials: 32 random bytes in base64, for example from
	// "openssl rand -base64 32". Without it, the credential store is off. To change it, move the key
	// from before to OldKey and run "agartha reencrypt".
	Key string `mapstructure:"key" yaml:"key"`
	// OldKey is the Key from before. It only decrypts, until everything is encrypted with Key.
	OldKey string `mapstructure:"old_key" yaml:"old_key"`
	// DeliveryKey encrypts credentials on their way to the Salt master, which has the same key as
	// agartha.delivery_key. It is made like Key, but must differ from it, so that the master can't
	// read the store.
	DeliveryKey string `mapstructure:"delivery_key" yaml:"delivery_key"`
	// StoreHosts lists the hosts of HashiCorp Vault and 1Password whose secrets credentials can refer to,
	// with the port if the address has one. An empty list turns that off.
	StoreHosts []string `mapstructure:"store_hosts" yaml:"store_hosts"`
}

// KeyBytes returns the key, or nil if the store is off.
func (o CredentialOptions) KeyBytes() []byte {
	return keyBytes(o.Key)
}

// OldKeyBytes returns the key from before, or nil if there is none.
func (o CredentialOptions) OldKeyBytes() []byte {
	return keyBytes(o.OldKey)
}

// DeliveryKeyBytes returns the key of the deliveries, or nil if there is none.
func (o CredentialOptions) DeliveryKeyBytes() []byte {
	return keyBytes(o.DeliveryKey)
}

func keyBytes(text string) []byte {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil || len(key) != 32 {
		return nil
	}
	return key
}

func (o CredentialOptions) validate() error {
	if strings.TrimSpace(o.Key) == "" {
		if strings.TrimSpace(o.OldKey) != "" {
			return errors.New("credentials.old_key also needs credentials.key: the new key")
		}
		return nil
	}
	if isPlaceholder(o.Key) || o.KeyBytes() == nil {
		return errors.New("credentials.key must be 32 random bytes in base64, for example from \"openssl rand -base64 32\"")
	}
	if isPlaceholder(o.DeliveryKey) || o.DeliveryKeyBytes() == nil {
		return errors.New("credentials.key also needs credentials.delivery_key: 32 other random bytes in base64, which the Salt master has as agartha.delivery_key")
	}
	if bytes.Equal(o.KeyBytes(), o.DeliveryKeyBytes()) {
		return errors.New("credentials.delivery_key must differ from credentials.key")
	}
	if strings.TrimSpace(o.OldKey) == "" {
		return nil
	}
	if o.OldKeyBytes() == nil {
		return errors.New("credentials.old_key must be the 32 bytes in base64 that credentials.key was before")
	}
	if bytes.Equal(o.OldKeyBytes(), o.KeyBytes()) {
		return errors.New("credentials.old_key must differ from credentials.key")
	}
	if bytes.Equal(o.OldKeyBytes(), o.DeliveryKeyBytes()) {
		return errors.New("credentials.old_key must differ from credentials.delivery_key")
	}
	return nil
}
