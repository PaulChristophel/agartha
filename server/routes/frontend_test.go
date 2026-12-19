package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsFrontendPage(t *testing.T) {
	for _, test := range []struct {
		method string
		path   string
		want   bool
	}{
		{http.MethodGet, "/", true},
		{http.MethodGet, "/login", true},
		{http.MethodHead, "/run", true},
		{http.MethodGet, "/minion/web1.example.com", true},
		{http.MethodGet, "/authors", true},
		{http.MethodPost, "/run", false},
		{http.MethodGet, "/api", false},
		{http.MethodGet, "/api/v1/missing", false},
		{http.MethodGet, "/auth/missing", false},
		{http.MethodGet, "/docs/missing", false},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			require.Equal(t, test.want, isFrontendPage(httptest.NewRequest(test.method, test.path, nil)))
		})
	}
}
