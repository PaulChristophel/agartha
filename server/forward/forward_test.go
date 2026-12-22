package forward

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type lockedBuffer struct {
	sync.Mutex
	bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.Write(p)
}

func TestNothingWithoutOptions(t *testing.T) {
	require.Nil(t, Start(config.ForwardOptions{}, zap.NewNop()))
	Send("audit", "dropped silently")
}

func TestHTTPAndStdout(t *testing.T) {
	var mu sync.Mutex
	var got []Event
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var event Event
		require.NoError(t, json.Unmarshal(body, &event))
		mu.Lock()
		got, authorization = append(got, event), r.Header.Get("Authorization")
		mu.Unlock()
	}))
	t.Cleanup(server.Close)
	f := Start(config.ForwardOptions{Stdout: true, URL: server.URL, Authorization: "Bearer abc"}, zap.NewNop())
	out := &lockedBuffer{}
	f.stdout = out
	Send("audit", map[string]any{"summary": "Sign in"})
	Send("run", map[string]any{"state": "failed"})
	f.Stop()
	require.Len(t, got, 2)
	require.Equal(t, "Bearer abc", authorization)
	require.Equal(t, "audit", got[0].Type)
	require.Equal(t, map[string]any{"state": "failed"}, got[1].Data)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Len(t, lines, 2)
	require.Contains(t, lines[0], `"type":"audit"`)
	Send("audit", "after the stop")
}

func TestSyslog(t *testing.T) {
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	f := Start(config.ForwardOptions{Syslog: "udp://" + listener.LocalAddr().String()}, zap.NewNop())
	Send("run", map[string]any{"name": "Patch"})
	f.Stop()
	require.NoError(t, listener.SetReadDeadline(time.Now().Add(5*time.Second)))
	buffer := make([]byte, 4096)
	n, _, err := listener.ReadFrom(buffer)
	require.NoError(t, err)
	require.Contains(t, string(buffer[:n]), "agartha")
	require.Contains(t, string(buffer[:n]), `{"type":"run"`)
}

func TestFullQueueDrops(t *testing.T) {
	f := &Forwarder{queue: make(chan Event, 1), log: zap.NewNop()}
	f.send(Event{Type: "a"})
	f.send(Event{Type: "b"})
	require.Equal(t, int64(1), f.dropped.Load())
}
