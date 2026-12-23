package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/middleware"
	"github.com/PaulChristophel/agartha/server/overrides"
	"github.com/gin-gonic/gin"
)

// SettingInput is the new value of a setting.
type SettingInput struct {
	// Value is a number for api_tokens.max_days, api_tokens.default_days,
	// auth.max_failed_sign_ins, conformity.refresh_hours, alerts.quiet_days,
	// cleanup.jobs_days and cleanup.events_days, true or false for
	// alerts.conformity, alerts.failures and alerts.new_keys, a list of channels for notifications.channels, and text for the
	// others. A channel without a url keeps the address of the channel with the same name and type.
	Value json.RawMessage `json:"value" swaggertype:"object"`
}

// ChannelInput is a notification channel to store.
type ChannelInput struct {
	Name string   `json:"name" example:"operations"`
	Type string   `json:"type" example:"teams" enums:"email,teams,slack,webhook"`
	URL  string   `json:"url"`
	To   []string `json:"to"`
}

var numbers = map[string]bool{"api_tokens.max_days": true, "api_tokens.default_days": true, "auth.max_failed_sign_ins": true, "conformity.refresh_hours": true, "alerts.quiet_days": true, "cleanup.jobs_days": true, "cleanup.events_days": true}

var switches = map[string]bool{"alerts.conformity": true, "alerts.failures": true, "alerts.new_keys": true}

// changeSetting stores a value that wins over the default.
//
//	@Summary		Change a setting.
//	@Description	Stores a value for an editable setting, which takes effect at once on this server and within 30 seconds on the others. The configuration file and the environment variables win over it, so settings that they set can't be changed here. The whole configuration must stay valid. Secrets aren't returned or written to the audit log.
//	@Tags			Administration
//	@Accept			json
//	@Produce		json
//	@Param			key		path		string			true	"Setting"	example(notifications.channels)
//	@Param			setting	body		SettingInput	true	"New value"
//	@Success		200		{array}		config.Setting
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		409		{object}	httputil.HTTPError
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/admin/settings/{key} [put]
//	@Security		Bearer
func (h handler) changeSetting(c *gin.Context) {
	key := c.Param("key")
	var input SettingInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Value) == 0 || string(input.Value) == "null" {
		httputil.NewError(c, http.StatusBadRequest, "Send the new value as value.")
		return
	}
	value, err := parseSetting(key, input.Value)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	if config.IsSecret(key) {
		audit.From(c).Describe("Changed the setting %s", key)
	} else {
		audit.From(c).Describe("Set %s to %s", key, string(input.Value))
	}
	h.storeSetting(c, key, value)
}

// resetSetting removes the stored value, so that the default applies again.
//
//	@Summary		Reset a setting.
//	@Description	Removes the value that the administration page stored for a setting, so that the default applies again. The whole configuration must stay valid.
//	@Tags			Administration
//	@Produce		json
//	@Param			key	path		string	true	"Setting"	example(notifications.channels)
//	@Success		200	{array}		config.Setting
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		409	{object}	httputil.HTTPError
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/admin/settings/{key} [delete]
//	@Security		Bearer
func (h handler) resetSetting(c *gin.Context) {
	key := c.Param("key")
	if !config.IsEditable(key) {
		httputil.NewError(c, http.StatusBadRequest, key+" can only be changed in the configuration.")
		return
	}
	audit.From(c).Describe("Reset the setting %s to its default", key)
	h.storeSetting(c, key, nil)
}

func (h handler) storeSetting(c *gin.Context, key string, value any) {
	me, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
		return
	}
	err := overrides.Change(c.Request.Context(), h.database, key, value, me.Username, keepAddresses)
	if invalid, isInvalid := errors.AsType[*overrides.InvalidError](err); isInvalid {
		httputil.NewError(c, http.StatusBadRequest, invalid.Error())
		return
	}
	switch {
	case errors.Is(err, overrides.ErrLocked):
		where := map[string]string{config.SourceEnvironment: "the environment variable " + config.EnvName(key), config.SourceFile: "the configuration file"}[config.Locked(key)]
		httputil.NewError(c, http.StatusConflict, fmt.Sprintf("%s sets %s. Change it there.", capitalize(where), key))
		return
	case err != nil:
		fail(c, "change the setting", err)
		return
	}
	c.JSON(http.StatusOK, config.CurrentSettings())
}

// parseSetting checks that a value has the right type for the setting.
func parseSetting(key string, raw json.RawMessage) (any, error) {
	if !config.IsEditable(key) {
		return nil, fmt.Errorf("%s can only be changed in the configuration", key)
	}
	switch {
	case numbers[key]:
		var number float64
		if err := json.Unmarshal(raw, &number); err != nil || number != math.Trunc(number) || number < 0 || number > math.MaxInt32 {
			return nil, fmt.Errorf("%s must be a whole number of at least 0", key)
		}
		return int(number), nil
	case switches[key]:
		var on bool
		if err := json.Unmarshal(raw, &on); err != nil {
			return nil, fmt.Errorf("%s must be true or false", key)
		}
		return on, nil
	case key == "notifications.channels":
		var channels []ChannelInput
		if err := json.Unmarshal(raw, &channels); err != nil {
			return nil, fmt.Errorf("%s must be a list of channels with name, type, url and to", key)
		}
		return channels, nil
	default:
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil, fmt.Errorf("%s must be text", key)
		}
		text = strings.TrimSpace(text)
		if key == "notifications.email.password" && text == "" {
			return nil, errors.New("send a password, or reset notifications.email.password to remove it")
		}
		return text, nil
	}
}

// keepAddresses turns channels into what is stored. A channel without an address keeps that of
// the channel with the same name and type, because superusers never see the addresses.
func keepAddresses(value any, before config.Config) (any, error) {
	channels, ok := value.([]ChannelInput)
	if !ok {
		return value, nil
	}
	stored := make([]map[string]any, len(channels))
	for i, channel := range channels {
		channel.Name, channel.URL = strings.TrimSpace(channel.Name), strings.TrimSpace(channel.URL)
		if channel.Type == config.ChannelEmail {
			channel.URL = ""
		} else {
			channel.To = nil
			if channel.URL == "" {
				for _, old := range before.Notifications.Channels {
					if old.Name == channel.Name && old.Type == channel.Type {
						channel.URL = old.URL
					}
				}
			}
		}
		to := channel.To
		if to == nil {
			to = []string{}
		}
		stored[i] = map[string]any{"name": channel.Name, "type": channel.Type, "url": channel.URL, "to": to}
	}
	return stored, nil
}

func capitalize(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}
