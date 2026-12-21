package secretstores

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

// serve answers requests such as "GET /v1/x" with JSON, if they carry the header.
func serve(t *testing.T, header, value string, answers map[string]string) (*Client, string, *[]string) {
	t.Helper()
	seen := []string{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.EscapedPath()
		if filter := r.URL.Query().Get("filter"); filter != "" {
			key += "?" + filter
		}
		seen = append(seen, key)
		if strings.HasSuffix(r.URL.Path, "/login") {
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"secret_id":"right"`) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		} else if r.Header.Get(header) != value {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		answer, found := answers[key]
		if !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if location, moved := strings.CutPrefix(answer, "moved:"); moved {
			http.Redirect(w, r, location, http.StatusTemporaryRedirect)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	client := New([]string{strings.TrimPrefix(server.URL, "https://")})
	client.http.Transport = server.Client().Transport
	return client, server.URL, &seen
}

func TestVault(t *testing.T) {
	const mounts = "GET /v1/sys/internal/ui/mounts/"
	client, address, seen := serve(t, "X-Vault-Token", "tok", map[string]string{
		"POST /v1/auth/team/approle/login":  `{"auth":{"client_token":"tok"}}`,
		"POST /v1/auth/token/revoke-self":   `{}`,
		"GET /v1/auth/token/lookup-self":    `{}`,
		mounts + "team/kv/web/db%20one":     `{"data":{"path":"team/kv/","type":"kv","options":{"version":"2"}}}`,
		"GET /v1/team/kv/data/web/db%20one": `{"data":{"data":{"password":"a#b","port":54321,"id":12345678901234567890}}}`,
		mounts + "old/x":                    `{"data":{"path":"old/","type":"kv","options":null}}`,
		"GET /v1/old/x":                     `{"data":{"password":"one"}}`,
		mounts + "old/gone":                 `{"data":{"path":"old/","type":"kv","options":{"version":"1"}}}`,
		mounts + "database/creds/x":         `{"data":{"path":"database/","type":"database"}}`,
		mounts + "moved/x":                  "moved:https://elsewhere.example/v1/x",
	})
	settings, problem := Check(model.CredentialHashiCorpVault, Settings{Address: address + "/", Auth: AuthAppRole, RoleID: "r", Mount: "/team/approle/"})
	require.Empty(t, problem)
	store, err := client.Open(t.Context(), model.CredentialHashiCorpVault, settings, "right")
	require.NoError(t, err)
	require.NoError(t, store.Verify(t.Context()))
	for reference, expected := range map[string]any{
		"team/kv/web/db one#password": "a#b", "/team/kv/web/db one#port": json.Number("54321"), "team/kv/web/db one#id": json.Number("12345678901234567890"),
		"old/x#password": "one",
	} {
		value, err := store.Read(t.Context(), reference)
		require.NoError(t, err, reference)
		require.Equal(t, expected, value)
	}
	reads := 0
	for _, request := range *seen {
		if strings.HasPrefix(request, "GET /v1/team/kv/data") {
			reads++
		}
	}
	require.Equal(t, 1, reads, "fields of the same secret need one request")
	for reference, problem := range map[string]string{
		"old/x#user": `no field "user"`, "old/gone#x": "no such secret", "database/creds/x#password": "only key/value", "moved/x#y": "not in credentials.store_hosts",
		"old/../sys#x": "path of a reference", "old/x": "path#field",
	} {
		_, err := store.Read(t.Context(), reference)
		require.ErrorContains(t, err, problem)
	}
	store.Close(t.Context())
	require.Equal(t, "POST /v1/auth/token/revoke-self", (*seen)[len(*seen)-1])

	_, err = client.Open(t.Context(), model.CredentialHashiCorpVault, settings, "wrong")
	require.ErrorContains(t, err, "refused the AppRole")
	settings.Auth = AuthToken
	store, err = client.Open(t.Context(), model.CredentialHashiCorpVault, settings, "wrong")
	require.NoError(t, err)
	require.ErrorContains(t, store.Verify(t.Context()), "refused the token")
	settings.Address = "https://elsewhere.example"
	_, err = client.Open(t.Context(), model.CredentialHashiCorpVault, settings, "tok")
	require.ErrorContains(t, err, "not in credentials.store_hosts")
}

func TestConnect(t *testing.T) {
	client, address, _ := serve(t, "Authorization", "Bearer tok", map[string]string{
		"GET /v1/vaults":                           `[]`,
		`GET /v1/vaults?name eq "Web Team"`:        `[{"id":"v1"}]`,
		`GET /v1/vaults?name eq "None"`:            `[]`,
		`GET /v1/vaults/v1/items?title eq "DB"`:    `[{"id":"i1"}]`,
		`GET /v1/vaults/v1/items?title eq "Twice"`: `[{"id":"i1"},{"id":"i2"}]`,
		"GET /v1/vaults/v1/items/i1": `{"sections":[{"id":"s1","label":"Admin"}],"fields":[{"id":"password","label":"password","value":"p"},
			{"id":"a","label":"Token","value":"t1"},{"id":"b","label":"token","value":"t2","section":{"id":"s1"}}]}`,
	})
	store, err := client.Open(t.Context(), model.CredentialOnePassword, Settings{Address: address}, "tok")
	require.NoError(t, err)
	require.NoError(t, store.Verify(t.Context()))
	for reference, expected := range map[string]string{
		"op://Web Team/DB/password": "p", "op://Web Team/DB/admin/token": "t2", "op://Web Team/DB/password?ssh-format=openssh": "p",
	} {
		value, err := store.Read(t.Context(), reference)
		require.NoError(t, err, reference)
		require.Equal(t, expected, value)
	}
	for reference, problem := range map[string]string{
		"op://Web Team/DB/token": "Name the section", "op://Web Team/DB/user": `no field "user"`, "op://Web Team/Twice/x": "Use the ID",
		"op://None/DB/x": `no vault "None"`, "op://a/b": "op://vault/item", `op://a" or name eq "b/c/d`: "op://vault/item", "op://Web Team/DB/x?attribute=otp": "attribute",
	} {
		_, err := store.Read(t.Context(), reference)
		require.ErrorContains(t, err, problem)
	}
	store, err = client.Open(t.Context(), model.CredentialOnePassword, Settings{Address: address}, "wrong")
	require.NoError(t, err)
	require.ErrorContains(t, store.Verify(t.Context()), "refused the token")
}

func TestServiceAccount(t *testing.T) {
	client := New([]string{"team.1password.com"})
	token := func(address string) string {
		return "ops_" + base64.RawURLEncoding.EncodeToString([]byte(`{"signInAddress":"`+address+`"}`))
	}
	require.Equal(t, "team.1password.com", signInHost(token("https://team.1password.com/")))
	for given, problem := range map[string]string{
		"abc": "starts with ops_", "ops_%%": "starts with ops_", token("evil.example"): "evil.example is not in", token("team.1password.com"): "refused the service account",
	} {
		_, err := client.Open(t.Context(), model.CredentialOnePassword, Settings{}, given)
		require.ErrorContains(t, err, problem)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := within(stopped, func() (int, error) { select {} })
	require.ErrorContains(t, err, "too long")
}

func TestCheck(t *testing.T) {
	for name, settings := range map[string]Settings{
		"no TLS": {Address: "http://vault.example", Auth: AuthToken}, "a password": {Address: "https://a:b@vault.example", Auth: AuthToken},
		"no way to sign in": {Address: "https://vault.example"}, "no role": {Address: "https://vault.example", Auth: AuthAppRole},
		"a mount elsewhere": {Address: "https://vault.example", Auth: AuthAppRole, RoleID: "r", Mount: "../x"},
	} {
		_, problem := Check(model.CredentialHashiCorpVault, settings)
		require.NotEmpty(t, problem, name)
	}
	settings, problem := Check(model.CredentialOnePassword, Settings{RoleID: "ignored"})
	require.Empty(t, problem)
	require.Equal(t, Settings{}, settings)
}
