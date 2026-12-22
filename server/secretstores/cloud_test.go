package secretstores

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

// everywhere returns a client whose requests to any host reach the handler.
func everywhere(t *testing.T, hosts []string, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	client := New(hosts)
	client.http.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // A test server.
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		},
	}
	return client
}

func TestAWS(t *testing.T) {
	secrets := map[string]string{"web/db": `{"password":"p","port":5432}`, "plain": "text"}
	client := everywhere(t, []string{"secretsmanager.eu-central-1.amazonaws.com"}, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fail := func(kind string) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"com.amazonaws.secretsmanager#` + kind + `","message":"no"}`))
		}
		auth := r.Header.Get("Authorization")
		switch {
		case r.Header.Get("X-Amz-Target") != "secretsmanager.GetSecretValue" || r.Host != "secretsmanager.eu-central-1.amazonaws.com":
			fail("UnknownOperationException")
		case !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE0000000/") || !strings.Contains(auth, "/eu-central-1/secretsmanager/aws4_request"):
			fail("UnrecognizedClientException")
		default:
			var input struct{ SecretId string }
			_ = json.Unmarshal(body, &input)
			if value, ok := secrets[input.SecretId]; ok {
				encoded, _ := json.Marshal(map[string]string{"SecretString": value})
				_, _ = w.Write(encoded)
				return
			}
			fail("ResourceNotFoundException")
		}
	})
	settings, problem := Check(model.CredentialAWSSecrets, Settings{Region: " eu-central-1", AccessKeyID: "AKIAEXAMPLE0000000", Auth: "x"})
	require.Empty(t, problem)
	require.Equal(t, Settings{Region: "eu-central-1", AccessKeyID: "AKIAEXAMPLE0000000"}, settings)
	store, err := client.Open(t.Context(), model.CredentialAWSSecrets, settings, "secret/key+")
	require.NoError(t, err)
	require.NoError(t, store.Verify(t.Context()))
	for reference, expected := range map[string]any{"web/db#password": "p", "web/db#port": json.Number("5432"), "plain": "text", "web/db": secrets["web/db"]} {
		value, err := store.Read(t.Context(), reference)
		require.NoError(t, err, reference)
		if number, ok := expected.(json.Number); ok {
			require.EqualValues(t, 5432, value, number)
			continue
		}
		require.Equal(t, expected, value)
	}
	for reference, problem := range map[string]string{"web/db#user": `no key "user"`, "plain#x": "no JSON object", "gone": "no such secret", "": "name or ARN"} {
		_, err := store.Read(t.Context(), reference)
		require.ErrorContains(t, err, problem, reference)
	}
	settings.AccessKeyID = "AKIAOTHER000000000"
	store, err = client.Open(t.Context(), model.CredentialAWSSecrets, settings, "x")
	require.NoError(t, err)
	require.ErrorContains(t, store.Verify(t.Context()), "refused the access key")
	settings.Region = "us-east-1"
	_, err = client.Open(t.Context(), model.CredentialAWSSecrets, settings, "x")
	require.ErrorContains(t, err, "not in credentials.store_hosts")
	for name, settings := range map[string]Settings{"region": {AccessKeyID: "AKIAEXAMPLE0000000"}, "key ID": {Region: "eu-west-1", AccessKeyID: "a b"}} {
		_, problem := Check(model.CredentialAWSSecrets, settings)
		require.NotEmpty(t, problem, name)
	}
}

func TestAzure(t *testing.T) {
	const tenant, clientID = "11111111-2222-3333-4444-555555555555", "66666666-7777-8888-9999-000000000000"
	client := everywhere(t, []string{"team.vault.azure.net", "login.microsoftonline.com"}, func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "login.microsoftonline.com" {
			_ = r.ParseForm()
			if r.URL.Path != "/"+tenant+"/oauth2/v2.0/token" || r.Form.Get("client_secret") != "right" || r.Form.Get("scope") != "https://vault.azure.net/.default" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error_description":"AADSTS7000215: Invalid client secret provided.\r\nTrace ID: x"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" || r.URL.Query().Get("api-version") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/secrets/web-db":
			_, _ = w.Write([]byte(`{"value":"{\"password\":\"p\"}"}`))
		case "/secrets/token/0123456789abcdef0123456789abcdef":
			_, _ = w.Write([]byte(`{"value":"old"}`))
		case "/secrets/hidden":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	settings, problem := Check(model.CredentialAzureKeyVault, Settings{Address: "https://team.vault.azure.net/", TenantID: tenant, ClientID: clientID})
	require.Empty(t, problem)
	store, err := client.Open(t.Context(), model.CredentialAzureKeyVault, settings, "right")
	require.NoError(t, err)
	require.NoError(t, store.Verify(t.Context()))
	for reference, expected := range map[string]string{"web-db#password": "p", "token/0123456789abcdef0123456789abcdef": "old"} {
		value, err := store.Read(t.Context(), reference)
		require.NoError(t, err, reference)
		require.Equal(t, expected, value)
	}
	for reference, problem := range map[string]string{"gone": "no such secret", "hidden": "may not read", "web_db": "name of the secret", "a/b": "name of the secret"} {
		_, err := store.Read(t.Context(), reference)
		require.ErrorContains(t, err, problem, reference)
	}
	_, err = client.Open(t.Context(), model.CredentialAzureKeyVault, settings, "wrong")
	require.ErrorContains(t, err, "Invalid client secret provided")
	require.NotContains(t, err.Error(), "Trace")
	for name, settings := range map[string]Settings{
		"no address": {TenantID: tenant, ClientID: clientID}, "not Azure": {Address: "https://vault.example", TenantID: tenant, ClientID: clientID},
		"a path": {Address: "https://team.vault.azure.net/secrets", TenantID: tenant, ClientID: clientID}, "no tenant": {Address: "https://team.vault.azure.net", ClientID: clientID},
	} {
		_, problem := Check(model.CredentialAzureKeyVault, settings)
		require.NotEmpty(t, problem, name)
	}
	_, err = New([]string{"team.vault.azure.net"}).Open(t.Context(), model.CredentialAzureKeyVault, settings, "right")
	require.ErrorContains(t, err, "login.microsoftonline.com is not in")
}
