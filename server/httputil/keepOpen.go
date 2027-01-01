package httputil

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// KeepOpen lets a request take longer than the timeouts of the server allow, for requests that wait
// on purpose. The read timeout would otherwise look like a client that went away.
func KeepOpen(c *gin.Context, longer time.Duration) {
	controller := http.NewResponseController(c.Writer)
	// Tests answer without a connection, which has no deadlines.
	_ = controller.SetReadDeadline(time.Time{})
	_ = controller.SetWriteDeadline(time.Now().Add(longer))
}
