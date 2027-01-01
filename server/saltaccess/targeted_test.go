package saltaccess

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTargeted(t *testing.T) {
	for _, target := range [][2]string{
		{"glob", "web*"}, {"", "web1"}, {"list", "web1, db1"}, {"pcre", "web.*"}, {"compound", "web* and not web1"},
		{"grain", "os:Debian"}, {"grain", "ip:fe80::1"},
	} {
		_, err := Targeted(target[1], target[0], "minion_id", "grains")
		require.NoError(t, err, target)
	}
	for _, target := range [][2]string{
		{"compound", "G@os:Debian"}, {"nodegroup", "web"}, {"pillar", "a:b"}, {"grain", "os"}, {"grain", ":x"}, {"pcre", "("}, {"list", ","},
	} {
		_, err := Targeted(target[1], target[0], "minion_id", "grains")
		require.Error(t, err, target)
	}
}
