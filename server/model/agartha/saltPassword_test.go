package model

import (
	"strings"
	"testing"
)

func TestSaltPasswordCoversTheWholeToken(t *testing.T) {
	prefix := "Bearer " + strings.Repeat("x", 100)
	one, other := SaltPassword(prefix+"alice"), SaltPassword(prefix+"bob")
	if one == other {
		t.Fatal("tokens that differ after 72 bytes give the same password")
	}
	// Bcrypt ignores everything after 72 bytes.
	if len(one) != 64 {
		t.Fatalf("the password has %d bytes, want 64", len(one))
	}
}
