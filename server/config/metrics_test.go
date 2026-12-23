package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMetricsToken(t *testing.T) {
	require.NoError(t, MetricsOptions{}.validate())
	require.NoError(t, MetricsOptions{Token: strings.Repeat("a1", 16)}.validate())
	require.Error(t, MetricsOptions{Token: "short"}.validate())
	require.Error(t, MetricsOptions{Token: "REPLACE_WITH_AT_LEAST_32_RANDOM_CHARACTERS"}.validate())
	require.True(t, secretKey.MatchString("metrics.token"))
}
