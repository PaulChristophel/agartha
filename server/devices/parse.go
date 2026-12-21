package devices

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gopkg.in/yaml.v3"
)

// Parse reads an Ansible inventory: an INI file, a YAML file, or what "ansible-inventory --list"
// prints. It also tells what it left out or changed.
func Parse(text string) (model.DeviceList, []string, error) { return parse(text, nil) }

func parse(text string, more func(*parser) error) (model.DeviceList, []string, error) {
	p := &parser{devices: map[string]*model.Device{}, groups: map[string]*model.DeviceGroup{}, warnings: []string{}}
	var document yaml.Node
	err := yaml.Unmarshal([]byte(text), &document)
	isMap := err == nil && len(document.Content) > 0 && document.Content[0].Kind == yaml.MappingNode
	switch {
	case isMap && field(document.Content[0], "_meta") != nil:
		err = p.list(document.Content[0])
	case isMap:
		err = p.yaml(document.Content[0])
	case looksLikeYAML.MatchString(text):
		return model.DeviceList{}, nil, fmt.Errorf("the file is not valid YAML: %w", err)
	default:
		err = p.ini(text)
	}
	if err == nil && more != nil {
		err = more(p)
	}
	if err != nil {
		return model.DeviceList{}, nil, err
	}
	list := p.result()
	if len(list.Devices) == 0 {
		return list, nil, errors.New("the file lists no devices")
	}
	return list, p.warnings, nil
}

var looksLikeYAML = regexp.MustCompile(`(?m)^(---|\{|[\w.-]+:\s*$)`)

type parser struct {
	devices  map[string]*model.Device
	groups   map[string]*model.DeviceGroup
	order    []string
	inOrder  []string
	all      map[string]any
	warnings []string
}

func (p *parser) warn(format string, values ...any) {
	if text := fmt.Sprintf(format, values...); !slices.Contains(p.warnings, text) {
		p.warnings = append(p.warnings, text)
	}
}

func (p *parser) device(name string) *model.Device {
	if p.devices[name] == nil {
		p.devices[name] = &model.Device{Name: name}
		p.order = append(p.order, name)
	}
	return p.devices[name]
}

func (p *parser) group(name string) *model.DeviceGroup {
	if p.groups[name] == nil {
		p.groups[name] = &model.DeviceGroup{Name: name}
		p.inOrder = append(p.inOrder, name)
	}
	return p.groups[name]
}

// join puts a device into a group.
func (p *parser) join(device *model.Device, group string) {
	if group == "all" || group == "ungrouped" {
		return
	}
	p.group(group)
	if !slices.Contains(device.Groups, group) {
		device.Groups = append(device.Groups, group)
	}
}

func (p *parser) child(parent, child string) {
	if child == "all" || child == "ungrouped" {
		return
	}
	p.group(child)
	if parent == "all" || parent == "ungrouped" {
		return
	}
	if group := p.group(parent); !slices.Contains(group.Children, child) {
		group.Children = append(group.Children, child)
	}
}

func (p *parser) set(variables *map[string]any, where, key string, value any) {
	if secret(key, value) {
		p.warn("Left out %s of %s. Put it in a credential.", key, where)
		return
	}
	if *variables == nil {
		*variables = map[string]any{}
	}
	(*variables)[key] = value
}

func (p *parser) setGroup(group, key string, value any) {
	if group == "all" {
		p.set(&p.all, "all devices", key, value)
		return
	}
	p.set(&p.group(group).Variables, "the group "+group, key, value)
}

var otherCharacters = regexp.MustCompile(`[^\w.-]+`)

// result gives the fields of devices their variables, and names that Agartha can use.
func (p *parser) result() model.DeviceList {
	list := model.DeviceList{Devices: []model.Device{}, Variables: p.all}
	renamed := map[string]string{}
	for _, original := range p.inOrder {
		renamed[original] = p.rename(original, "group")
	}
	names := func(groups []string) []string {
		for i, group := range groups {
			groups[i] = renamed[group]
		}
		return groups
	}
	for _, original := range p.order {
		device := *p.devices[original]
		device.Groups = names(device.Groups)
		device.Name = p.rename(original, "device")
		take(&device, []string{"ansible_host", "ansible_ssh_host"}, func(value any) bool {
			text, ok := value.(string)
			if ok = ok && address.MatchString(text); ok {
				device.Address = text
			}
			return ok
		})
		take(&device, []string{"ansible_port", "ansible_ssh_port"}, func(value any) bool {
			number, err := strconv.Atoi(fmt.Sprint(value))
			if err != nil || number < 1 || number > 65535 {
				return false
			}
			device.Port = number
			return true
		})
		take(&device, []string{"ansible_user", "ansible_ssh_user"}, func(value any) bool {
			text, ok := value.(string)
			if ok = ok && user.MatchString(text) && !strings.Contains(text, "{{"); ok {
				device.User = text
			}
			return ok
		})
		if device.Address == "" && device.Name != original && address.MatchString(original) {
			device.Address = original
		}
		if len(device.Variables) == 0 {
			device.Variables = nil
		}
		list.Devices = append(list.Devices, device)
	}
	for _, original := range p.inOrder {
		group := *p.groups[original]
		group.Name, group.Children = renamed[original], names(group.Children)
		// The devices name their groups already.
		if len(group.Variables) > 0 || len(group.Children) > 0 {
			list.Groups = append(list.Groups, group)
		}
	}
	return list
}

func (p *parser) rename(original, what string) string {
	if name.MatchString(original) {
		return original
	}
	changed := strings.Trim(otherCharacters.ReplaceAllString(original, "-"), "-.")
	p.warn("Renamed the %s %q to %q.", what, original, changed)
	return changed
}

// take moves the first of the variables that a field can hold.
func take(device *model.Device, names []string, fits func(any) bool) {
	for _, key := range names {
		if value, ok := device.Variables[key]; ok && fits(value) {
			for _, name := range names {
				delete(device.Variables, name)
			}
			return
		}
	}
}

func field(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// pairs calls a function for each entry of a dictionary, in the order of the file.
func pairs(node *yaml.Node, each func(string, *yaml.Node) error) error {
	if node == nil || node.Tag == "!!null" {
		return nil
	}
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a dictionary is expected here", node.Line)
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if err := each(node.Content[i].Value, node.Content[i+1]); err != nil {
			return err
		}
	}
	return nil
}

func encrypted(node *yaml.Node) bool {
	return node.Tag == "!vault" || slices.ContainsFunc(node.Content, encrypted)
}

// variables reads a dictionary of variables. JSON has to hold them later.
func (p *parser) variables(node *yaml.Node, where string, set func(string, any)) error {
	return pairs(node, func(key string, value *yaml.Node) error {
		if encrypted(value) {
			p.warn("Left out %s of %s, which Ansible Vault encrypted. Put it in a credential.", key, where)
			return nil
		}
		var decoded any
		if err := value.Decode(&decoded); err != nil {
			return fmt.Errorf("line %d: %w", value.Line, err)
		}
		if _, err := json.Marshal(decoded); err != nil {
			return fmt.Errorf("line %d: %s holds something that Agartha can't store", value.Line, key)
		}
		set(key, decoded)
		return nil
	})
}

func (p *parser) deviceVariables(name string, node *yaml.Node) error {
	device := p.device(name)
	return p.variables(node, name, func(key string, value any) { p.set(&device.Variables, name, key, value) })
}

func (p *parser) yaml(root *yaml.Node) error { return pairs(root, p.yamlGroup) }

func (p *parser) yamlGroup(group string, node *yaml.Node) error {
	if group != "all" && group != "ungrouped" {
		p.group(group)
	}
	return pairs(node, func(key string, value *yaml.Node) error {
		switch key {
		case "hosts":
			return pairs(value, func(pattern string, variables *yaml.Node) error {
				names, port, err := expand(pattern)
				if err != nil {
					return fmt.Errorf("line %d: %w", value.Line, err)
				}
				for _, name := range names {
					p.join(p.device(name), group)
					if port != 0 {
						p.set(&p.device(name).Variables, name, "ansible_port", port)
					}
					if err := p.deviceVariables(name, variables); err != nil {
						return err
					}
				}
				return nil
			})
		case "vars":
			return p.variables(value, "the group "+group, func(key string, value any) { p.setGroup(group, key, value) })
		case "children":
			return pairs(value, func(child string, contents *yaml.Node) error {
				p.child(group, child)
				return p.yamlGroup(child, contents)
			})
		}
		return fmt.Errorf("line %d: %q is neither hosts, vars nor children, so this is no Ansible inventory", value.Line, key)
	})
}

// list reads the format of inventory scripts.
func (p *parser) list(root *yaml.Node) error {
	err := pairs(root, func(group string, node *yaml.Node) error {
		if group == "_meta" {
			return nil
		}
		var members struct {
			Hosts    []string `yaml:"hosts"`
			Children []string `yaml:"children"`
		}
		if err := node.Decode(&members); err != nil {
			return fmt.Errorf("the group %s can't be read", group)
		}
		for _, name := range members.Hosts {
			p.join(p.device(name), group)
		}
		for _, child := range members.Children {
			p.child(group, child)
		}
		return p.variables(field(node, "vars"), "the group "+group, func(key string, value any) { p.setGroup(group, key, value) })
	})
	if err != nil {
		return err
	}
	return pairs(field(field(root, "_meta"), "hostvars"), p.deviceVariables)
}

var (
	section = regexp.MustCompile(`^\[([^:\]\s]+)(?::(\w+))?\]\s*(?:[#;].*)?$`)
	span    = regexp.MustCompile(`\[(\w+):(\w+)(?::(\d+))?\]`)
	number  = regexp.MustCompile(`^\d+$`)
	port    = regexp.MustCompile(`^([^:]+):(\d+)$`)
)

func (p *parser) ini(text string) error {
	group, kind := "ungrouped", ""
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		fail := func(problem string) error { return fmt.Errorf("line %d: %s", i+1, problem) }
		if match := section.FindStringSubmatch(line); match != nil {
			group, kind = match[1], match[2]
			if kind != "" && kind != "vars" && kind != "children" {
				return fail("[" + group + ":" + kind + "] is not known")
			}
			if group != "all" && group != "ungrouped" {
				p.group(group)
			}
			continue
		}
		if kind == "vars" {
			key, value, found := strings.Cut(line, "=")
			if !found {
				return fail("a variable is written as name=value")
			}
			p.setGroup(group, strings.TrimSpace(key), literal(strings.TrimSpace(value)))
			continue
		}
		words, err := split(line)
		if err != nil {
			return fail(err.Error())
		}
		if kind == "children" {
			p.child(group, words[0])
			continue
		}
		names, port, err := expand(words[0])
		if err != nil {
			return fail(err.Error())
		}
		for _, name := range names {
			device := p.device(name)
			p.join(device, group)
			if port != 0 {
				p.set(&device.Variables, name, "ansible_port", port)
			}
			for _, word := range words[1:] {
				key, value, found := strings.Cut(word, "=")
				if !found {
					return fail(fmt.Sprintf("%q is not written as name=value", word))
				}
				p.set(&device.Variables, name, key, literal(value))
			}
		}
	}
	return nil
}

// split separates the words of a line as a shell does, up to a comment.
func split(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	quote, started := rune(0), false
	escaped := false
	for _, letter := range line {
		switch {
		case escaped:
			word.WriteRune(letter)
			escaped = false
		case letter == '\\' && quote != '\'':
			escaped, started = true, true
		case quote != 0 && letter == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(letter)
		case letter == '"' || letter == '\'':
			quote, started = letter, true
		case letter == ' ' || letter == '\t':
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		case letter == '#' && !started:
			return words, nil
		default:
			word.WriteRune(letter)
			started = true
		}
	}
	if quote != 0 {
		return nil, errors.New("a quotation mark is missing")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

// literal reads a value as Ansible does in INI files, where it is written as in Python.
func literal(text string) any {
	switch text {
	case "True":
		return true
	case "False":
		return false
	case "None":
		return nil
	}
	if len(text) > 1 && (text[0] == '"' || text[0] == '\'') && text[len(text)-1] == text[0] {
		return text[1 : len(text)-1]
	}
	// Python takes no numbers with zeros in front, so codes such as 007 stay texts.
	if whole, err := strconv.ParseInt(text, 10, 53); err == nil && strconv.FormatInt(whole, 10) == text {
		return whole
	}
	if text != "" && (text[0] == '[' || text[0] == '{') {
		var decoded any
		if json.Unmarshal([]byte(text), &decoded) == nil || json.Unmarshal([]byte(strings.ReplaceAll(text, "'", `"`)), &decoded) == nil {
			return decoded
		}
	}
	return text
}

// expand returns the names behind a pattern such as web[01:20], and the port behind it if any.
func expand(pattern string) ([]string, int, error) {
	at := 0
	if match := port.FindStringSubmatch(span.ReplaceAllString(pattern, "x")); match != nil {
		at, _ = strconv.Atoi(match[2])
		pattern = strings.TrimSuffix(pattern, ":"+match[2])
	}
	names := []string{pattern}
	for {
		match := span.FindStringSubmatchIndex(names[0])
		if match == nil {
			if strings.Count(pattern, "[") != strings.Count(pattern, "]") {
				return nil, 0, fmt.Errorf("a bracket is missing in %q", pattern)
			}
			return names, at, nil
		}
		parts := span.FindStringSubmatch(names[0])
		values, err := between(parts[1], parts[2], parts[3])
		if err != nil {
			return nil, 0, err
		}
		if len(names)*len(values) > MaxDevices {
			return nil, 0, fmt.Errorf("%s stands for more than %d devices", pattern, MaxDevices)
		}
		var next []string
		for _, name := range names {
			// The first range of each name has the same form, but later names can be longer.
			where := span.FindStringIndex(name)
			for _, value := range values {
				next = append(next, name[:where[0]]+value+name[where[1]:])
			}
		}
		names = next
	}
}

func between(from, to, step string) ([]string, error) {
	by := 1
	if step != "" {
		by, _ = strconv.Atoi(step)
	}
	invalid := fmt.Errorf("[%s:%s] is no valid range", from, to)
	if by < 1 {
		return nil, invalid
	}
	var values []string
	switch {
	case number.MatchString(from) && number.MatchString(to):
		first, err := strconv.Atoi(from)
		last, errLast := strconv.Atoi(to)
		if err != nil || errLast != nil || first > last || (last-first)/by >= MaxDevices {
			return nil, invalid
		}
		for i := first; i <= last; i += by {
			values = append(values, fmt.Sprintf("%0*d", len(from), i))
		}
	case len(from) == 1 && len(to) == 1 && from[0] <= to[0]:
		for i := int(from[0]); i <= int(to[0]); i += by {
			values = append(values, string(rune(i)))
		}
	default:
		return nil, invalid
	}
	return values, nil
}
