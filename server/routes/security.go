package routes

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/gin-gonic/gin"
)

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		headers := c.Writer.Header()
		headers.Set("Content-Security-Policy", "default-src 'self'; base-uri 'self'; connect-src 'self'; font-src 'self' data:; form-action 'self'; frame-ancestors 'none'; img-src 'self' data:; object-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'")
		headers.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
		headers.Set("Referrer-Policy", "no-referrer")
		headers.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		c.Next()
	}
}

// refuseNull answers requests with null characters in their address, which the database can't look
// for. Nobody types them, so that they would only show up as errors of the server.
func refuseNull() gin.HandlerFunc {
	return func(c *gin.Context) {
		query, err := url.QueryUnescape(c.Request.URL.RawQuery)
		if strings.ContainsRune(c.Request.URL.Path, 0) || (err == nil && strings.ContainsRune(query, 0)) {
			httputil.NewError(c, http.StatusBadRequest, "The address holds a null character.")
			c.Abort()
			return
		}
		c.Next()
	}
}
