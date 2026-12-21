// Package devices checks lists of devices that Ansible manages without a Salt minion, and turns them
// into Ansible inventories and back.
package devices

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"golang.org/x/crypto/ssh"
)

const (
	// MaxDevices keeps the job that Salt sends to the runner small enough.
	MaxDevices = 2000
	maxSize    = 1 << 20
	maxKeys    = 10
)

var (
	// Names are part of host patterns, where most other characters have a meaning.
	name = regexp.MustCompile(`^\w[\w.-]{0,254}$`)
	// SSH would take a dash at the start for an option.
	address  = regexp.MustCompile(`^[\w:][\w.:%-]{0,254}$`)
	user     = regexp.MustCompile(`^[^\s\-\pC][^\s\pC]{0,254}$`)
	variable = regexp.MustCompile(`^[A-Za-z_]\w{0,99}$`)
	password = regexp.MustCompile(`^ansible_(\w+_)?(pass|password|passphrase|private_key)$`)
	// Runner is what the ID of a minion looks like. Lists of minions are no runner.
	runner = regexp.MustCompile(`^[^\s,*?\[\]\pC]{1,255}$`)
)

// ValidRunner tells whether a text can be the ID of a single minion.
func ValidRunner(id string) bool { return runner.MatchString(id) }

// Validate returns what is wrong with a list, or an empty text. It sorts out the host keys.
func Validate(list *model.DeviceList) string {
	if len(list.Devices) == 0 {
		return "At least one device is required."
	}
	if len(list.Devices) > MaxDevices {
		return fmt.Sprintf("An inventory can hold at most %d devices.", MaxDevices)
	}
	if problem := checkVariables(list.Variables); problem != "" {
		return "Variables of all devices: " + problem
	}
	seen := map[string]bool{}
	for i := range list.Devices {
		device := &list.Devices[i]
		if !name.MatchString(device.Name) {
			return fmt.Sprintf("%q is no valid device name: use letters, digits, dots, dashes and underscores.", device.Name)
		}
		if seen[device.Name] {
			return fmt.Sprintf("There are two devices called %s.", device.Name)
		}
		seen[device.Name] = true
		if problem := checkDevice(device); problem != "" {
			return device.Name + ": " + problem
		}
	}
	if problem := checkGroups(*list, seen); problem != "" {
		return problem
	}
	if encoded, err := json.Marshal(list); err != nil || len(encoded) > maxSize {
		return "The inventory is larger than 1 MB."
	}
	return ""
}

func checkDevice(device *model.Device) string {
	switch {
	case device.Address != "" && !address.MatchString(device.Address):
		return "The address must be a host name or an IP address."
	case device.Port < 0 || device.Port > 65535:
		return "The port must be between 1 and 65535."
	case device.User != "" && !user.MatchString(device.User):
		return "The user is not valid."
	case len(device.HostKeys) > maxKeys:
		return fmt.Sprintf("At most %d host keys are possible.", maxKeys)
	}
	for _, group := range device.Groups {
		if problem := checkGroupName(group); problem != "" {
			return problem
		}
	}
	for i, text := range device.HostKeys {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(text))
		if err != nil {
			return "A host key can't be read."
		}
		device.HostKeys[i] = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	}
	return checkVariables(device.Variables)
}

func checkGroupName(group string) string {
	switch {
	case !name.MatchString(group):
		return fmt.Sprintf("%q is no valid group name: use letters, digits, dots, dashes and underscores.", group)
	case group == "all" || group == "ungrouped":
		return "Ansible has a group " + group + " of its own."
	}
	return ""
}

func checkVariables(variables map[string]any) string {
	for _, key := range slices.Sorted(maps.Keys(variables)) {
		switch {
		case !variable.MatchString(key):
			return fmt.Sprintf("%q is no valid variable name: use letters, digits and underscores, not first a digit.", key)
		case strings.HasPrefix(key, "agartha_"):
			return "Variable names starting with agartha_ are reserved."
		case secret(key, variables[key]):
			return key + " would be readable for everyone who sees the inventory. Put it in a credential."
		}
	}
	return ""
}

// secret tells whether a variable holds a password of Ansible's own, rather than a reference to one.
func secret(key string, value any) bool {
	text, isText := value.(string)
	return password.MatchString(key) && value != nil && (!isText || (text != "" && !strings.Contains(text, "{{")))
}

func checkGroups(list model.DeviceList, hosts map[string]bool) string {
	children := map[string][]string{}
	for _, device := range list.Devices {
		for _, group := range device.Groups {
			if hosts[group] {
				return fmt.Sprintf("%s is the name of both a device and a group.", group)
			}
		}
	}
	for _, group := range list.Groups {
		if problem := checkGroupName(group.Name); problem != "" {
			return problem
		}
		if hosts[group.Name] {
			return fmt.Sprintf("%s is the name of both a device and a group.", group.Name)
		}
		if _, twice := children[group.Name]; twice {
			return fmt.Sprintf("The group %s is there twice.", group.Name)
		}
		for _, child := range group.Children {
			if problem := checkGroupName(child); problem != "" {
				return group.Name + ": " + problem
			}
			if hosts[child] {
				return fmt.Sprintf("%s is the name of both a device and a group.", child)
			}
		}
		if problem := checkVariables(group.Variables); problem != "" {
			return "Group " + group.Name + ": " + problem
		}
		children[group.Name] = group.Children
	}
	// 1 is a group whose children are being looked at, and 2 one that is done.
	state := map[string]int{}
	var loops func(string) bool
	loops = func(group string) bool {
		if state[group] != 0 {
			return state[group] == 1
		}
		state[group] = 1
		if slices.ContainsFunc(children[group], loops) {
			return true
		}
		state[group] = 2
		return false
	}
	for _, group := range list.Groups {
		if loops(group.Name) {
			return fmt.Sprintf("The group %s contains itself.", group.Name)
		}
	}
	return ""
}

// Inventory returns the list as Ansible reads it from a JSON file.
func Inventory(list model.DeviceList) map[string]any {
	hosts, groups := map[string]any{}, map[string]map[string]any{}
	group := func(name string) map[string]any {
		if groups[name] == nil {
			groups[name] = map[string]any{"hosts": map[string]any{}, "children": map[string]any{}}
		}
		return groups[name]
	}
	for _, device := range list.Devices {
		variables := maps.Clone(device.Variables)
		if variables == nil {
			variables = map[string]any{}
		}
		if device.Address != "" {
			variables["ansible_host"] = device.Address
		}
		if device.Port != 0 {
			variables["ansible_port"] = device.Port
		}
		if device.User != "" {
			variables["ansible_user"] = device.User
		}
		hosts[device.Name] = variables
		for _, name := range device.Groups {
			group(name)["hosts"].(map[string]any)[device.Name] = map[string]any{}
		}
	}
	for _, item := range list.Groups {
		stored := group(item.Name)
		if len(item.Variables) > 0 {
			stored["vars"] = item.Variables
		}
		for _, child := range item.Children {
			stored["children"].(map[string]any)[child] = map[string]any{}
		}
	}
	variables := maps.Clone(list.Variables)
	if variables == nil {
		variables = map[string]any{}
	}
	return map[string]any{"all": map[string]any{"hosts": hosts, "vars": variables, "children": groups}}
}

// HostKeys returns the trusted keys by device.
func HostKeys(list model.DeviceList) map[string][]string {
	keys := map[string][]string{}
	for _, device := range list.Devices {
		if len(device.HostKeys) > 0 {
			keys[device.Name] = device.HostKeys
		}
	}
	return keys
}
