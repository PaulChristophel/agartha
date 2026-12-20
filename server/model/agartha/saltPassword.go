package model

import (
	"crypto/sha256"
	"encoding/hex"
)

// SaltPassword is what Agartha sends to Salt as the password of a signed-in user, and what
// user_settings.token holds the bcrypt hash of. Bcrypt reads only the first 72 bytes of a password,
// which of a session token would be the same for everyone who signs in at the same second. The
// hash is shorter and depends on the whole token.
func SaltPassword(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
