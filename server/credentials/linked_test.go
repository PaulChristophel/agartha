package credentials

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

func TestCheckReferences(t *testing.T) {
	const vault, op = model.CredentialHashiCorpVault, model.CredentialOnePassword
	names, problem := CheckReferences(model.CredentialVariables, "", "", vault, map[string]string{"b": "kv/x#b", "a": "kv/x#a"})
	require.Empty(t, problem)
	require.Equal(t, []string{"a", "b"}, names)
	names, problem = CheckReferences(model.CredentialGitToken, "tok", "me", op, map[string]string{"token": "op://a/b/c"})
	require.Empty(t, problem)
	require.Equal(t, []string{"tok", "tok_username"}, names)
	for _, test := range []struct {
		kind, store string
		references  map[string]string
	}{
		{model.CredentialVariables, vault, nil},
		{model.CredentialVariables, vault, map[string]string{"agartha_x": "kv/x#a"}},
		{model.CredentialSSHKey, vault, map[string]string{"password": "kv/x#a"}},
		{model.CredentialSSHKey, op, map[string]string{"private_key": "kv/x#a"}},
		{model.CredentialVaultPassword, vault, map[string]string{"password": "op://a/b/c"}},
	} {
		_, problem := CheckReferences(test.kind, "", "", test.store, test.references)
		require.NotEmpty(t, problem, test)
	}
}

func TestSecretFromStore(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	var secret Secret
	require.NoError(t, secret.set(model.CredentialSSHKey, "private_key", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))))
	require.Contains(t, secret.PrivateKey, "BEGIN OPENSSH PRIVATE KEY")
	read, err := ssh.ParseRawPrivateKey([]byte(secret.PrivateKey))
	require.NoError(t, err)
	require.True(t, key.Equal(read))
	require.ErrorContains(t, secret.set(model.CredentialVaultPassword, "password", 5), "not text")
}
