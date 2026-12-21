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
}
