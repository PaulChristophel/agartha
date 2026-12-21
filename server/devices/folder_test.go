package devices

import (
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestParseFiles(t *testing.T) {
	files := map[string][]byte{
		"prod/hosts":                       []byte("[pis]\npi1 color=red size=1\npi2\n[all:vars]\nport=1\n"),
		"prod/group_vars/all.yml":          []byte("port: 2\nzone: a\n"),
		"prod/group_vars/pis/main.yml":     []byte("color: blue\nansible_ssh_private_key_file: ~/.ssh/pis\n"),
		"prod/group_vars/pis/vault.yml":    []byte("$ANSIBLE_VAULT;1.1;AES256\n6162"),
		"prod/group_vars/pis/notes.md":     []byte("# no: [yaml"),
		"prod/group_vars/unknown.yml":      []byte("a: 1\n"),
		"prod/host_vars/pi1.yml":           []byte("---\nsize: 3\nansible_host: 192.0.2.1\nansible_password: x\ntoken: !vault abc\n"),
		"prod/host_vars/pi2/.hidden.yml":   []byte("x: 1\n"),
		"prod/host_vars/pi2.example.yml":   []byte("x: 1\n"),
		"prod/host_vars/pi2":               nil,
		"prod/group_vars/other/unread.yml": []byte("["),
	}
	list, warnings, err := ParseFiles("prod/hosts", files)
	require.NoError(t, err)
	require.Equal(t, map[string]any{"port": 2, "zone": "a"}, list.Variables)
	require.Equal(t, []model.DeviceGroup{{Name: "pis", Variables: map[string]any{"color": "blue", "ansible_ssh_private_key_file": "~/.ssh/pis"}}}, list.Groups)
	require.Equal(t, []model.Device{
		{Name: "pi1", Address: "192.0.2.1", Groups: []string{"pis"}, Variables: map[string]any{"color": "red", "size": 3}},
		{Name: "pi2", Groups: []string{"pis"}},
	}, list.Devices)
	require.Len(t, warnings, 3)
	require.Contains(t, warnings[0], "vault.yml")
	require.Equal(t, []string{"~/.ssh/pis"}, KeyFiles(list))
	RemoveKeyFiles(&list)
	require.Empty(t, KeyFiles(list))

	_, _, err = ParseFiles("gone", files)
	require.ErrorContains(t, err, `no file "gone"`)
	_, _, err = ParseFiles("a", map[string][]byte{"a": []byte("#!/usr/bin/python\n")})
	require.ErrorContains(t, err, "is a script")
	_, _, err = ParseFiles("a", map[string][]byte{"a": []byte("[web\nx\n")})
	require.ErrorContains(t, err, `line 1: a bracket is missing in "[web"`)
	_, _, err = ParseFiles("a", map[string][]byte{"a": []byte("[web]\nx\n"), "group_vars/web.yml": []byte("- a\n")})
	require.ErrorContains(t, err, "group_vars/web.yml: line 1")
}

func TestInventoryPaths(t *testing.T) {
	for name, expected := range map[string][2]bool{
		"hosts": {true, true}, "inventory/prod.yml": {true, true}, "site.yml": {true, false}, "README.md": {false, false},
		"inventory/group_vars/all.yml": {false, true}, "roles/x/hosts": {false, true}, ".github/hosts.yml": {false, true},
	} {
		require.Equal(t, expected, [2]bool{MayBeInventory(name), Likely(name)}, name)
	}
	require.True(t, Belongs("hosts", "group_vars/all.yml"))
	require.True(t, Belongs("a/hosts", "a/host_vars/x"))
	require.False(t, Belongs("a/hosts", "group_vars/all.yml"))
}

func TestKeepTrust(t *testing.T) {
	before := &model.DeviceList{Devices: []model.Device{{Name: "a", HostKeys: []string{"k"}}, {Name: "b", Address: "b1", HostKeys: []string{"k"}}}}
	list := model.DeviceList{Devices: []model.Device{{Name: "a"}, {Name: "b", Address: "b2"}, {Name: "c"}}}
	KeepTrust(&list, before)
	require.Equal(t, []string{"k"}, list.Devices[0].HostKeys)
	require.Empty(t, list.Devices[1].HostKeys)
	require.Empty(t, WithoutTrust(before).Devices[0].HostKeys)
	require.NotEmpty(t, before.Devices[0].HostKeys)
}
