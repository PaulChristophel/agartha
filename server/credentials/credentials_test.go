package credentials

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

// testKeys makes a private key, without and with a passphrase.
func testKeys(t *testing.T) (string, string) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	plain, err := ssh.MarshalPrivateKey(key, "")
	require.NoError(t, err)
	locked, err := ssh.MarshalPrivateKeyWithPassphrase(key, "", []byte("pp"))
	require.NoError(t, err)
	return string(pem.EncodeToMemory(plain)), string(pem.EncodeToMemory(locked))
}

func TestBox(t *testing.T) {
	delivery := bytes.Repeat([]byte{9}, 32)
	require.Nil(t, NewBox(nil, delivery))
	require.Nil(t, NewBox(make([]byte, 16), delivery))
	require.Nil(t, NewBox(bytes.Repeat([]byte{7}, 32), nil))
	box := NewBox(bytes.Repeat([]byte{7}, 32), delivery)
	require.NotNil(t, box)

	secret := Secret{Variables: map[string]any{"db_password": "hunter2"}}
	sealed, err := box.Seal(model.CredentialVariables, secret)
	require.NoError(t, err)
	require.NotContains(t, string(sealed), "hunter2")
	opened, err := box.Open(model.CredentialVariables, sealed)
	require.NoError(t, err)
	require.Equal(t, secret, opened)

	again, err := box.Seal(model.CredentialVariables, secret)
	require.NoError(t, err)
	require.NotEqual(t, sealed, again, "every seal has its own nonce")

	// The kind is bound to the secret, so a changed kind can't open it.
	_, err = box.Open(model.CredentialVaultPassword, sealed)
	require.Error(t, err)
	_, err = NewBox(bytes.Repeat([]byte{8}, 32), delivery).Open(model.CredentialVariables, sealed)
	require.Error(t, err)
	_, err = box.Open(model.CredentialVariables, sealed[:5])
	require.Error(t, err)
}

func TestCheck(t *testing.T) {
	testKey, testKeyPassphrase := testKeys(t)
	names, problem := Check(model.CredentialVariables, "", "", Secret{Variables: map[string]any{"b": 1, "a": "x"}})
	require.Empty(t, problem)
	require.Equal(t, []string{"a", "b"}, names)

	for _, bad := range []map[string]any{nil, {"1x": 1}, {"agartha_x": 1}, {"with-dash": 1}} {
		_, problem = Check(model.CredentialVariables, "", "", Secret{Variables: bad})
		require.NotEmpty(t, problem, bad)
	}
	_, problem = Check(model.CredentialVariables, "", "", Secret{Variables: map[string]any{"big": strings.Repeat("x", 70000)}})
	require.NotEmpty(t, problem)

	names, problem = Check(model.CredentialVaultPassword, "", "", Secret{Password: "pw"})
	require.Empty(t, problem)
	require.Empty(t, names)
	_, problem = Check(model.CredentialVaultPassword, "", "", Secret{})
	require.NotEmpty(t, problem)

	_, problem = Check(model.CredentialSSHKey, "", "deploy", Secret{PrivateKey: testKey})
	require.Empty(t, problem)
	_, problem = Check(model.CredentialSSHKey, "", "", Secret{PrivateKey: testKeyPassphrase})
	require.Contains(t, problem, "passphrase")
	_, problem = Check(model.CredentialSSHKey, "", "", Secret{PrivateKey: "not a key"})
	require.NotEmpty(t, problem)

	names, problem = Check(model.CredentialGitToken, "repo_token", "me", Secret{Token: "abc"})
	require.Empty(t, problem)
	require.Equal(t, []string{"repo_token", "repo_token_username"}, names)
	names, problem = Check(model.CredentialGitToken, "repo_token", "", Secret{Token: "abc"})
	require.Empty(t, problem)
	require.Equal(t, []string{"repo_token"}, names)
	_, problem = Check(model.CredentialGitToken, "repo_token", "", Secret{Token: "a\nb"})
	require.NotEmpty(t, problem)
	_, problem = Check(model.CredentialGitToken, "agartha_token", "", Secret{Token: "abc"})
	require.NotEmpty(t, problem)

	_, problem = Check("other", "", "", Secret{Password: "x"})
	require.NotEmpty(t, problem)
}

func TestPayload(t *testing.T) {
	payload, err := Bundle{}.Payload("")
	require.NoError(t, err)
	require.Empty(t, payload)
	require.True(t, Bundle{Variables: map[string]any{}}.Empty())

	bundle := Bundle{VaultPassword: "pw", PrivateKey: "key\n", Variables: map[string]any{"a": 1}}
	require.False(t, bundle.Empty())
	payload, err = bundle.Payload("")
	require.NoError(t, err)
	require.Equal(t, map[string]string{VaultFile: "pw\n", KeyFile: "key\n", VariablesFile: `{"a":1}`}, payload)
}

func TestSealPayload(t *testing.T) {
	deliveryKey := bytes.Repeat([]byte{9}, 32)
	box := NewBox(bytes.Repeat([]byte{7}, 32), deliveryKey)
	payload, err := box.sealPayload("id1", []string{"web1", "web2"}, map[string]string{VaultFile: "hunter2\n"})
	require.NoError(t, err)
	require.Len(t, payload, 1)
	sealed, err := base64.StdEncoding.DecodeString(payload["sealed"])
	require.NoError(t, err)
	require.NotContains(t, string(sealed), "hunter2")

	// As the Salt master opens it: a 12-byte nonce, then the ID and minions bound to the text.
	aead := newAEAD(deliveryKey)
	plain, err := aead.Open(nil, sealed[:12], sealed[12:], []byte("id1\nweb1\nweb2"))
	require.NoError(t, err)
	require.JSONEq(t, `{"vault":"hunter2\n"}`, string(plain))
	_, err = aead.Open(nil, sealed[:12], sealed[12:], []byte("id1\nweb3"))
	require.Error(t, err, "another minion")
	_, err = box.aead.Open(nil, sealed[:12], sealed[12:], []byte("id1\nweb1\nweb2"))
	require.Error(t, err, "the key of the store")
}

func TestDeviceLogin(t *testing.T) {
	_, problem := Check(model.CredentialDeviceLogin, "", "pi", Secret{})
	require.NotEmpty(t, problem)
	_, problem = Check(model.CredentialDeviceLogin, "", "pi", Secret{Password: "a\nb"})
	require.NotEmpty(t, problem)
	names, problem := Check(model.CredentialDeviceLogin, "", "pi", Secret{BecomePassword: "x"})
	require.Empty(t, problem)
	require.Empty(t, names)

	bundle := Bundle{Login: map[string]string{"ansible_user": "pi"}}
	require.False(t, bundle.Empty())
	payload, err := bundle.Payload("")
	require.NoError(t, err)
	require.Equal(t, map[string]string{LoginFile: `{"ansible_user":"pi"}`}, payload)
}

func TestSeveralKeys(t *testing.T) {
	var bundle Bundle
	for _, key := range [][2]string{{"a", ""}, {"b", "pi"}, {"c", ""}, {"d", "pi"}} {
		require.NoError(t, bundle.addKey(key[0], key[1]))
	}
	require.Equal(t, Bundle{PrivateKey: "a", MoreKeys: []string{"b", "c", "d"}, User: "pi"}, bundle)
	require.NoError(t, bundle.addKey("e", "root"))
	require.Equal(t, "", bundle.User)
	require.True(t, bundle.UsersDiffer)
	require.ErrorContains(t, bundle.addKey("f", ""), "at most 5 SSH keys")

	payload, err := bundle.Payload("")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"key": "a", "key-2": "b", "key-3": "c", "key-4": "d", "key-5": "e"}, payload)
}
