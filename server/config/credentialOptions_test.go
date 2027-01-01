package config

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCredentialOptions(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	other := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	require.NoError(t, CredentialOptions{}.validate())
	require.NoError(t, CredentialOptions{Key: key, DeliveryKey: other}.validate())
	require.ErrorContains(t, CredentialOptions{Key: "short", DeliveryKey: other}.validate(), "credentials.key must be")
	require.ErrorContains(t, CredentialOptions{Key: key}.validate(), "credentials.delivery_key")
	require.ErrorContains(t, CredentialOptions{Key: key, DeliveryKey: "short"}.validate(), "credentials.delivery_key")
	require.ErrorContains(t, CredentialOptions{Key: key, DeliveryKey: key}.validate(), "must differ")

	old := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32))
	require.NoError(t, CredentialOptions{Key: key, DeliveryKey: other, OldKey: old}.validate())
	require.ErrorContains(t, CredentialOptions{OldKey: old}.validate(), "credentials.key")
	require.ErrorContains(t, CredentialOptions{Key: key, DeliveryKey: other, OldKey: "short"}.validate(), "credentials.old_key must be")
	require.ErrorContains(t, CredentialOptions{Key: key, DeliveryKey: other, OldKey: key}.validate(), "differ from credentials.key")
	require.ErrorContains(t, CredentialOptions{Key: key, DeliveryKey: other, OldKey: other}.validate(), "differ from credentials.delivery_key")
	require.True(t, IsSecret("credentials.old_key"))

	config := NewConfig()
	config.DB.Password = "a-real-one"
	require.ErrorContains(t, config.ValidateForReencrypt(), "credentials.key is not set")
	config.Credentials = CredentialOptions{Key: key, DeliveryKey: other, OldKey: old}
	require.NoError(t, config.ValidateForReencrypt())
	config.Credentials.OldKey = "short"
	require.Error(t, config.ValidateForReencrypt())
}
