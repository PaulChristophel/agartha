package netapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// TestDebugLogsHoldNoSecrets runs itself in a second process. The logger is only made once in each,
// and this way the output has everything that is written, whoever writes it.
func TestDebugLogsHoldNoSecrets(t *testing.T) {
	const child, bearer = "AGARTHA_TEST_DEBUG_LOGS", "Bearer agartha-token"
	if os.Getenv(child) == "" {
		command := exec.Command(os.Args[0], "-test.run=^TestDebugLogsHoldNoSecrets$", "-test.v") // #nosec G204 G702 -- the test itself
		command.Env = append(os.Environ(), child+"=1")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
		require.Contains(t, string(output), "debug logs are on")
		for _, secret := range []string{model.SaltPassword(bearer), "typed-password", "command-argument", bearer, "salt-token"} {
			require.NotContains(t, string(output), secret)
		}
		return
	}

	gin.SetMode(gin.DebugMode)
	log, err := logger.InitLogger(gin.DebugMode)
	require.NoError(t, err)
	log.Debug("debug logs are on")
	received := map[string]string{}
	salt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received[r.URL.Path] = string(body)
		w.WriteHeader(http.StatusOK)
	}))
	defer salt.Close()
	options := config.SaltOptions{URL: salt.URL}
	router := gin.New()
	router.Use(sessions.Sessions("agarthaAuthSession", cookie.NewStore([]byte("01234567890123456789012345678901"))))
	router.POST("/api/v1/netapi/login", func(c *gin.Context) { c.Set("username", "alice") }, DecodeTokenAndCreateCredentials(),
		func(c *gin.Context) { proxy(c, options, "/api/v1", nil) })
	router.POST("/api/v1/netapi/", func(c *gin.Context) { proxy(c, options, "/api/v1", nil) })
	server := httptest.NewServer(router)
	defer server.Close()

	for path, body := range map[string]string{
		"login": `{"password":"typed-password"}`,
		"":      `[{"client":"local","fun":"cmd.run","arg":["command-argument"]}]`,
	} {
		request, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/netapi/"+path, strings.NewReader(body))
		require.NoError(t, err)
		request.Header.Set("Authorization", bearer)
		request.Header.Set("X-Auth-Token", "salt-token")
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		_ = response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
	}
	// Salt still gets both. A failure doesn't print them.
	require.True(t, strings.Contains(received["/login"], model.SaltPassword(bearer)))
	require.True(t, strings.Contains(received["/"], "command-argument"))
}
