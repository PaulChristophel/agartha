package playbooks

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxContentSize = 512 << 10

// parse checks that the content is a playbook and returns its plays.
func parse(content string) ([]*yaml.Node, error) {
	if len(content) > maxContentSize {
		return nil, fmt.Errorf("the playbook is larger than %d KB", maxContentSize>>10)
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

var selfPattern = regexp.MustCompile(`^(all|\*|localhost|127\.0\.0\.1)$`)

// warnings lists what would keep a playbook from working when every minion runs it on itself,
// from a single file and with an inventory that holds only localhost.
func warnings(content string) []string {
	found := []string{}
	plays, err := parse(content)
	if err != nil {
		return found
	}
	for _, play := range plays {
		if imported := importedPlaybook(play); imported != nil {
			found = append(found, fmt.Sprintf("Line %d imports another playbook, which isn't copied to the minions.", play.Line))
			continue
		}
		hosts := value(play, "hosts")
		if !matchesSelf(hosts) {
			found = append(found, fmt.Sprintf("Line %d: this play will be skipped. Minions run playbooks on themselves, so hosts must be all or localhost.", hosts.Line))
		}
		if roles := value(play, "roles"); roles != nil && len(roles.Content) > 0 {
			found = append(found, fmt.Sprintf("Line %d: roles aren't copied, so they must already be installed on the minions.", roles.Line))
		}
	}
	return found
}

func matchesSelf(hosts *yaml.Node) bool {
	patterns := []string{hosts.Value}
	if hosts.Kind == yaml.SequenceNode {
		patterns = nil
		for _, host := range hosts.Content {
			patterns = append(patterns, host.Value)
		}
	}
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		// The value of a template isn't known until the playbook runs.
		if strings.Contains(pattern, "{{") || hosts.Kind == yaml.AliasNode {
			return true
		}
		return slices.ContainsFunc(strings.FieldsFunc(pattern, func(r rune) bool { return r == ',' || r == ':' }), func(part string) bool {
			return selfPattern.MatchString(strings.TrimSpace(part))
		})
	})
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
