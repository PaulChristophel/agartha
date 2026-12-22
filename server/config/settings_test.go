package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestDescribe(t *testing.T) {
	t.Setenv("AGARTHA_HTTP_PORT", "9000")
	merged, file := viper.New(), viper.New()
	merged.SetConfigType("yaml")
	require.NoError(t, merged.ReadConfig(strings.NewReader(
		"http:\n  port: 9000\n  host: 0.0.0.0\ndb:\n  password: hunter2\n  user: agartha\nnotifications:\n  channels: []\ncredentials:\n  delivery_key: ''\n")))
	file.SetConfigType("yaml")
	require.NoError(t, file.ReadConfig(strings.NewReader("db:\n  user: agartha\n")))
	found := map[string]Setting{}
	for _, setting := range describe(merged, file, nil) {
		found[setting.Key] = setting
	}
	require.Equal(t, Setting{Key: "http.port", Env: "AGARTHA_HTTP_PORT", Value: "9000", Source: SourceEnvironment}, found["http.port"])
	require.Equal(t, SourceFile, found["db.user"].Source)
	require.Equal(t, SourceDefault, found["http.host"].Source)
	require.Equal(t, Setting{Key: "db.password", Env: "AGARTHA_DB_PASSWORD", Source: SourceDefault, Secret: true, Set: true}, found["db.password"])
	require.False(t, found["credentials.delivery_key"].Set)
	require.True(t, found["notifications.channels"].Secret)
	require.False(t, found["notifications.channels"].Set)
}

func TestIsSecret(t *testing.T) {
	for key, secret := range map[string]bool{
		"http.secret": true, "credentials.key": true, "oidc.client_secret": true, "ldap.password": true,
		"api_tokens.max_days": false, "salt.url": false, "playbooks.import_hosts": false, "auth.max_failed_sign_ins": false,
	} {
		require.Equal(t, secret, IsSecret(key), key)
	}
}

func TestForwardOptions(t *testing.T) {
	require.NoError(t, ForwardOptions{}.validate())
	require.NoError(t, ForwardOptions{Stdout: true, URL: "https://logs.example.org/in", Authorization: "Bearer x", Syslog: "tcp://syslog.example.org:514"}.validate())
	require.Error(t, ForwardOptions{URL: "logs.example.org"}.validate())
	require.Error(t, ForwardOptions{Authorization: "Bearer x"}.validate())
	require.Error(t, ForwardOptions{URL: "https://a.example.org", Authorization: "Bearer x\r\nX: y"}.validate())
	require.Error(t, ForwardOptions{Syslog: "syslog.example.org:514"}.validate())
	require.Error(t, ForwardOptions{Syslog: "udp://syslog.example.org"}.validate())
	require.True(t, IsSecret("forward.authorization"))
}
