package runs

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSundayIsZeroOrSeven(t *testing.T) {
	monday := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	for expression, day := range map[string]int{
		"0 0 * * 0": 27, "0 0 * * 7": 27, "0 0 * * 6-7": 26, "0 0 * * 3,7": 23, "7 7 7 * *": 7,
	} {
		next, err := Next(expression, "UTC", monday)
		require.NoError(t, err, expression)
		require.Equal(t, day, next.Day(), expression)
	}
	for _, expression := range []string{"0 0 * * 8", "0 0 * * 7-7", "0 0 * * -7"} {
		_, err := Next(expression, "UTC", monday)
		require.Error(t, err, expression)
	}
}
