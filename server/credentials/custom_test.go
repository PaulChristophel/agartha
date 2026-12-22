package credentials

import (
	"encoding/json"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func exampleType() model.CredentialType {
	return model.CredentialType{
		Name: " Example API ",
		Fields: []model.CredentialField{
			{ID: "url", Label: "Address"},
			{ID: "token", Label: "Token", Secret: true},
			{ID: "cert", Label: "Certificate", Secret: true, Multiline: true, Optional: true},
		},
		Injectors: model.CredentialInjectors{
			Variables:   map[string]string{"api_url": "{{url}}", "api_auth": "Bearer {{ token }}"},
			Environment: map[string]string{"API_TOKEN": "{{ token }}"},
			Files:       map[string]string{"api_cert_file": "{{ cert }}"},
		},
	}
}

func TestCheckType(t *testing.T) {
	credentialType := exampleType()
	require.Empty(t, CheckType(&credentialType))
	require.Equal(t, "Example API", credentialType.Name)
	require.Equal(t, []string{"api_auth", "api_cert_file", "api_url"}, TypeNames(credentialType))
	for problem, change := range map[string]func(*model.CredentialType){
		"no field":        func(ct *model.CredentialType) { ct.Injectors.Variables["x"] = "{{ nope }}" },
		"only use fields": func(ct *model.CredentialType) { ct.Injectors.Variables["x"] = "{{ url | upper }}" },
		"sets PATH":       func(ct *model.CredentialType) { ct.Injectors.Environment["PATH"] = "/x" },
		"sets LD_PRELOAD": func(ct *model.CredentialType) { ct.Injectors.Environment["LD_PRELOAD"] = "/x" },
		"reserved":        func(ct *model.CredentialType) { ct.Injectors.Variables["agartha_x"] = "" },
		"both a variable": func(ct *model.CredentialType) { ct.Injectors.Variables["api_cert_file"] = "" },
		"Two fields": func(ct *model.CredentialType) {
			ct.Fields = append(ct.Fields, model.CredentialField{ID: "url", Label: "x"})
		},
		"no valid field ID":  func(ct *model.CredentialType) { ct.Fields[0].ID = "Url" },
		"needs a label":      func(ct *model.CredentialType) { ct.Fields[0].Label = " " },
		"Between 1 and 50 v": func(ct *model.CredentialType) { ct.Injectors = model.CredentialInjectors{} },
	} {
		credentialType := exampleType()
		change(&credentialType)
		require.Contains(t, CheckType(&credentialType), problem)
	}
}

func TestCheckValues(t *testing.T) {
	credentialType := exampleType()
	require.Empty(t, CheckValues(credentialType, map[string]string{"url": "https://x"}, map[string]string{"token": "t"}, false))
	require.Contains(t, CheckValues(credentialType, map[string]string{}, map[string]string{"token": "t"}, false), "Address is required")
	require.Contains(t, CheckValues(credentialType, map[string]string{"url": "a\nb"}, map[string]string{"token": "t"}, false), "one line")
	require.Contains(t, CheckValues(credentialType, map[string]string{"url": "a", "token": "t"}, map[string]string{"token": "t"}, false), "is no field of")
	require.Contains(t, CheckValues(credentialType, map[string]string{"url": "a"}, map[string]string{"url": "t", "token": "t"}, false), "no secret field")
	require.Empty(t, CheckValues(credentialType, map[string]string{"url": "a"}, map[string]string{"token": "secret/x#y\n"}, true))
}

func TestCustomBundle(t *testing.T) {
	credentialType := exampleType()
	credential := model.Credential{Name: "api", Kind: model.CredentialCustom, Type: &credentialType, Inputs: map[string]string{"url": "https://api"}}
	bundle := Bundle{Variables: map[string]any{}}
	set := func(_ model.Credential, name string, value any) error { bundle.Variables[name] = value; return nil }
	require.NoError(t, bundle.addCustom(credential, Secret{Fields: map[string]string{"token": "abc", "cert": "PEM"}}, set))
	require.Equal(t, map[string]any{"api_url": "https://api", "api_auth": "Bearer abc"}, bundle.Variables)
	require.Equal(t, map[string]string{"API_TOKEN": "abc"}, bundle.Environment)
	require.Equal(t, map[string]string{"api_cert_file": "PEM"}, bundle.Files)

	// program.py sets the paths of the files.
	payload, err := bundle.Payload("")
	require.NoError(t, err)
	require.Equal(t, "PEM", payload["file-1"])
	require.JSONEq(t, `{"api_cert_file":"file-1"}`, payload[FilesFile])
	require.JSONEq(t, `{"API_TOKEN":"abc"}`, payload[EnvironmentFile])
	var variables map[string]any
	require.NoError(t, json.Unmarshal([]byte(payload[VariablesFile]), &variables))
	require.NotContains(t, variables, "api_cert_file")

	// ansible.playbooks reads the files where Salt wrote them.
	payload, err = bundle.Payload("/run/secrets-1")
	require.NoError(t, err)
	require.NotContains(t, payload, FilesFile)
	require.NoError(t, json.Unmarshal([]byte(payload[VariablesFile]), &variables))
	require.Equal(t, "/run/secrets-1/file-1", variables["api_cert_file"])
	require.NotContains(t, bundle.Variables, "api_cert_file")

	missing := credential
	missing.Inputs = nil
	require.ErrorContains(t, (&Bundle{Variables: map[string]any{}}).addCustom(missing, Secret{}, set), "lacks Address")
	templated := Secret{Fields: map[string]string{"token": "{{ lookup('pipe', 'id') }}"}}
	require.ErrorContains(t, (&Bundle{Variables: map[string]any{}}).addCustom(credential, templated, set), "template")
}
