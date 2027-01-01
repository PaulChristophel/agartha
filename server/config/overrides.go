package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/spf13/viper"
)

// editable lists the settings that superusers can change on the administration page. They take
// effect at once, without a restart. A value in the configuration file or an environment variable
// wins over what is stored, so that the operators of a deployment can fix a setting for good.
// Settings that Agartha needs before it reaches the database, or that decide who can sign in or
// read secrets, stay in the configuration. So does cleanup.audit_days, because someone could hide what
// they did by shortening it.
var editable = []string{
	"alerts.channel",
	"alerts.conformity",
	"alerts.failures",
	"alerts.new_keys",
	"alerts.quiet_days",
	"api_tokens.default_days",
	"api_tokens.max_days",
	"auth.max_failed_sign_ins",
	"auth.require_two_factor",
	"cleanup.events_days",
	"cleanup.jobs_days",
	"conformity.refresh_hours",
	"notifications.channels",
	"notifications.email.from",
	"notifications.email.password",
	"notifications.email.security",
	"notifications.email.server",
	"notifications.email.username",
	"notifications.url",
	"playbooks.galaxy_server",
	"playbooks.pip_index",
	"updates.check",
}

// IsEditable tells whether superusers can change a setting on the administration page.
func IsEditable(key string) bool { return slices.Contains(editable, key) }

// file is the configuration file alone, as InitConfig found it.
var file *viper.Viper

// current is the configuration with the stored overrides, which can change while Agartha runs.
var current atomic.Pointer[Config]

// Current returns the configuration as it is now. Read it again for each use, because superusers
// can change editable settings while Agartha runs.
func Current() Config {
	if c := current.Load(); c != nil {
		return *c
	}
	return *NewConfig()
}

var (
	subscribersMutex sync.Mutex
	subscribers      []func(Config)
)

// Subscribe calls fn after each change of the configuration.
func Subscribe(fn func(Config)) {
	subscribersMutex.Lock()
	defer subscribersMutex.Unlock()
	subscribers = append(subscribers, fn)
}

// Locked tells where a setting is fixed by the operators: environment or file. It is empty if
// superusers can change the setting.
func Locked(key string) string {
	if _, ok := os.LookupEnv(EnvName(key)); ok {
		return SourceEnvironment
	}
	if file != nil && file.IsSet(key) {
		return SourceFile
	}
	return ""
}

// EnvName is the environment variable that sets a setting.
func EnvName(key string) string {
	return strings.ToUpper(envVarPrefix + "_" + strings.ReplaceAll(key, ".", "_"))
}

// Preview returns the configuration that the overrides would make, or why they can't be used.
func Preview(overrides map[string]any) (Config, error) {
	for key := range overrides {
		if !IsEditable(key) {
			return Config{}, fmt.Errorf("%s can only be changed in the configuration", key)
		}
	}
	v, err := load(overrides)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := v.Unmarshal(&c); err != nil {
		return Config{}, fmt.Errorf("the stored settings can't be read: %w", err)
	}
	return c, c.validateEditable()
}

// validateEditable checks the parts of the configuration that superusers can change.
func (c Config) validateEditable() error {
	var errs []error
	if c.Auth.MaxFailedSignIns < 0 {
		errs = append(errs, errors.New("auth.max_failed_sign_ins must be 0, which turns the limit off, or more"))
	}
	errs = append(errs, c.Auth.validateTwoFactor(c.Credentials), c.Notifications.validate(), c.Alerts.validate(c.Notifications.Channels), c.Cleanup.validate(c.Alerts), c.APITokens.validate(), c.Conformity.validate(), c.Playbooks.validateMirrors())
	return errors.Join(errs...)
}

// Ignored is a stored override that Agartha doesn't use, and why.
type Ignored struct {
	Key    string
	Reason string
}

// Apply makes the stored overrides take effect. Overrides of settings that aren't editable any
// more, and groups of overrides that don't fit with the configuration, such as a default lifetime
// of tokens above a maximum that the file now sets, are left out rather than keeping Agartha from
// starting. Apply returns those it left out.
func Apply(overrides map[string]any) ([]Ignored, error) {
	var ignored []Ignored
	used := map[string]any{}
	for key, value := range overrides {
		if IsEditable(key) {
			used[key] = value
		} else {
			ignored = append(ignored, Ignored{Key: key, Reason: "can no longer be changed on the administration page"})
		}
	}
	c, err := Preview(used)
	if err != nil {
		// Leave out a group at a time, so that a bad channel doesn't undo the limits of tokens.
		for _, group := range groups(used) {
			without := maps.Clone(used)
			for key := range used {
				if groupOf(key) == group {
					delete(without, key)
				}
			}
			if _, alone := Preview(without); alone == nil {
				for key := range used {
					if groupOf(key) == group {
						ignored = append(ignored, Ignored{Key: key, Reason: err.Error()})
					}
				}
				used = without
				break
			}
		}
		if c, err = Preview(used); err != nil {
			for key := range used {
				ignored = append(ignored, Ignored{Key: key, Reason: err.Error()})
			}
			used = nil
			if c, err = Preview(nil); err != nil {
				return ignored, err
			}
		}
	}
	slices.SortFunc(ignored, func(a, b Ignored) int { return strings.Compare(a.Key, b.Key) })

	v, err := load(used)
	if err != nil {
		return ignored, err
	}
	reasons := map[string]string{}
	for _, item := range ignored {
		reasons[item.Key] = item.Reason
	}
	settings := describe(v, file, storedKeys(overrides, reasons))
	settingsMutex.Lock()
	Settings = settings
	settingsMutex.Unlock()

	current.Store(&c)
	AgarthaConfig = &c
	subscribersMutex.Lock()
	notify := slices.Clone(subscribers)
	subscribersMutex.Unlock()
	for _, fn := range notify {
		fn(c)
	}
	return ignored, nil
}

func storedKeys(overrides map[string]any, reasons map[string]string) map[string]string {
	stored := make(map[string]string, len(overrides))
	for key := range overrides {
		stored[key] = reasons[key]
	}
	return stored
}

func groupOf(key string) string {
	group, _, _ := strings.Cut(key, ".")
	return group
}

func groups(overrides map[string]any) []string {
	var found []string
	for key := range overrides {
		if group := groupOf(key); !slices.Contains(found, group) {
			found = append(found, group)
		}
	}
	slices.Sort(found)
	return found
}

// nest turns dotted keys into the nested maps that viper merges.
func nest(flat map[string]any) map[string]any {
	nested := map[string]any{}
	for key, value := range flat {
		parts := strings.Split(key, ".")
		level := nested
		for _, part := range parts[:len(parts)-1] {
			next, ok := level[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				level[part] = next
			}
			level = next
		}
		level[parts[len(parts)-1]] = value
	}
	return nested
}
