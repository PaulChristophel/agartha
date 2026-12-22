package config

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sync"

	"github.com/spf13/viper"
)

// Where a setting's value came from.
const (
	SourceEnvironment = "environment"
	SourceFile        = "file"
	SourceDatabase    = "database"
	SourceDefault     = "default"
)

// Setting is one configuration value as Agartha runs with it. Secret values are left out.
type Setting struct {
	Key string `json:"key" example:"http.port"`
	// Env is the environment variable that sets it.
	Env string `json:"env" example:"AGARTHA_HTTP_PORT"`
	// Value is empty for secrets.
	Value  string `json:"value"`
	Source string `json:"source" enums:"environment,file,database,default"`
	Secret bool   `json:"secret"`
	// Set tells whether a secret has a value.
	Set bool `json:"set"`
	// Editable tells whether superusers can change the setting on the administration page.
	Editable bool `json:"editable"`
	// Locked tells where the operators fixed an editable setting: environment or file. Such
	// settings can't be changed on the administration page.
	Locked string `json:"locked,omitempty" enums:"environment,file"`
	// Stored tells whether the administration page stored a value, which may be unused.
	Stored bool `json:"stored"`
	// Ignored tells why a stored value is not used, if it isn't.
	Ignored string `json:"ignored,omitempty"`
	// Channels are the notification channels without their addresses, for
	// notifications.channels.
	Channels []ShownChannel `json:"channels,omitempty"`
}

// ShownChannel is a notification channel as superusers see it. The address of a webhook stays
// secret, because whoever knows it can post there.
type ShownChannel struct {
	Name string   `json:"name" example:"operations"`
	Type string   `json:"type" example:"teams" enums:"email,teams,slack,webhook"`
	To   []string `json:"to"`
	// HasURL tells whether the channel has an address.
	HasURL bool `json:"has_url"`
}

var settingsMutex sync.RWMutex

// Settings are the values that Agartha runs with, sorted by key. Use CurrentSettings to read them.
var Settings []Setting

// CurrentSettings returns the settings as they are now.
func CurrentSettings() []Setting {
	settingsMutex.RLock()
	defer settingsMutex.RUnlock()
	return slices.Clone(Settings)
}

// secretKey matches settings whose values must not be shown: passwords, keys, tokens and the
// notification channels, whose web addresses usually hold a token.
var secretKey = regexp.MustCompile(`(^|[._])(password|secret|client_secret|key|delivery_key|token|channels|authorization)$`)

// IsSecret tells whether a setting holds a secret.
func IsSecret(key string) bool { return secretKey.MatchString(key) }

// describe records every setting, its value and where it came from. file reads only the
// configuration file; merged is the full configuration. stored has the keys of the overrides
// that the administration page stored, with why each is ignored, or "" if it is used.
func describe(merged, file *viper.Viper, stored map[string]string) []Setting {
	keys := merged.AllKeys()
	for _, key := range editable {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	settings := make([]Setting, 0, len(keys))
	for _, key := range keys {
		env := EnvName(key)
		setting := Setting{Key: key, Env: env, Source: SourceDefault, Secret: IsSecret(key), Editable: IsEditable(key)}
		reason, isStored := stored[key]
		setting.Stored = isStored
		if _, ok := os.LookupEnv(env); ok {
			setting.Source = SourceEnvironment
		} else if file != nil && file.IsSet(key) {
			setting.Source = SourceFile
		} else if isStored && reason == "" {
			setting.Source = SourceDatabase
		}
		if setting.Editable && (setting.Source == SourceEnvironment || setting.Source == SourceFile) {
			setting.Locked = setting.Source
			if isStored && reason == "" {
				reason = "the " + map[string]string{SourceEnvironment: "environment variable", SourceFile: "configuration file"}[setting.Source] + " sets it"
			}
		}
		setting.Ignored = reason
		if key == "notifications.channels" {
			setting.Channels = showChannels(merged)
		}
		value := show(merged.Get(key))
		if setting.Secret {
			setting.Set = value != "" && value != "[]" && value != "null"
		} else {
			setting.Value = value
		}
		settings = append(settings, setting)
	}
	return settings
}

func showChannels(merged *viper.Viper) []ShownChannel {
	var channels []NotificationChannel
	if err := merged.UnmarshalKey("notifications.channels", &channels); err != nil {
		return []ShownChannel{}
	}
	shown := make([]ShownChannel, len(channels))
	for i, channel := range channels {
		to := channel.To
		if to == nil {
			to = []string{}
		}
		shown[i] = ShownChannel{Name: channel.Name, Type: channel.Type, To: to, HasURL: channel.URL != ""}
	}
	return shown
}

func show(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	case bool, int, int64, float64:
		return fmt.Sprint(v)
	}
	text, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(text)
}

// readFile reads only the configuration file, if there is one.
func readFile() *viper.Viper {
	file := viper.New()
	file.SetConfigName("config")
	file.SetConfigType("yaml")
	file.AddConfigPath("/etc/agartha/")
	file.AddConfigPath("$HOME/.agartha/")
	file.AddConfigPath(".")
	if err := file.ReadInConfig(); err != nil {
		return nil
	}
	return file
}
