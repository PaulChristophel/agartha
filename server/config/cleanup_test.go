package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCleanupOptions(t *testing.T) {
	alerts := AlertOptions{QuietDays: 30}
	require.NoError(t, CleanupOptions{}.validate(alerts))
	require.NoError(t, CleanupOptions{JobsDays: 31, EventsDays: 7}.validate(alerts))
	require.NoError(t, CleanupOptions{AuditDays: 30}.validate(alerts))
	require.ErrorContains(t, CleanupOptions{AuditDays: 29}.validate(alerts), "cleanup.audit_days must be 0, which deletes nothing, or between 30 and 3650")
	require.ErrorContains(t, CleanupOptions{AuditDays: -1}.validate(alerts), "cleanup.audit_days must be 0")
	require.ErrorContains(t, CleanupOptions{EventsDays: 1}.validate(alerts), "cleanup.events_days must be 0")
	require.ErrorContains(t, CleanupOptions{JobsDays: -1}.validate(alerts), "cleanup.jobs_days must be 0")
	require.ErrorContains(t, CleanupOptions{JobsDays: 30}.validate(alerts), "more than alerts.quiet_days")
}

func TestAuditDaysOnlyInTheConfiguration(t *testing.T) {
	require.Zero(t, NewConfig().Cleanup.AuditDays, "an update must not delete the audit log")
	require.False(t, IsEditable("cleanup.audit_days"))

	withFile(t, "cleanup:\n  audit_days: 400\n")
	_, err := Preview(map[string]any{"cleanup.audit_days": 30.0})
	require.ErrorContains(t, err, "can only be changed in the configuration")
	// Not even a value that got into the database some other way counts.
	ignored, err := Apply(map[string]any{"cleanup.audit_days": 30.0})
	require.NoError(t, err)
	require.Len(t, ignored, 1)
	require.Equal(t, 400, Current().Cleanup.AuditDays)

	t.Setenv("AGARTHA_CLEANUP_AUDIT_DAYS", "500")
	_, err = Apply(nil)
	require.NoError(t, err)
	require.Equal(t, 500, Current().Cleanup.AuditDays)
}
