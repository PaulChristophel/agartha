package devices

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gopkg.in/yaml.v3"
)

const (
	maxConfig   = 64 << 10
	maxPatterns = 100
	maxWarnings = 20
)

var (
	pluginName = regexp.MustCompile(`^\w+(\.\w+)*$`)
	// secretOption matches options whose value should come from the environment.
	secretOption = regexp.MustCompile(`(?i)(^|_)(password|passwd|pass|token|secret|secret_key|access_key|api_key|apikey|private_key)$`)
)

// files names configurations that must not be called like their plugin.
var files = map[string]string{
	"cisco.aci.aci_inventory_system":     "cisco_aci.yml",
	"cisco.meraki.meraki":                "cisco_meraki.yml",
	"cloudscale_ch.cloud.inventory":      "cloudscale.yml",
	"community.docker.docker_containers": "docker.yml",
	"ngine_io.cloudstack.instance":       "cloudstack-instances.yml",
}

// CheckPlugin returns the inventory plugin that a configuration names, and what the file must be called.
func CheckPlugin(config string) (plugin, file string, err error) {
	if len(config) > maxConfig {
		return "", "", errors.New("the configuration is larger than 64 KB")
	}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(config), &document); err != nil {
		return "", "", fmt.Errorf("the configuration is not valid YAML: %w", err)
	}
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return "", "", errors.New("the configuration must have options such as plugin: netbox.netbox.nb_inventory")
	}
	root := document.Content[0]
	if node := field(root, "plugin"); node != nil {
		plugin = node.Value
	}
	switch {
	case !pluginName.MatchString(plugin):
		return "", "", errors.New("the configuration names no plugin, such as plugin: netbox.netbox.nb_inventory")
	case encrypted(root):
		return "", "", errors.New("Ansible Vault can't be used here. Put secrets in a credential") //nolint:staticcheck // Ansible is a name.
	}
	if option := plainSecret(root); option != "" {
		return "", "", fmt.Errorf("%s would be readable for everyone who sees the inventory. Leave it out, and put it in a credential as the environment variable that the plugin reads", option)
	}
	file = files[plugin]
	if file == "" {
		// Plugins that insist on a name accept anything that ends with it.
		file = plugin + ".yml"
	}
	return plugin, file, nil
}

// plainSecret returns the first option that holds a secret itself.
func plainSecret(node *yaml.Node) string {
	if node.Kind != yaml.MappingNode {
		for _, child := range node.Content {
			if option := plainSecret(child); option != "" {
				return option
			}
		}
		return ""
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if secretOption.MatchString(key.Value) && value.Kind == yaml.ScalarNode && value.Tag != "!!null" && value.Tag != "!!bool" &&
			value.Value != "" && !strings.Contains(value.Value, "{{") {
			return key.Value
		}
		if option := plainSecret(value); option != "" {
			return option
		}
	}
	return ""
}

// CheckPatterns returns what is wrong with the patterns of variables to keep, or an empty text.
func CheckPatterns(patterns []string) string {
	if len(patterns) > maxPatterns {
		return fmt.Sprintf("At most %d variables can be named.", maxPatterns)
	}
	for _, pattern := range patterns {
		if _, err := path.Match(pattern, ""); err != nil || pattern == "" || len(pattern) > 100 || strings.ContainsAny(pattern, " \t\n,") {
			return fmt.Sprintf("%q is no name of a variable. Wildcards such as net_* are possible.", pattern)
		}
	}
	return ""
}

// ParseFound reads what an inventory plugin found. The texts come from another system, where anyone
// may have written them, so nothing that Ansible would run as a template is kept.
func ParseFound(inventory []byte) (model.DeviceList, []string, error) {
	list, warnings, err := Parse(string(inventory))
	if err != nil {
		return list, nil, err
	}
	templates, names := map[string]bool{}, map[string]bool{}
	eachVariables(&list, func(variables map[string]any) {
		for _, key := range slices.Collect(maps.Keys(variables)) {
			encoded, _ := json.Marshal(variables[key])
			text := string(encoded)
			switch {
			case strings.Contains(text, "{{") || strings.Contains(text, "{%") || strings.Contains(text, "{#"):
				templates[key] = true
				delete(variables, key)
			case !variable.MatchString(key) || strings.HasPrefix(key, "agartha_"):
				names[key] = true
				delete(variables, key)
			}
		}
	})
	if len(templates) > 0 {
		warnings = append([]string{fmt.Sprintf("Left out values with {{ or {%%, which Ansible would run as templates, from: %s.", some(templates))}, warnings...)
	}
	if len(names) > 0 {
		warnings = append([]string{fmt.Sprintf("Left out variables whose names Ansible can't use: %s.", some(names))}, warnings...)
	}
	for i := range list.Devices {
		if len(list.Devices[i].Variables) == 0 {
			list.Devices[i].Variables = nil
		}
	}
	if len(warnings) > maxWarnings {
		warnings = append(warnings[:maxWarnings:maxWarnings], fmt.Sprintf("There are %d more messages like these.", len(warnings)-maxWarnings))
	}
	if problem := Validate(&list); problem != "" {
		return list, warnings, errors.New(problem)
	}
	return list, warnings, nil
}

func some(names map[string]bool) string {
	sorted := slices.Sorted(maps.Keys(names))
	if len(sorted) > 10 {
		return strings.Join(sorted[:10], ", ") + " and more"
	}
	return strings.Join(sorted, ", ")
}
