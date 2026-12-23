package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCleanupOptions(t *testing.T) {
	alerts := AlertOptions{QuietDays: 30}
	require.NoError(t, CleanupOptions{}.validate(alerts))
	require.NoError(t, CleanupOptions{JobsDays: 31, EventsDays: 7}.validate(alerts))
	require.ErrorContains(t, CleanupOptions{EventsDays: 1}.validate(alerts), "cleanup.events_days must be 0")
	require.ErrorContains(t, CleanupOptions{JobsDays: -1}.validate(alerts), "cleanup.jobs_days must be 0")
	require.ErrorContains(t, CleanupOptions{JobsDays: 30}.validate(alerts), "more than alerts.quiet_days")
}
