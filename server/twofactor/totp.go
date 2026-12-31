// Package twofactor asks for a code from an authenticator app besides the password of a local or
// LDAP account.
package twofactor

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // Authenticator apps expect SHA-1, and HMAC doesn't need collision resistance.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const (
	digits     = 6
	stepLength = 30
	// drift is how many steps the clock of the phone may be off, each way.
	drift = 1
)

var base32Text = base32.StdEncoding.WithPadding(base32.NoPadding)

// Code is the code of RFC 6238 for a step of 30 seconds.
func Code(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) //nolint:gosec // Times are positive.
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0xf
	number := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, number%1_000_000)
}

// Step is the step that a time is in.
func Step(at time.Time) int64 { return at.Unix() / stepLength }

// match returns the step whose code this is. Steps up to the last used one don't count, so that
// nobody can use a code again that they saw.
func match(secret []byte, code string, now time.Time, last int64) (int64, bool) {
	found, ok := int64(0), false
	for step := Step(now) - drift; step <= Step(now)+drift; step++ {
		if subtle.ConstantTimeCompare([]byte(Code(secret, step)), []byte(code)) == 1 && step > last {
			found, ok = step, true
		}
	}
	return found, ok
}

// address is what the QR code holds.
func address(secret []byte, username string) string {
	query := url.Values{"secret": {base32Text.EncodeToString(secret)}, "issuer": {"Agartha"}}
	return "otpauth://totp/" + url.PathEscape("Agartha:"+username) + "?" + query.Encode()
}
