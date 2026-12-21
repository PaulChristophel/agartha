package devices

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckPlugin(t *testing.T) {
	for config, expected := range map[string]string{
		"plugin: netbox.netbox.nb_inventory\napi_endpoint: https://n\ntoken: \"{{ lookup('env', 'T') }}\"": "netbox.netbox.nb_inventory.yml",
		"---\nplugin: community.docker.docker_containers\n":                                                "docker.yml",
		"plugin: x.y.z\nuse_token: true\nsecret:\ngroups: {web: \"'web' in name\"}":                        "x.y.z.yml",
	} {
		_, file, err := CheckPlugin(config)
		require.NoError(t, err)
		require.Equal(t, expected, file)
	}
	for config, problem := range map[string]string{
		"": "must have options", "[pis]\npi1": "must have options", "a: b": "names no plugin", "plugin: ../x": "names no plugin", "plugin: [": "not valid YAML",
		"plugin: a.b.c\napi_token: abc":              "api_token would be readable",
		"plugin: a.b.c\nx: [{Vault_Password: abc}]":  "Vault_Password would be readable",
		"plugin: a.b.c\naws_secret_access_key: 1234": "aws_secret_access_key",
		"plugin: a.b.c\nkey: !vault |\n  $ANSIBLE":   "Vault can't be used",
	} {
		_, _, err := CheckPlugin(config)
		require.ErrorContains(t, err, problem, config)
	}
	require.Empty(t, CheckPatterns([]string{"net_*", "site"}))
	require.NotEmpty(t, CheckPatterns([]string{"a b"}))
	require.NotEmpty(t, CheckPatterns([]string{"[a"}))
}

func TestParseFound(t *testing.T) {
	list, warnings, err := ParseFound([]byte(`{
		"_meta": {"profile": "inventory_legacy", "hostvars": {
			"pi 1": {"ansible_host": "192.0.2.1", "site": "lab", "note": "{{ lookup('pipe', 'id') }}", "deep": {"a": ["{% x %}"]}, "bad-name": 1, "agartha_run": "x"},
			"pi2": {"ansible_host": "{{ evil }}", "ansible_user": "{{ evil }}"}
		}},
		"all": {"children": ["ungrouped", "role_pi"]},
		"role_pi": {"hosts": ["pi 1", "pi2"], "vars": {"motd": "{# x #}"}}
	}`))
	require.NoError(t, err)
	require.Equal(t, "pi-1", list.Devices[0].Name)
	require.Equal(t, "192.0.2.1", list.Devices[0].Address)
	require.Equal(t, map[string]any{"site": "lab"}, list.Devices[0].Variables)
	require.Equal(t, []string{"role_pi"}, list.Devices[0].Groups)
	require.Empty(t, list.Devices[1].Address+list.Devices[1].User)
	require.Nil(t, list.Devices[1].Variables)
	require.Contains(t, warnings[0], "agartha_run, bad-name")
	require.Contains(t, warnings[1], "ansible_host, ansible_user, deep, motd, note")

	_, _, err = ParseFound([]byte(`{"_meta": {"hostvars": {}}, "all": {"children": ["ungrouped"]}}`))
	require.ErrorContains(t, err, "no devices")
}
