package playbooks

import (
	"path"
	"slices"

	"gopkg.in/yaml.v3"
)

// Requirement is a file with roles or collections that a project needs from Ansible Galaxy or Git.
type Requirement struct {
	File string `json:"file"`
	// Type is the kind of content to install: role or collection.
	Type string `json:"type"`
}

// requirements lists what to install before a playbook runs. It looks next to the playbook and at
// the top of the project, in the places that AWX uses too.
func (p *project) requirements(entry string) ([]Requirement, []string) {
	found, warnings := []Requirement{}, []string{}
	folders := []string{".", "roles", "collections"}
	for _, folder := range folders[:3] {
		folders = append(folders, path.Join(path.Dir(entry), folder))
	}
	for _, name := range p.names() {
		if base := path.Base(name); base != "requirements.yml" && base != "requirements.yaml" {
			continue
		}
		if !slices.Contains(folders, path.Dir(name)) {
			warnings = append(warnings, name+" isn't installed, because it's neither next to the playbook nor at the top of the project.")
			continue
		}
		var document yaml.Node
		if err := yaml.Unmarshal(p.files[name].data, &document); err != nil {
			warnings = append(warnings, name+" isn't installed, because it's not valid YAML.")
			continue
		}
		if len(document.Content) == 0 {
			continue
		}
		list := document.Content[0]
		if list.Kind == yaml.SequenceNode {
			// The older format holds only roles.
			if len(list.Content) > 0 {
				found = append(found, Requirement{File: name, Type: "role"})
			}
			continue
		}
		for _, kind := range []string{"role", "collection"} {
			if items := value(list, kind+"s"); items != nil && len(items.Content) > 0 {
				found = append(found, Requirement{File: name, Type: kind})
			}
		}
	}
	return found, warnings
}
