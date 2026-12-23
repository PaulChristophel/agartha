// Package livestream sends updates to clients as they happen, as server-sent events.
package livestream

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/gin-gonic/gin"
)

const (
	// Longest is how long a stream lasts. Clients then connect again, which checks their rights again.
	Longest = 10 * time.Minute
	// Beat is how often a quiet stream sends something, so that proxies keep it open.
	Beat = 15 * time.Second
	// slowest is how long a client may take to accept a message.
	slowest = 30 * time.Second
)

// Stream is an open connection to a client.
type Stream struct{ c *gin.Context }

// Open starts a stream. Nothing else can answer the request after that.
func Open(c *gin.Context) (Stream, error) {
	headers := c.Writer.Header()
	headers.Set("Content-Type", "text/event-stream")
	headers.Set("Cache-Control", "no-store")
	// nginx would collect the messages otherwise.
	headers.Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	s := Stream{c}
	return s, s.write("retry: 3000\n\n")
}

// Send sends a message. An ID above 0 is what the client names when it connects again.
func (s Stream) Send(name string, id int64, data any) error {
	// JSON has no line breaks, which would end the message.
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	text := "event: " + name + "\n"
	if id > 0 {
		text += fmt.Sprintf("id: %d\n", id)
	}
	return s.write(text + "data: " + string(body) + "\n\n")
}

// Beat keeps the stream open. An ID above 0 replaces that of the last message, without a message.
func (s Stream) Beat(id int64) error {
	if id > 0 {
		return s.write(fmt.Sprintf("id: %d\n\n", id))
	}
	return s.write(":\n\n")
}

func (s Stream) write(text string) error {
	httputil.KeepOpen(s.c, slowest)
	if _, err := s.c.Writer.WriteString(text); err != nil {
		return err
	}
	s.c.Writer.Flush()
	// Until the next message, the connection just stays open.
	httputil.KeepOpen(s.c, Beat+slowest)
	return s.c.Request.Context().Err()
}
