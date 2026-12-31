package routes

import (
	"errors"
	"net/http"
	"syscall"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// recovery answers requests whose handler panicked. gin.Recovery would log the headers of the
// request with the session cookie and the Salt token: in debug mode after any panic, and in every
// mode after a connection broke, which is how the proxy to Salt ends when either side goes away.
func recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			reason := recover()
			if reason == nil {
				return
			}
			request := []zap.Field{zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path)}
			err, ok := reason.(error)
			if ok && (errors.Is(err, http.ErrAbortHandler) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET)) {
				// Nobody is there to get an answer.
				log.Warn("A connection broke during a request", append(request, zap.Error(err))...)
				c.Abort()
				return
			}
			log.Error("A request panicked", append(request, zap.Any("panic", reason), zap.Stack("stack"))...)
			c.AbortWithStatus(http.StatusInternalServerError)
		}()
		c.Next()
	}
}
