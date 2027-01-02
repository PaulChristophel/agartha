package netapi

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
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

func zipped(t *testing.T, text string) string {
	t.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	_, err := writer.Write([]byte(text))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return packed.String()
}

func TestProxyExplainsRefusals(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct{ name, kind, encoding, body, want string }{
		{"a disabled client", "text/html;charset=utf-8", "", "<p>Client disabled: &#x27;wheel&#x27;.</p>", `add wheel to netapi_enable_clients`},
		{"a compressed page", "text/html;charset=utf-8", "gzip", zipped(t, "<p>Client disabled: &#x27;wheel&#x27;.</p>"), `add wheel to netapi_enable_clients`},
		{"a broken page", "text/html", "gzip", "not compressed", `"Salt didn't accept this."`},
		{"an unknown page", "text/html", "", "<h1>secret of a proxy</h1>", `{"code":400,"message":"Salt didn't accept this."}`},
		{"no page", "application/json", "", `{"return":"something"}`, `{"return":"something"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			salt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", test.kind)
				if test.encoding != "" {
					w.Header().Set("Content-Encoding", test.encoding)
				}
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, test.body)
			}))
			defer salt.Close()
			router := gin.New()
			seen := ""
			router.POST("/api/v1/netapi/", func(c *gin.Context) {
				proxy(c, config.SaltOptions{URL: salt.URL}, "/api/v1", func(response *http.Response) error {
					seen = response.Header.Get("Content-Type")
					return nil
				})
			})
			server := httptest.NewServer(router)
			defer server.Close()
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/api/v1/netapi/", http.NoBody)
			require.NoError(t, err)
			// As browsers do. Go then leaves it to the test to unpack the answer.
			request.Header.Set("Accept-Encoding", "gzip, br")
			response, err := http.DefaultClient.Do(request)
			require.NoError(t, err)
			defer func() { _ = response.Body.Close() }()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, http.StatusBadRequest, response.StatusCode)
			require.Contains(t, string(body), test.want)
			require.Contains(t, response.Header.Get("Content-Type"), "application/json")
			require.NotEmpty(t, seen, "the answer wasn't passed on")
		})
	}
}
