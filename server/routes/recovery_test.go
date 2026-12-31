package routes

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestRecoveryLogsNoTokens(t *testing.T) {
	originalLog, originalWriter, originalMode := log, gin.DefaultErrorWriter, gin.Mode()
	t.Cleanup(func() {
		log, gin.DefaultErrorWriter = originalLog, originalWriter
		gin.SetMode(originalMode)
	})
	var logged bytes.Buffer
	log = zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&logged), zap.DebugLevel))
	gin.DefaultErrorWriter = &logged
	gin.SetMode(gin.DebugMode)

	for _, test := range []struct {
		reason error
		status int
	}{
		{errors.New("a mistake"), http.StatusInternalServerError},
		// The proxy to Salt panics with this when a connection breaks.
		{http.ErrAbortHandler, http.StatusOK},
	} {
		logged.Reset()
		router := gin.New()
		router.Use(recovery())
		router.GET("/broken", func(*gin.Context) { panic(test.reason) })
		request := httptest.NewRequest(http.MethodGet, "/broken?ticket=secret-ticket", nil)
		request.Header.Set("X-Auth-Token", "secret-salt-token")
		request.Header.Set("Cookie", "agarthaAuthSession=secret-session")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		require.Equal(t, test.status, recorder.Code)
		require.Contains(t, logged.String(), test.reason.Error())
		require.Contains(t, logged.String(), `"path":"/broken"`)
		require.NotContains(t, logged.String(), "secret-")
	}
}
