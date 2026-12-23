package playbooks

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPackageIndexFollowsTheSetting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	index := ""
	router := gin.New()
	AddRoutes(router.Group("/api/v1"), nil, &Syncer{}, func() string { return index })
	for _, index = range []string{"", "https://mirror.example.com/pypi/simple"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/playbooks/package_index", nil))
		require.Equal(t, http.StatusOK, response.Code)
		require.JSONEq(t, `{"pip_index":"`+index+`"}`, response.Body.String())
	}
}
