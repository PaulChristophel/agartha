package upkeep

import (
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
)

func TestDescribeAlerts(t *testing.T) {
	one := describe(AlertConformity, []string{"web1"}, 3, 0)
	require.Equal(t, "web1 doesn't conform with the highstate", one.Title)
	require.Equal(t, []string{"In all, this affects 3 minions now."}, one.Lines)

	two := describe(AlertQuiet, []string{"db1", "web1"}, 2, 3)
	require.Equal(t, "2 minions returned nothing for 3 days", two.Title)
	require.Equal(t, []string{"db1, web1"}, two.Lines)

	require.Equal(t, "The key of web1 waits to be accepted", describe(AlertKey, []string{"web1"}, 1, 0).Title)
	failure := describe(AlertFailures, []string{"runner.state.orch"}, 2, 0)
	require.Equal(t, "runner.state.orch fails far more often than usual", failure.Title)
	require.Equal(t, "/functions?fun=runner.state.orch", failure.Path)
	require.Equal(t, []string{"In all, this affects 2 functions now."}, failure.Lines)
	many := make([]string, maxNamed+1)
	require.Contains(t, describe(AlertKey, many, len(many), 0).Lines[0], "…")
}

func TestDifference(t *testing.T) {
	require.Equal(t, []string{"a", "c"}, difference([]string{"c", "b", "a", "a"}, []string{"b"}))
	require.Empty(t, difference(nil, []string{"b"}))
}

func TestNoAlertsWithoutChannel(t *testing.T) {
	service, mock := newService(t, config.Config{Alerts: config.AlertOptions{Conformity: true, NewKeys: true, QuietDays: 3}})
	require.NoError(t, service.tellProblems(t.Context()))
	require.NoError(t, mock.ExpectationsWereMet())
}
