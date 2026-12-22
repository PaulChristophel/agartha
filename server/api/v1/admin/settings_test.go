package admin

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestParseSetting(t *testing.T) {
	value, err := parseSetting("api_tokens.max_days", json.RawMessage(`30`))
	require.NoError(t, err)
	require.Equal(t, 30, value)
	for key, raw := range map[string]string{
		"api_tokens.max_days":          `1.5`,
		"auth.max_failed_sign_ins":     `"5"`,
		"notifications.url":            `5`,
		"notifications.channels":       `{"name":"ops"}`,
		"notifications.email.password": `"  "`,
		"http.port":                    `8080`,
	} {
		_, err := parseSetting(key, json.RawMessage(raw))
		require.Error(t, err, key)
	}
	value, err = parseSetting("notifications.email.server", json.RawMessage(`" smtp.example.org:587 "`))
	require.NoError(t, err)
	require.Equal(t, "smtp.example.org:587", value)
}

func TestKeepAddresses(t *testing.T) {
	before := config.Config{Notifications: config.NotificationOptions{Channels: []config.NotificationChannel{
		{Name: "ops", Type: config.ChannelTeams, URL: "https://hooks.example.org/old"},
		{Name: "dev", Type: config.ChannelSlack, URL: "https://hooks.slack.example.org/dev"},
	}}}
	stored, err := keepAddresses([]ChannelInput{
		{Name: " ops ", Type: config.ChannelTeams},                        // keeps its address
		{Name: "dev", Type: config.ChannelWebhook},                        // another type: no address to keep
		{Name: "mail", Type: config.ChannelEmail, URL: "x", To: []string{"a@example.org"}},
		{Name: "new", Type: config.ChannelSlack, URL: "https://hooks.slack.example.org/new"},
	}, before)
	require.NoError(t, err)
	require.Equal(t, []map[string]any{
		{"name": "ops", "type": "teams", "url": "https://hooks.example.org/old", "to": []string{}},
		{"name": "dev", "type": "webhook", "url": "", "to": []string{}},
		{"name": "mail", "type": "email", "url": "", "to": []string{"a@example.org"}},
		{"name": "new", "type": "slack", "url": "https://hooks.slack.example.org/new", "to": []string{}},
	}, stored)
}

func TestLockedSetting(t *testing.T) {
	t.Setenv("AGARTHA_API_TOKENS_MAX_DAYS", "30")
	recorder, mock := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodPut, "/admin/settings/api_tokens.max_days", `{"value":3650}`, nil)
	require.Equal(t, http.StatusConflict, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), "AGARTHA_API_TOKENS_MAX_DAYS")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSettingNotEditable(t *testing.T) {
	recorder, _ := serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodPut, "/admin/settings/http.secret", `{"value":"x"}`, nil)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder, _ = serveNow(t, model.AuthUser{ID: 1, IsSuperuser: true}, http.MethodDelete, "/admin/settings/db.password", "", nil)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder, _ = serveNow(t, model.AuthUser{ID: 1}, http.MethodDelete, "/admin/settings/notifications.url", "", nil)
	require.Equal(t, http.StatusForbidden, recorder.Code)
}
