package devices

import (
	"fmt"
	"path"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gopkg.in/yaml.v3"
)

var (
	// other holds folders of Ansible projects that have no inventories.
	other      = []string{"group_vars", "host_vars", "roles", "tasks", "handlers", "templates", "files", "vars", "defaults", "meta", "library", "collections", "molecule"}
	extensions = []string{"", ".ini", ".yml", ".yaml", ".json", ".inv", ".hosts", ".inventory"}
)

// MayBeInventory tells whether a file in a repository can be an inventory, going by its path.
func MayBeInventory(name string) bool {
	parts := strings.Split(name, "/")
	return !slices.ContainsFunc(parts, func(part string) bool { return strings.HasPrefix(part, ".") }) &&
		!slices.ContainsFunc(parts[:len(parts)-1], func(part string) bool { return slices.Contains(other, part) }) &&
		slices.Contains(extensions, strings.ToLower(path.Ext(name)))
}

// Likely tells whether the path of a file says that it is an inventory.
func Likely(name string) bool {
	name = strings.ToLower(name)
	return strings.Contains(name, "inventor") || strings.Contains(path.Base(name), "hosts")
}

// Belongs tells whether Ansible reads a file together with an inventory: the inventory itself, and the
// variables of its groups and hosts next to it.
func Belongs(inventory, name string) bool {
	if name == inventory {
		return true
	}
	folder := path.Dir(inventory)
	return strings.HasPrefix(name, path.Join(folder, "group_vars")+"/") || strings.HasPrefix(name, path.Join(folder, "host_vars")+"/")
}

// ParseFiles reads an inventory with the variables next to it.
func ParseFiles(inventory string, files map[string][]byte) (model.DeviceList, []string, error) {
	text, found := files[inventory]
	if !found {
		return model.DeviceList{}, nil, fmt.Errorf("the repository has no file %q", inventory)
	}
	if strings.HasPrefix(string(text), "#!") {
		return model.DeviceList{}, nil, fmt.Errorf("%s is a script, which Agartha doesn't run", inventory)
	}
	names := []string{}
	for name := range files {
		if name != inventory {
			names = append(names, name)
		}
	}
	// Ansible reads them in this order too, and later ones win.
	slices.Sort(names)
	return parse(string(text), func(p *parser) error {
		folder := path.Dir(inventory)
		for _, name := range names {
			group, isGroup := variablesOf(path.Join(folder, "group_vars"), name)
			host, isHost := variablesOf(path.Join(folder, "host_vars"), name)
			_, known := p.groups[group]
			switch {
			case isGroup && (known || group == "all"):
			case isHost && p.devices[host] != nil:
			default:
				continue
			}
			if strings.HasPrefix(string(files[name]), "$ANSIBLE_VAULT") {
				p.warn("Left out %s, which Ansible Vault encrypted. Put its variables in a credential.", name)
				continue
			}
			var document yaml.Node
			err := yaml.Unmarshal(files[name], &document)
			if err == nil && len(document.Content) > 0 {
				if isGroup {
					err = p.variables(document.Content[0], "the group "+group, func(key string, value any) { p.setGroup(group, key, value) })
				} else {
					err = p.deviceVariables(host, document.Content[0])
				}
			}
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		return nil
	})
}

// variablesOf returns whose variables a file in such a folder holds: group_vars/web.yml and
// group_vars/web/anything.yml are for web.
func variablesOf(folder, name string) (string, bool) {
	rest, found := strings.CutPrefix(name, folder+"/")
	if !found || strings.Contains("/"+rest, "/.") {
		return "", false
	}
	if extension := path.Ext(rest); extension != "" && slices.Contains([]string{".yml", ".yaml", ".json"}, extension) {
		rest = strings.TrimSuffix(rest, extension)
	} else if strings.Contains(rest, "/") && extension != "" {
		return "", false
	}
	owner, _, _ := strings.Cut(rest, "/")
	return owner, true
}

var keyFiles = []string{"ansible_ssh_private_key_file", "ansible_private_key_file"}

func eachVariables(list *model.DeviceList, visit func(map[string]any)) {
	visit(list.Variables)
	for i := range list.Devices {
		visit(list.Devices[i].Variables)
	}
	for i := range list.Groups {
		visit(list.Groups[i].Variables)
	}
}

// KeyFiles returns the paths of SSH keys that a list names, which are files on the runner.
func KeyFiles(list model.DeviceList) []string {
	paths := []string{}
	eachVariables(&list, func(variables map[string]any) {
		for _, name := range keyFiles {
			if value := variables[name]; value != nil && value != "" {
				paths = append(paths, fmt.Sprint(value))
			}
		}
	})
	slices.Sort(paths)
	return slices.Compact(paths)
}

// RemoveKeyFiles takes these paths out of a list, so that runs use SSH keys from credentials.
func RemoveKeyFiles(list *model.DeviceList) {
	eachVariables(list, func(variables map[string]any) {
		for _, name := range keyFiles {
			delete(variables, name)
		}
	})
}

// KeepTrust copies the trusted SSH keys of devices that still have the same address.
func KeepTrust(list *model.DeviceList, before *model.DeviceList) {
	if before == nil {
		return
	}
	known := map[string]model.Device{}
	for _, device := range before.Devices {
		known[device.Name] = device
	}
	for i := range list.Devices {
		device := &list.Devices[i]
		if old, found := known[device.Name]; found && old.Address == device.Address && old.Port == device.Port {
			device.HostKeys = old.HostKeys
		}
	}
}

// WithoutTrust returns a copy of a list without the trusted SSH keys.
func WithoutTrust(list *model.DeviceList) *model.DeviceList {
	if list == nil {
		return nil
	}
	short := *list
	short.Devices = slices.Clone(list.Devices)
	for i := range short.Devices {
		short.Devices[i].HostKeys = nil
	}
	return &short
}
