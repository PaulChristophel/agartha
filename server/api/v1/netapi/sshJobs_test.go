package netapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSaltSSHJobsGetAnID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	salt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(w, r.Body) }))
	defer salt.Close()
	router := gin.New()
	router.POST("/api/v1/netapi/", func(c *gin.Context) {
		nameSSHJobs(c)
		proxy(c, config.SaltOptions{URL: salt.URL}, "/api/v1", nil)
	})
	server := httptest.NewServer(router)
	defer server.Close()
	send := func(contentType, body string) (string, string) {
		response, err := http.Post(server.URL+"/api/v1/netapi/", contentType, strings.NewReader(body))
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		got, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		return string(got), response.Header.Get("X-Salt-Jid")
	}

	got, jid := send("application/json", `[{"client":"ssh","fun":"test.arg","arg":[12345678901234567890,1.0]},{"client":"local","fun":"test.ping"}]`)
	require.Len(t, jid, 20)
	require.Contains(t, got, `"arg":[12345678901234567890,1.0]`)
	require.JSONEq(t, `[{"client":"ssh","fun":"test.arg","arg":[12345678901234567890,1.0],"jid":"`+jid+`"},{"client":"local","fun":"test.ping"}]`, got)

	for _, body := range []string{
		`[{"client": "local", "fun": "test.ping"}]`, `[{"client":"ssh","jid":"1"}]`, `{"client":"ssh"}`, `[{"client":1}]`, `[null]`, `no`, ``,
	} {
		got, jid := send("application/json", body)
		require.Equal(t, body, got)
		require.Empty(t, jid)
	}
	got, jid = send("application/x-yaml", `[{"client":"ssh"}]`)
	require.Equal(t, `[{"client":"ssh"}]`, got)
	require.Empty(t, jid)
}
