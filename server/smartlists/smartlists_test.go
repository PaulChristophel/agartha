package smartlists

import (
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestMatch(t *testing.T) {
	for pattern, values := range map[string]map[string]bool{
		"pi-*":         {"pi-1": true, "pi-": true, "xpi-1": false},
		"*python*":     {"/usr/bin/python3": true, "/bin/sh": false},
		"arm??":        {"armv7": true, "armv7l": false},
		"pi[0-9]":      {"pi3": true, "pia": false},
		"pi[!0-9]":     {"pia": true, "pi3": false},
		"a.b":          {"a.b": true, "axb": false},
		"192.0.2.*":    {"192.0.2.10": true, "192.0.20.1": false},
		"":             {"": true, "x": false},
		`we\ird(stuff`: {`we\ird(stuff`: true},
	} {
		for value, want := range values {
			require.Equal(t, want, match(pattern, value), "%q ~ %q", pattern, value)
		}
	}
	require.False(t, validPattern("pi["))
	require.False(t, validPattern("pi[]"))
}

func TestValidate(t *testing.T) {
	require.Empty(t, Validate(model.SmartFilter{Names: []string{"pi-*"}, Facts: []model.Condition{{Key: "ansible_default_ipv4.address", Value: "10.*"}}}))
	require.NotEmpty(t, Validate(model.SmartFilter{Names: []string{"pi["}}))
	require.NotEmpty(t, Validate(model.SmartFilter{Variables: []model.Condition{{Key: "bad key", Value: "x"}}}))
	require.NotEmpty(t, Validate(model.SmartFilter{Groups: []string{""}}))
}

func TestMatches(t *testing.T) {
	list := model.DeviceList{
		Variables: map[string]any{"site": "campus", "port": float64(22)},
		Groups: []model.DeviceGroup{
			{Name: "lobby", Variables: map[string]any{"site": "lobby"}},
			{Name: "displays", Children: []string{"lobby"}},
			{Name: "everything", Children: []string{"displays"}},
		},
		Devices: []model.Device{
			{Name: "pi-1", Groups: []string{"lobby"}},
			{Name: "pi-2", Variables: map[string]any{"site": "lab"}},
		},
	}
	ancestors := ancestorsOf(list.Groups)
	require.Equal(t, []string{"displays", "everything"}, ancestors["lobby"])
	facts := map[string]any{"ansible_architecture": "aarch64", "ansible_default_ipv4": map[string]any{"address": "10.0.0.5"}, "ansible_memtotal_mb": float64(3906)}
	found := func(filter model.SmartFilter) []string {
		var names []string
		for _, device := range list.Devices {
			if matches(filter, list, device, ancestors, facts) {
				names = append(names, device.Name)
			}
		}
		return names
	}
	require.Equal(t, []string{"pi-1", "pi-2"}, found(model.SmartFilter{}))
	require.Equal(t, []string{"pi-2"}, found(model.SmartFilter{Names: []string{"*-2", "x*"}}))
	// Through child groups.
	require.Equal(t, []string{"pi-1"}, found(model.SmartFilter{Groups: []string{"everything"}}))
	// Group variables win over the list's, and the device's own over both.
	require.Equal(t, []string{"pi-1"}, found(model.SmartFilter{Variables: []model.Condition{{Key: "site", Value: "lobby"}}}))
	require.Equal(t, []string{"pi-2"}, found(model.SmartFilter{Variables: []model.Condition{{Key: "site", Value: "la*"}}}))
	require.Empty(t, found(model.SmartFilter{Variables: []model.Condition{{Key: "site", Value: "campus"}}}))
	require.Equal(t, []string{"pi-1", "pi-2"}, found(model.SmartFilter{Variables: []model.Condition{{Key: "port", Value: "22"}}}))
	require.Empty(t, found(model.SmartFilter{Variables: []model.Condition{{Key: "missing", Value: "*"}}}))
	// Facts, nested and without their prefix.
	require.Len(t, found(model.SmartFilter{Facts: []model.Condition{{Key: "default_ipv4.address", Value: "10.*"}, {Key: "ansible_memtotal_mb", Value: "3906"}}}), 2)
	require.Empty(t, found(model.SmartFilter{Facts: []model.Condition{{Key: "ansible_architecture", Value: "x86*"}}}))
	require.Empty(t, matchesWithoutFacts(list, ancestors))
}

func matchesWithoutFacts(list model.DeviceList, ancestors map[string][]string) []string {
	var names []string
	for _, device := range list.Devices {
		if matches(model.SmartFilter{Facts: []model.Condition{{Key: "ansible_architecture", Value: "*"}}}, list, device, ancestors, nil) {
			names = append(names, device.Name)
		}
	}
	return names
}

func TestSlugOf(t *testing.T) {
	taken := map[string]bool{}
	require.Equal(t, "list_lobby_displays", slugOf(model.Inventory{ID: 3, Name: "Lobby displays!"}, taken))
	require.Equal(t, "list_lobby_displays_4", slugOf(model.Inventory{ID: 4, Name: "lobby-displays"}, taken))
}

func TestNormalize(t *testing.T) {
	filter := model.SmartFilter{Names: []string{"a"}}
	Normalize(&filter)
	require.Equal(t, model.SmartFilter{Sources: []uint{}, Names: []string{"a"}, Groups: []string{}, Variables: []model.Condition{}, Facts: []model.Condition{}}, filter)
}
