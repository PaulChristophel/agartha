package auth

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFailureReasonLeavesOutTheCASTicket(t *testing.T) {
	err := fmt.Errorf("failed to validate CAS ticket: %w",
		&url.Error{Op: "Get", URL: "https://cas.example.com/?ticket=ST-1", Err: errors.New("timeout")})
	require.Equal(t, "the sign-in service could not be reached: timeout", failureReason(err))
	require.Equal(t, "invalid local credentials", failureReason(errors.New("invalid local credentials")))
}
