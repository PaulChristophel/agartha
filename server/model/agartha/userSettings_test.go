package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUserSettingsHideTheTokenHash(t *testing.T) {
	sent, err := json.Marshal(UserSettings{UserID: 7, Token: "stored-hash", SaltPermissions: `["@jobs"]`})
	require.NoError(t, err)

	var fields map[string]any
	require.NoError(t, json.Unmarshal(sent, &fields))
	require.NotContains(t, fields, "token")
	require.NotContains(t, string(sent), "stored-hash")
	require.Equal(t, `["@jobs"]`, fields["salt_permissions"])
}
