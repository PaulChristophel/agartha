package netapi

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestProxyFollowsInsecure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	salt := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(w, r.Body)
	}))
	// It would print the refused handshake.
	salt.Config.ErrorLog = log.New(io.Discard, "", 0)
	salt.StartTLS()
	defer salt.Close()

	for _, test := range []struct {
		insecure bool
		status   int
		body     string
	}{
		{insecure: false, status: http.StatusBadGateway},
		{insecure: true, status: http.StatusOK, body: "[]"},
	} {
		router := gin.New()
		router.POST("/api/v1/netapi/", func(c *gin.Context) {
			proxy(c, config.SaltOptions{URL: salt.URL, Insecure: test.insecure}, "/api/v1", nil)
		})
		server := httptest.NewServer(router)
		response, err := http.Post(server.URL+"/api/v1/netapi/", "application/json", strings.NewReader("[]"))
		require.NoError(t, err)
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		_ = response.Body.Close()
		server.Close()
		require.Equal(t, test.status, response.StatusCode)
		require.Equal(t, test.body, string(body))
	}
}
