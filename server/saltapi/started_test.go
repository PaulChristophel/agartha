package saltapi

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestNotStarted(t *testing.T) {
	status := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
	}
	for name, item := range map[string]struct {
		handler http.HandlerFunc
		want    bool
	}{
		"denied": {status(http.StatusUnauthorized), true},
		"refused": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(page("No")))
		}, true},
		"wrong address":   {status(http.StatusNotFound), true},
		"error":           {status(http.StatusInternalServerError), false},
		"master silent":   {status(http.StatusServiceUnavailable), false},
		"proxy timeout":   {status(http.StatusGatewayTimeout), false},
		"invalid answer":  {status(http.StatusOK), false},
		"lost connection": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(item.handler)
			defer server.Close()
			_, err := New(config.SaltOptions{URL: server.URL}).Session("token").Start(t.Context(), model.JobCommand{Client: "local", Fun: "test.ping"})
			require.Error(t, err)
			require.Equal(t, item.want, NotStarted(err), err)
		})
	}

	// Nothing listens there any more.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())
	_, err = New(config.SaltOptions{URL: "http://" + listener.Addr().String()}).Session("token").Start(t.Context(), model.JobCommand{Client: "local", Fun: "test.ping"})
	require.True(t, NotStarted(err), err)

	server := httptest.NewTLSServer(status(http.StatusOK))
	defer server.Close()
	_, err = New(config.SaltOptions{URL: server.URL}).Session("token").Start(t.Context(), model.JobCommand{Client: "local", Fun: "test.ping"})
	require.True(t, NotStarted(err), err)
}
