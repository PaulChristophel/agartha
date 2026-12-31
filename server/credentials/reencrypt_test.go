package credentials

import (
	"bytes"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

var (
	firstKey  = bytes.Repeat([]byte{1}, 32)
	secondKey = bytes.Repeat([]byte{2}, 32)
	wrongKey  = bytes.Repeat([]byte{3}, 32)
)

// boxWith returns a box as the configuration sets it up. old may be nil.
func boxWith(key, old []byte) *Box {
	box := NewBox(key, bytes.Repeat([]byte{9}, 32))
	box.AcceptOld(old)
	return box
}

func TestOldKey(t *testing.T) {
	secret := Secret{Password: "hunter2"}
	sealed, err := boxWith(firstKey, nil).Seal(model.CredentialVaultPassword, secret)
	require.NoError(t, err)

	both := boxWith(secondKey, firstKey)
	opened, err := both.Open(model.CredentialVaultPassword, sealed)
	require.NoError(t, err)
	require.Equal(t, secret, opened)
	_, err = both.Open(model.CredentialGitToken, sealed)
	require.Error(t, err, "the kind stays bound with the old key")
	_, err = boxWith(secondKey, wrongKey).Open(model.CredentialVaultPassword, sealed)
	require.Error(t, err)

	// New secrets only use the new key.
	sealed, err = both.Seal(model.CredentialVaultPassword, secret)
	require.NoError(t, err)
	_, err = boxWith(firstKey, nil).Open(model.CredentialVaultPassword, sealed)
	require.Error(t, err)
	// A server that already accepts the next key can read them too.
	_, err = boxWith(firstKey, secondKey).Open(model.CredentialVaultPassword, sealed)
	require.NoError(t, err)

	var off *Box
	off.AcceptOld(firstKey)
	_, err = off.Reencrypt(t.Context(), nil)
	require.ErrorIs(t, err, ErrOff)
}

func TestReport(t *testing.T) {
	require.True(t, Report{Current: 2, HasOld: true}.OldKeyDone())
	require.False(t, Report{Current: 2}.OldKeyDone())
	require.False(t, Report{Old: 1, HasOld: true}.OldKeyDone())
	bad := Report{Current: 1, Changed: 2, HasOld: true, Unreadable: []Unreadable{{ID: 7, Kind: "ssh_key", Name: "a\nb"}}}
	require.False(t, bad.OldKeyDone())
	require.Equal(t, "Secrets encrypted with credentials.key: 3, of which 2 were encrypted again now.\n"+
		`Can't decrypt credential 7 (ssh_key "a\nb"). It stays as it is.`, bad.String())
}

func TestReportOfSecondFactors(t *testing.T) {
	bad := Report{HasOld: true, Unreadable: []Unreadable{{ID: 3, Kind: model.SecretTwoFactor, Name: "alice"}}}
	require.False(t, bad.OldKeyDone())
	require.Contains(t, bad.String(), `Can't decrypt the second factor of user 3 ("alice"). It stays as it is.`)
	require.NotContains(t, bad.String(), "any more")
}
