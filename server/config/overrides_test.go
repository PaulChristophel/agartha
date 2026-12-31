package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// withFile runs Agartha's configuration from a file in an empty directory, as InitConfig would.
func withFile(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Chdir(dir)
	if content != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600))
	}
	oldFile, oldSettings, oldConfig, oldCurrent := file, Settings, AgarthaConfig, current.Load()
	t.Cleanup(func() {
		file, Settings, AgarthaConfig = oldFile, oldSettings, oldConfig
		current.Store(oldCurrent)
	})
	file = readFile()
}

func TestOverridesSitBetweenDefaultsAndFile(t *testing.T) {
	withFile(t, "api_tokens:\n  max_days: 30\n")
	t.Setenv("AGARTHA_NOTIFICATIONS_URL", "https://env.example.org")

	c, err := Preview(map[string]any{
		"api_tokens.max_days":      400.0, // the file wins
		"api_tokens.default_days":  10.0,  // nothing else sets it
		"notifications.url":        "https://stored.example.org",
		"auth.max_failed_sign_ins": 9.0,
	})
	require.NoError(t, err)
	require.Equal(t, 30, c.APITokens.MaxDays)
	require.Equal(t, 10, c.APITokens.DefaultDays)
	require.Equal(t, "https://env.example.org", c.Notifications.URL)
	require.Equal(t, 9, c.Auth.MaxFailedSignIns)

	require.Equal(t, SourceFile, Locked("api_tokens.max_days"))
	require.Equal(t, SourceEnvironment, Locked("notifications.url"))
	require.Empty(t, Locked("api_tokens.default_days"))
}

func TestPreviewRejects(t *testing.T) {
	withFile(t, "")
	_, err := Preview(map[string]any{"http.port": 9000.0})
	require.ErrorContains(t, err, "only be changed in the configuration")
	_, err = Preview(map[string]any{"api_tokens.max_days": 30.0, "api_tokens.default_days": 90.0})
	require.ErrorContains(t, err, "api_tokens.default_days")
	_, err = Preview(map[string]any{"notifications.channels": []any{map[string]any{"name": "ops", "type": "slack", "url": "http://x"}}})
	require.ErrorContains(t, err, "https")
	_, err = Preview(map[string]any{"auth.max_failed_sign_ins": -1.0})
	require.ErrorContains(t, err, "auth.max_failed_sign_ins")
}

func TestApplyLeavesOutWhatDoesNotFit(t *testing.T) {
	// The file raised the default above the maximum that was stored before.
	withFile(t, "api_tokens:\n  default_days: 60\n")
	var seen []Config
	Subscribe(func(c Config) { seen = append(seen, c) })

	ignored, err := Apply(map[string]any{
		"api_tokens.max_days": 30.0,
		"notifications.url":   "https://agartha.example.org",
		"http.port":           1.0,
	})
	require.NoError(t, err)
	keys := []string{}
	for _, item := range ignored {
		keys = append(keys, item.Key)
	}
	require.Equal(t, []string{"api_tokens.max_days", "http.port"}, keys)

	now := Current()
	require.Equal(t, "https://agartha.example.org", now.Notifications.URL)
	require.Equal(t, 365, now.APITokens.MaxDays)
	require.Equal(t, 60, now.APITokens.DefaultDays)
	require.NotEmpty(t, seen)
	require.Equal(t, now, seen[len(seen)-1])

	found := map[string]Setting{}
	for _, setting := range CurrentSettings() {
		found[setting.Key] = setting
	}
	require.Equal(t, SourceDatabase, found["notifications.url"].Source)
	require.True(t, found["notifications.url"].Editable)
	require.Equal(t, SourceFile, found["api_tokens.default_days"].Locked)
	require.Equal(t, SourceDefault, found["api_tokens.max_days"].Source)
	require.True(t, found["api_tokens.max_days"].Stored)
	require.Contains(t, found["api_tokens.max_days"].Ignored, "api_tokens.default_days")
	require.False(t, found["http.port"].Editable)
}

func TestSettingsHideChannelAddresses(t *testing.T) {
	withFile(t, "")
	_, err := Apply(map[string]any{"notifications.channels": []any{
		map[string]any{"name": "ops", "type": "teams", "url": "https://hooks.example.org/secret-token"},
	}})
	require.NoError(t, err)
	for _, setting := range CurrentSettings() {
		if setting.Key != "notifications.channels" {
			continue
		}
		require.Empty(t, setting.Value)
		require.Equal(t, []ShownChannel{{Name: "ops", Type: "teams", To: []string{}, HasURL: true}}, setting.Channels)
		require.Equal(t, SourceDatabase, setting.Source)
		return
	}
	t.Fatal("notifications.channels is missing")
}

func TestMirrorAddresses(t *testing.T) {
	withFile(t, "")
	for _, address := range []string{"", "https://mirror.example.com", "https://mirror.example.com:8443/repository/pypi/simple/", "https://10.0.0.4/api/galaxy/content/published/"} {
		c, err := Preview(map[string]any{"playbooks.pip_index": address, "playbooks.galaxy_server": address})
		require.NoError(t, err, address)
		require.Equal(t, address, c.Playbooks.PipIndex)
		require.Equal(t, address, c.Playbooks.GalaxyServer)
	}
	for _, address := range []string{
		"http://mirror.example.com", "mirror.example.com", "https://", "https://user:secret@mirror.example.com/",
		"https://mirror.example.com/'; reboot; '", "https://mirror.example.com/{{ grains }}", "https://mirror.example.com/a\nb",
		"https://mirror.example.com/?a=b", "https://mirror.example.com/$(id)", "--server",
	} {
		for _, key := range []string{"playbooks.pip_index", "playbooks.galaxy_server"} {
			_, err := Preview(map[string]any{key: address})
			require.ErrorContains(t, err, key, address)
		}
	}
}

func TestReadingIsNotRestrictedByDefault(t *testing.T) {
	restricted := func() [2]bool { return [2]bool{Current().Salt.RestrictMinions, Current().Salt.RestrictPillar} }
	withFile(t, "salt:\n  url: https://salt.example.org\n")
	require.NoError(t, InitConfig())
	require.Equal(t, [2]bool{false, false}, restricted())
	// What users may read is up to the operators.
	require.False(t, IsEditable("salt.restrict_minions"))
	require.False(t, IsEditable("salt.restrict_pillar"))

	withFile(t, "salt:\n  restrict_minions: true\n")
	require.NoError(t, InitConfig())
	require.Equal(t, [2]bool{true, false}, restricted())

	t.Setenv("AGARTHA_SALT_RESTRICT_MINIONS", "false")
	t.Setenv("AGARTHA_SALT_RESTRICT_PILLAR", "true")
	require.NoError(t, InitConfig())
	require.Equal(t, [2]bool{false, true}, restricted())
}

func TestRequireTwoFactor(t *testing.T) {
	key, other := "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=", "YWJjZGVmZ2hpamFiY2RlZmdoaWphYmNkZWZnaGlqYWI="
	withFile(t, "")
	c, err := Preview(nil)
	require.NoError(t, err)
	require.Equal(t, TwoFactorOff, c.Auth.RequireTwoFactor)
	// Nobody could set up an app without a key to encrypt its secret.
	_, err = Preview(map[string]any{"auth.require_two_factor": "all"})
	require.ErrorContains(t, err, "credentials.key")

	withFile(t, "credentials:\n  key: "+key+"\n  delivery_key: "+other+"\n")
	c, err = Preview(map[string]any{"auth.require_two_factor": "all"})
	require.NoError(t, err)
	require.Equal(t, TwoFactorAll, c.Auth.RequireTwoFactor)
	_, err = Preview(map[string]any{"auth.require_two_factor": "everyone"})
	require.ErrorContains(t, err, "off, superusers or all")

	withFile(t, "auth:\n  require_two_factor: off\n")
	c, err = Preview(map[string]any{"auth.require_two_factor": "all"})
	require.NoError(t, err)
	require.Equal(t, TwoFactorOff, c.Auth.RequireTwoFactor, "the file wins, and YAML must not read off as false")
}
