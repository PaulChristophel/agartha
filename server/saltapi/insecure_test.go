package saltapi

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
)

func TestClientFollowsInsecure(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"return":[{"user":"me","token":"t1","perms":[]}]}`)
	}))
	// It would print the refused handshake.
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	defer server.Close()

	_, _, err := New(config.SaltOptions{URL: server.URL}).Login(t.Context(), "me", "secret", "agartha")
	require.ErrorContains(t, err, "certificate")
	_, _, err = New(config.SaltOptions{URL: server.URL, Insecure: true}).Login(t.Context(), "me", "secret", "agartha")
	require.NoError(t, err)

	// Connections to anything else keep verifying.
	response, err := http.Get(server.URL)
	if err == nil {
		_ = response.Body.Close()
	}
	require.ErrorContains(t, err, "certificate")
}
