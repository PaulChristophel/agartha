package credentials

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/secretstores"
)

const (
	maxFields    = 20
	maxInjectors = 50
	maxTemplate  = 8 << 10
)

var (
	fieldID     = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,49}$`)
	placeholder = regexp.MustCompile(`\{\{\s*([^{}\s]*)\s*\}\}`)
	envName     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,99}$`)
	// Changing these would let a credential run other programs than Ansible, or hide its output.
	reservedEnv = []string{"PATH", "HOME", "PYTHONPATH", "PYTHONHOME", "PYTHONSTARTUP", "ANSIBLE_STDOUT_CALLBACK", "ANSIBLE_SSH_ARGS", "ANSIBLE_HOST_KEY_CHECKING"}
)

// CheckType validates a credential type, and trims it.
func CheckType(credentialType *model.CredentialType) string {
	credentialType.Name = strings.TrimSpace(credentialType.Name)
	switch {
	case credentialType.Name == "" || utf8.RuneCountInString(credentialType.Name) > 100:
		return "A name with at most 100 characters is required."
	case utf8.RuneCountInString(credentialType.Description) > 1000:
		return "The description has at most 1000 characters."
	case len(credentialType.Fields) == 0 || len(credentialType.Fields) > maxFields:
		return fmt.Sprintf("Between 1 and %d fields are required.", maxFields)
	}
	ids := map[string]bool{}
	for i := range credentialType.Fields {
		field := &credentialType.Fields[i]
		field.ID, field.Label = strings.TrimSpace(field.ID), strings.TrimSpace(field.Label)
		switch {
		case !fieldID.MatchString(field.ID):
			return fmt.Sprintf("%q is no valid field ID: use lowercase letters, digits and underscores, not first a digit.", field.ID)
		case ids[field.ID]:
			return fmt.Sprintf("Two fields have the ID %s.", field.ID)
		case field.Label == "" || utf8.RuneCountInString(field.Label) > 100:
			return fmt.Sprintf("The field %s needs a label with at most 100 characters.", field.ID)
		case utf8.RuneCountInString(field.Help) > 500:
			return fmt.Sprintf("The help of %s has at most 500 characters.", field.ID)
		}
		ids[field.ID] = true
	}
	injectors := &credentialType.Injectors
	for _, part := range []*map[string]string{&injectors.Variables, &injectors.Environment, &injectors.Files} {
		if *part == nil {
			*part = map[string]string{}
		}
	}
	total := len(injectors.Variables) + len(injectors.Environment) + len(injectors.Files)
	if total == 0 || total > maxInjectors {
		return fmt.Sprintf("Between 1 and %d variables, environment variables and files are required.", maxInjectors)
	}
	for name := range injectors.Variables {
		if problem := checkName(name); problem != "" {
			return problem
		}
		if _, ok := injectors.Files[name]; ok {
			return fmt.Sprintf("%s is both a variable and the variable of a file.", name)
		}
	}
	for name := range injectors.Files {
		if problem := checkName(name); problem != "" {
			return problem
		}
	}
	for name := range injectors.Environment {
		switch {
		case !envName.MatchString(name):
			return fmt.Sprintf("%q is no valid name of an environment variable.", name)
		case slices.Contains(reservedEnv, name) || strings.HasPrefix(name, "LD_") || strings.HasPrefix(name, "DYLD_") || strings.HasPrefix(name, "AGARTHA_"):
			return fmt.Sprintf("Agartha sets %s itself.", name)
		}
	}
	for _, part := range []map[string]string{injectors.Variables, injectors.Environment, injectors.Files} {
		for name, template := range part {
			if len(template) > maxTemplate {
				return fmt.Sprintf("The template of %s is too long.", name)
			}
			for _, found := range placeholder.FindAllStringSubmatch(template, -1) {
				if !ids[found[1]] {
					return fmt.Sprintf("The template of %s uses %s, which is no field.", name, found[0])
				}
			}
			if rest := placeholder.ReplaceAllString(template, ""); strings.Contains(rest, "{{") || strings.Contains(rest, "{%") || strings.Contains(rest, "{#") {
				return fmt.Sprintf("The template of %s may only use fields, such as {{ token }}.", name)
			}
		}
	}
	return ""
}

// TypeNames are the variables that a credential of a type sets.
func TypeNames(credentialType model.CredentialType) []string {
	return slices.Sorted(slices.Values(append(slices.Collect(maps.Keys(credentialType.Injectors.Variables)), slices.Collect(maps.Keys(credentialType.Injectors.Files))...)))
}

// CheckValues validates the values of a custom credential: inputs that aren't secret and secrets, which
// may be references instead.
func CheckValues(credentialType model.CredentialType, inputs, secrets map[string]string, referenced bool) string {
	size := 0
	for _, field := range credentialType.Fields {
		value, given := inputs[field.ID]
		if field.Secret {
			value, given = secrets[field.ID]
		}
		switch {
		case !given || value == "":
			if !field.Optional {
				return fmt.Sprintf("%s is required.", field.Label)
			}
		case referenced && field.Secret:
		case !field.Multiline && strings.ContainsAny(value, "\r\n"):
			return fmt.Sprintf("%s has one line.", field.Label)
		case strings.ContainsRune(value, 0):
			return fmt.Sprintf("%s can't hold a NUL character.", field.Label)
		}
		size += len(value)
	}
	if size > maxSecret {
		return "The values are too long."
	}
	for name := range inputs {
		if !slices.ContainsFunc(credentialType.Fields, func(field model.CredentialField) bool { return field.ID == name && !field.Secret }) {
			return fmt.Sprintf("%q is no field of %s that is shown.", name, credentialType.Name)
		}
	}
	for name := range secrets {
		if !slices.ContainsFunc(credentialType.Fields, func(field model.CredentialField) bool { return field.ID == name && field.Secret }) {
			return fmt.Sprintf("%q is no secret field of %s.", name, credentialType.Name)
		}
	}
	return ""
}

func render(template string, values map[string]string) string {
	return placeholder.ReplaceAllStringFunc(template, func(found string) string {
		return values[placeholder.FindStringSubmatch(found)[1]]
	})
}

// addCustom adds what a custom credential injects to the bundle.
func (b *Bundle) addCustom(credential model.Credential, secret Secret, set func(model.Credential, string, any) error) error {
	if credential.Type == nil {
		return fmt.Errorf("%s has no type", credential.Name)
	}
	values := maps.Clone(credential.Inputs)
	if values == nil {
		values = map[string]string{}
	}
	maps.Copy(values, secret.Fields)
	for _, field := range credential.Type.Fields {
		if !field.Optional && values[field.ID] == "" {
			return fmt.Errorf("%s lacks %s, which its type %s now asks for", credential.Name, field.Label, credential.Type.Name)
		}
	}
	injectors := credential.Type.Injectors
	for _, name := range slices.Sorted(maps.Keys(injectors.Variables)) {
		value := render(injectors.Variables[name], values)
		// Ansible would take these for templates.
		if strings.Contains(value, "{{") || strings.Contains(value, "{%") || strings.Contains(value, "{#") {
			return fmt.Errorf("%s has two characters in a row that Ansible takes for a template", credential.Name)
		}
		if err := set(credential, name, value); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(injectors.Environment)) {
		if _, ok := b.Environment[name]; ok {
			return fmt.Errorf("two credentials set the environment variable %s", name)
		}
		if b.Environment == nil {
			b.Environment = map[string]string{}
		}
		b.Environment[name] = render(injectors.Environment[name], values)
	}
	for _, name := range slices.Sorted(maps.Keys(injectors.Files)) {
		if err := set(credential, name, nil); err != nil {
			return err
		}
		// The path replaces it when the run knows where the file is.
		delete(b.Variables, name)
		if b.Files == nil {
			b.Files = map[string]string{}
		}
		b.Files[name] = render(injectors.Files[name], values)
	}
	return nil
}

// JSONList encodes names for a jsonb column.
func JSONList(names []string) string {
	encoded, _ := json.Marshal(names)
	return string(encoded)
}

// CheckTypeReferences validates where the secret fields of a custom credential are in a store.
func CheckTypeReferences(credentialType model.CredentialType, storeKind string, inputs, references map[string]string) string {
	if len(references) == 0 {
		return "A reference to a secret is required."
	}
	for _, name := range slices.Sorted(maps.Keys(references)) {
		if problem := secretstores.CheckReference(storeKind, references[name]); problem != "" {
			return sentence(name + ": " + problem)
		}
	}
	return CheckValues(credentialType, inputs, references, true)
}
