package twofactor

import (
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

// The vectors of RFC 6238 for SHA-1, of which apps show the last six digits.
func TestCode(t *testing.T) {
	secret := []byte("12345678901234567890")
	for at, code := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		require.Equal(t, code, Code(secret, Step(time.Unix(at, 0))))
	}
}

func TestMatch(t *testing.T) {
	secret, now := []byte("12345678901234567890"), time.Unix(1111111111, 0)
	step := Step(now)
	for offset, fits := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		found, ok := match(secret, Code(secret, step+offset), now, 0)
		require.Equal(t, fits, ok, offset)
		if fits {
			require.Equal(t, step+offset, found)
		}
	}
	_, ok := match(secret, Code(secret, step), now, step)
	require.False(t, ok, "a code works once")
	_, ok = match(secret, Code(secret, step-1), now, step)
	require.False(t, ok, "nor does an older one after it")
	_, ok = match(secret, "", now, 0)
	require.False(t, ok)
}

func TestWaitAfter(t *testing.T) {
	require.Equal(t, time.Minute, waitAfter(5))
	require.Equal(t, 2*time.Minute, waitAfter(6))
	require.Equal(t, 32*time.Minute, waitAfter(10))
	require.Equal(t, time.Hour, waitAfter(11))
	require.Equal(t, time.Hour, waitAfter(100000))
}

func TestRequired(t *testing.T) {
	user, exempt := model.AuthUser{}, model.AuthUser{TwoFactorExempt: true}
	superuser, staff := model.AuthUser{IsSuperuser: true}, model.AuthUser{IsStaff: true}
	both := model.AuthUser{IsSuperuser: true, TwoFactorExempt: true}
	for policy, want := range map[string][5]bool{
		"":                         {},
		config.TwoFactorOff:        {},
		config.TwoFactorSuperusers: {false, false, true, true, true},
		config.TwoFactorAll:        {true, false, true, true, true},
	} {
		for i, someone := range []model.AuthUser{user, exempt, superuser, staff, both} {
			require.Equal(t, want[i], Required(policy, someone), "%s %d", policy, i)
		}
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes := newRecoveryCodes()
	require.Len(t, codes, recoveryCount)
	require.Len(t, hashes, recoveryCount)
	seen := map[string]bool{}
	for i, code := range codes {
		require.Regexp(t, `^[a-z2-7]{4}(-[a-z2-7]{4}){3}$`, code)
		require.Equal(t, hashes[i], hash(normalize(" "+code+" ")))
		require.False(t, seen[code])
		seen[code] = true
	}
	require.Equal(t, "123456", normalize("123 456"))
}
