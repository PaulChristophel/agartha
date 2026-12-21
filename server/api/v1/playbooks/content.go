package playbooks

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const maxContentSize = 512 << 10

// parse checks that the content is a playbook and returns its plays.
func parse(content string) ([]*yaml.Node, error) {
	if len(content) > maxContentSize {
		return nil, fmt.Errorf("the playbook is larger than %d KB", maxContentSize>>10)
	}
	// The database only stores UTF-8, and YAML could be UTF-16.
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return nil, errors.New("the playbook must be saved as UTF-8")
	}
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(content), &document); err != nil {
		return nil, fmt.Errorf("the playbook is not valid YAML: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if len(document.Content) == 0 {
		return nil, errors.New("the playbook is empty")
	}
	plays := document.Content[0]
	if plays.Kind != yaml.SequenceNode || len(plays.Content) == 0 {
		return nil, errors.New("a playbook must be a list of plays")
	}
	for _, play := range plays.Content {
		if play.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("line %d: a play must be a mapping", play.Line)
		}
		if value(play, "hosts") == nil && importedPlaybook(play) == nil {
			return nil, fmt.Errorf("line %d: a play needs hosts", play.Line)
		}
	}
	return plays.Content, nil
}

var (
	selfPattern  = regexp.MustCompile(`^(all|\*|localhost|127\.0\.0\.1)$`)
	groupPattern = regexp.MustCompile(`^\w[\w.-]*$`)
)

// analysis tells what running a playbook takes when every minion runs it on itself.
type analysis struct {
	// groups lists the inventory groups and hosts that the plays name.
	groups       []string
	requirements []Requirement
	warnings     []string
}

// analyze inspects a stored playbook. Files is nil unless the playbook belongs to a project.
func analyze(entry, content string, files *project) analysis {
	result := analysis{groups: []string{}, requirements: []Requirement{}, warnings: []string{}}
	visited := map[string]bool{}
	var visit func(name, content string)
	visit = func(name, content string) {
		if visited[name] {
			return
		}
		visited[name] = true
		plays, err := parse(content)
		if err != nil {
			return
		}
		warn := func(node *yaml.Node, message string) {
			place := fmt.Sprintf("Line %d", node.Line)
			if files != nil {
				place = fmt.Sprintf("%s, line %d", name, node.Line)
			}
			result.warnings = append(result.warnings, place+": "+message)
		}
		for _, play := range plays {
			if imported := importedPlaybook(play); imported != nil {
				if files == nil {
					warn(imported, "the imported playbook isn't copied to the minions. Upload the whole project instead.")
					continue
				}
				target := path.Join(path.Dir(name), imported.Value)
				if file, found := files.files[target]; found {
					visit(target, string(file.data))
				} else {
					warn(imported, "the imported playbook isn't in the project.")
				}
				continue
			}
			hosts := value(play, "hosts")
			groups, clear := groupsIn(hosts)
			for _, group := range groups {
				if !slices.Contains(result.groups, group) {
					result.groups = append(result.groups, group)
				}
			}
			if !clear {
				warn(hosts, "Agartha can't tell which groups this pattern needs. Enter them when you run the playbook.")
			}
			if roles := value(play, "roles"); files == nil && roles != nil && len(roles.Content) > 0 {
				warn(roles, "roles aren't copied with a single file. Upload the whole project, unless the minions have them.")
			}
		}
	}
	visit(entry, content)
	if files != nil {
		requirements, warnings := files.requirements(entry)
		result.requirements = requirements
		result.warnings = append(result.warnings, warnings...)
		result.warnings = append(result.warnings, files.warnings...)
	}
	return result
}

// groupsIn returns the names in a host pattern, and whether they are all that matters.
func groupsIn(hosts *yaml.Node) ([]string, bool) {
	patterns := []string{hosts.Value}
	if hosts.Kind == yaml.SequenceNode {
		patterns = nil
		for _, host := range hosts.Content {
			patterns = append(patterns, host.Value)
		}
	}
	groups, clear := []string{}, hosts.Kind != yaml.AliasNode
	for _, pattern := range patterns {
		if strings.Contains(pattern, "{{") {
			clear = false
			continue
		}
		for part := range strings.FieldsFuncSeq(pattern, func(r rune) bool { return r == ',' || r == ':' }) {
			name := strings.TrimLeft(strings.TrimSpace(part), "!&")
			switch {
			case selfPattern.MatchString(name):
			case groupPattern.MatchString(name):
				groups = append(groups, name)
			default:
				clear = false
			}
		}
	}
	return groups, clear
}

func importedPlaybook(play *yaml.Node) *yaml.Node {
	if imported := value(play, "import_playbook"); imported != nil {
		return imported
	}
	return value(play, "ansible.builtin.import_playbook")
}

func value(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}
