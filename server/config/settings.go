package config

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/viper"
)

// Where a setting's value came from.
const (
	SourceEnvironment = "environment"
	SourceFile        = "file"
	SourceDefault     = "default"
)

// Setting is one configuration value as Agartha runs with it. Secret values are left out.
type Setting struct {
	Key string `json:"key" example:"http.port"`
	// Env is the environment variable that sets it.
	Env string `json:"env" example:"AGARTHA_HTTP_PORT"`
	// Value is empty for secrets.
	Value  string `json:"value"`
	Source string `json:"source" enums:"environment,file,default"`
	Secret bool   `json:"secret"`
	// Set tells whether a secret has a value.
	Set bool `json:"set"`
}

// Settings are the values that InitConfig read, sorted by key.
var Settings []Setting

// secretKey matches settings whose values must not be shown: passwords, keys, tokens and the
// notification channels, whose web addresses usually hold a token.
var secretKey = regexp.MustCompile(`(^|[._])(password|secret|client_secret|key|delivery_key|token|channels|authorization)$`)

// IsSecret tells whether a setting holds a secret.
func IsSecret(key string) bool { return secretKey.MatchString(key) }

// describe records every setting, its value and where it came from. file reads only the
// configuration file; merged is the full configuration.
func describe(merged, file *viper.Viper) []Setting {
	keys := merged.AllKeys()
	slices.Sort(keys)
	settings := make([]Setting, 0, len(keys))
	for _, key := range keys {
		env := strings.ToUpper(envVarPrefix + "_" + strings.ReplaceAll(key, ".", "_"))
		setting := Setting{Key: key, Env: env, Source: SourceDefault, Secret: IsSecret(key)}
		if _, ok := os.LookupEnv(env); ok {
			setting.Source = SourceEnvironment
		} else if file != nil && file.IsSet(key) {
			setting.Source = SourceFile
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
