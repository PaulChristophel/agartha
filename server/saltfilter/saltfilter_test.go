package saltfilter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFiltersNeedJSONB(t *testing.T) {
	_, err := Function(nil, JobFunction, "state.apply*", false)
	require.ErrorIs(t, err, errNeedsJSONB)
	_, err = Arguments(nil, JobArguments, "web", false)
	require.ErrorIs(t, err, errNeedsJSONB)
	_, err = Client(nil, "ssh", false)
	require.ErrorIs(t, err, errNeedsJSONB)
	_, err = Client(nil, "local", true)
	require.Error(t, err)
	_, err = Client(nil, "", false)
	require.NoError(t, err)
	// Without a filter, tables that hold text still work.
	_, err = Function(nil, JobFunction, " ", false)
	require.NoError(t, err)
	_, err = Arguments(nil, JobArguments, "", false)
	require.NoError(t, err)
}

func TestIncludesEncodesTheItem(t *testing.T) {
	condition, args, err := Includes("target.value", "web1")
	require.NoError(t, err)
	require.Equal(t, `jsonb_typeof(target.value) = 'array' AND target.value @> CAST(? AS jsonb)`, condition)
	require.Equal(t, []any{`"web1"`}, args)
}
