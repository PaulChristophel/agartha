package saltapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

// page is what CherryPy makes of an error.
func page(message string) string {
	return "<html>\n<body>\n        <h2>400 Bad Request</h2>\n        <p>" + message + "</p>\n        <pre id=\"traceback\"></pre>\n</body>\n</html>"
}

func TestRefusal(t *testing.T) {
	for _, form := range []string{"'", "&#x27;", "&#39;"} {
		reason := Refusal(strings.NewReader(page("Client disabled: " + form + "wheel" + form + ". Add to " + form + "netapi_enable_clients" + form + " master config option to enable.")))
		require.Contains(t, reason, `Salt doesn't allow the client "wheel"`)
		require.Contains(t, reason, "add wheel to netapi_enable_clients")
	}
	require.Equal(t, "Salt didn't accept this: Invalid client specified: '<b>'", Refusal(strings.NewReader(page("Invalid client specified: &#x27;&lt;b&gt;&#x27;"))))
	for _, body := range []string{"", "not a page", page("")} {
		require.Empty(t, Refusal(strings.NewReader(body)))
	}
}

func TestCallTellsWhySaltRefused(t *testing.T) {
	salt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, page("Client disabled: &#x27;local_batch&#x27;."), http.StatusBadRequest)
	}))
	t.Cleanup(salt.Close)
	_, err := New(config.SaltOptions{URL: salt.URL}).Session("token").Call(t.Context(), model.JobCommand{Client: "local", Fun: "test.ping", Batch: "1"})
	var refused RefusedError
	require.ErrorAs(t, err, &refused)
	require.Contains(t, refused.Error(), "local_batch")
}
