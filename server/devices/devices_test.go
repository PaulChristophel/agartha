package devices

import (
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPDcXVtKKXcmoM2Sg8zcHHVbFhfC0eNPFyx0HT0N0rLi"

func TestValidate(t *testing.T) {
	good := func() model.DeviceList {
		return model.DeviceList{
			Devices: []model.Device{{Name: "pi-1", Address: "fe80::1%eth0", Port: 2222, User: "pi", Groups: []string{"pis"}, HostKeys: []string{hostKey + " comment\n"}}},
			Groups:  []model.DeviceGroup{{Name: "site", Children: []string{"pis"}}},
		}
	}
	list := good()
	require.Empty(t, Validate(&list))
	require.Equal(t, []string{hostKey}, list.Devices[0].HostKeys)

	for problem, change := range map[string]func(*model.DeviceList){
		"At least one device":    func(l *model.DeviceList) { l.Devices = nil },
		"no valid device name":   func(l *model.DeviceList) { l.Devices[0].Name = "a b" },
		"two devices":            func(l *model.DeviceList) { l.Devices = append(l.Devices, l.Devices[0]) },
		"The address must":       func(l *model.DeviceList) { l.Devices[0].Address = "-oProxyCommand=x" },
		"The port must":          func(l *model.DeviceList) { l.Devices[0].Port = 70000 },
		"The user is not valid":  func(l *model.DeviceList) { l.Devices[0].User = "-x" },
		"host key can't be read": func(l *model.DeviceList) { l.Devices[0].HostKeys = []string{"x"} },
		"group all of its own":   func(l *model.DeviceList) { l.Devices[0].Groups = []string{"all"} },
		"both a device and":      func(l *model.DeviceList) { l.Devices[0].Groups = []string{"pi-1"} },
		"contains itself": func(l *model.DeviceList) {
			l.Groups = append(l.Groups, model.DeviceGroup{Name: "pis", Children: []string{"site"}})
		},
		"no valid variable name": func(l *model.DeviceList) { l.Variables = map[string]any{"a-b": 1} },
		"Put it in a credential": func(l *model.DeviceList) { l.Groups[0].Variables = map[string]any{"ansible_become_pass": "x"} },
	} {
		list := good()
		change(&list)
		require.Contains(t, Validate(&list), problem)
	}
	list = good()
	list.Variables = map[string]any{"ansible_password": "{{ device_password }}"}
	require.Empty(t, Validate(&list))
}

func TestInventory(t *testing.T) {
	require.Equal(t, map[string]any{"all": map[string]any{
		"hosts": map[string]any{
			"a": map[string]any{"ansible_host": "192.0.2.1", "ansible_port": 2222, "ansible_user": "pi", "x": 1},
			"b": map[string]any{},
		},
		"vars": map[string]any{"y": 2},
		"children": map[string]map[string]any{
			"pis":  {"hosts": map[string]any{"a": map[string]any{}}, "children": map[string]any{}},
			"site": {"hosts": map[string]any{}, "children": map[string]any{"pis": map[string]any{}}, "vars": map[string]any{"z": 3}},
		},
	}}, Inventory(model.DeviceList{
		Devices: []model.Device{
			{Name: "a", Address: "192.0.2.1", Port: 2222, User: "pi", Groups: []string{"pis"}, Variables: map[string]any{"x": 1}},
			{Name: "b"},
		},
		Groups:    []model.DeviceGroup{{Name: "site", Children: []string{"pis"}, Variables: map[string]any{"z": 3}}},
		Variables: map[string]any{"y": 2},
	}))
}

func TestParse(t *testing.T) {
	want := model.DeviceList{
		Devices: []model.Device{
			{Name: "gate"},
			{Name: "pi-01", Address: "192.0.2.1", Port: 2222, User: "pi", Groups: []string{"pis"}, Variables: map[string]any{"room": "a b"}},
			{Name: "pi-02", User: "pi", Groups: []string{"pis"}},
		},
		Groups: []model.DeviceGroup{
			{Name: "pis", Variables: map[string]any{"fast": true}},
			{Name: "site", Children: []string{"pis"}},
		},
		Variables: map[string]any{"code": "007"},
	}
	for format, text := range map[string]string{
		"INI": `
gate
[pis]
pi-[01:02] ansible_user=pi   # both
pi-01 ansible_host=192.0.2.1 ansible_ssh_port=2222 room="a b"
[pis:vars]
fast = True
ansible_password=x
[site:children]
pis
[all:vars]
code=007
`,
		"YAML": `
all:
  hosts:
    gate:
  vars: {code: "007"}
  children:
    pis:
      hosts:
        pi-[01:02]: {ansible_user: pi}
        pi-01: {ansible_host: 192.0.2.1, ansible_port: 2222, room: a b}
      vars:
        fast: true
        ansible_password: !vault |
          $ANSIBLE_VAULT;1.1;AES256
          00
    site:
      children:
        pis:
`,
		"list": `{
  "_meta": {"hostvars": {
    "pi-01": {"ansible_host": "192.0.2.1", "ansible_port": 2222, "ansible_user": "pi", "room": "a b"},
    "pi-02": {"ansible_user": "pi"}}},
  "all": {"children": ["ungrouped", "site"], "vars": {"code": "007"}},
  "ungrouped": {"hosts": ["gate"]},
  "pis": {"hosts": ["pi-01", "pi-02"], "vars": {"fast": true, "ansible_password": "x"}},
  "site": {"children": ["pis"]}
}`,
	} {
		t.Run(format, func(t *testing.T) {
			list, warnings, err := Parse(text)
			require.NoError(t, err)
			require.ElementsMatch(t, want.Groups, list.Groups)
			list.Groups = want.Groups
			require.Equal(t, want, list)
			require.Len(t, warnings, 1)
			require.Contains(t, warnings[0], "Left out ansible_password of the group pis")
			require.Empty(t, Validate(&list))
		})
	}
}

func TestParseChangesNames(t *testing.T) {
	list, warnings, err := Parse("fe80::1\nswitch:2022\n")
	require.NoError(t, err)
	require.Equal(t, []model.Device{{Name: "fe80-1", Address: "fe80::1"}, {Name: "switch", Port: 2022}}, list.Devices)
	require.Len(t, warnings, 1)
}

func TestParseRefuses(t *testing.T) {
	for problem, text := range map[string]string{
		"lists no devices":        "",
		"neither hosts, vars nor": "web:\n  foo: 1\n",
		"not valid YAML":          "all:\n  hosts: [\n",
		"more than 2000":          "a[1:100][1:100]",
		"no valid range":          "a[9:1]",
		"quotation mark":          "a x='b",
		"not written as":          "a b",
	} {
		_, _, err := Parse(text)
		require.ErrorContains(t, err, problem)
	}
}
