package saltapi

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNextJID(t *testing.T) {
	now := time.Date(2090, 1, 2, 3, 4, 5, 6789, time.FixedZone("", 3600))
	require.Equal(t, "20900102020405000006", NextJID(now))
	// Two at once, and after the clock went back.
	require.Equal(t, "20900102020405000007", NextJID(now))
	require.Equal(t, "20900102020405000008", NextJID(now.Add(-time.Hour)))
	lastJID.at = time.Time{}
}
