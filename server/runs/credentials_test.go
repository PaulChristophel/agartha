package runs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStateProblem(t *testing.T) {
	state := func(result bool, comment string) any {
		return map[string]any{"file_|-x_|-x_|-managed": map[string]any{"result": result, "comment": comment}}
	}
	require.Contains(t, stateProblem(state(false, "Pillar agartha_credentials:abc:vault does not exist")), "agartha.delivery_key")
	require.Equal(t, "Disk full", stateProblem(state(false, "Disk full")))
	require.Empty(t, stateProblem(state(true, "File updated")))
	require.Empty(t, stateProblem(nil))
	require.Empty(t, stateProblem(false))
}
