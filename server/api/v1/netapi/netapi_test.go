package netapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/gin-gonic/gin"
)

func TestProxyOutlivesServerWriteTimeout(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const writeTimeout = 100 * time.Millisecond
	var runs atomic.Int32
	salt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		runs.Add(1)
		time.Sleep(4 * writeTimeout)
		_, _ = io.WriteString(w, `{"return":[{"web1":true}]}`)
	}))
	defer salt.Close()

	router := gin.New()
	router.POST("/api/v1/netapi/", func(c *gin.Context) {
		proxy(c, config.SaltOptions{URL: salt.URL}, "/api/v1", nil)
	})
	server := httptest.NewUnstartedServer(router)
	server.Config.WriteTimeout = writeTimeout
	server.Start()
	defer server.Close()

	response, err := http.Post(server.URL+"/api/v1/netapi/", "application/json", http.NoBody)
	if err != nil {
		t.Fatalf("slow Salt command failed: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if got, want := string(body), `{"return":[{"web1":true}]}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if got := runs.Load(); got != 1 {
		t.Errorf("Salt ran the command %d times, want 1", got)
	}
}
