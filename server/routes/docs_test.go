package routes

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/swaggo/swag"

	docsV1 "github.com/PaulChristophel/agartha/server/docs/v1"
)

// Swag serves its raw template when the template can't be filled in, such as when an API
// description has double braces.
func TestAPIDocsRender(t *testing.T) {
	doc, err := swag.ReadDoc(docsV1.SwaggerInfo.InstanceName())
	require.NoError(t, err)
	require.NotContains(t, doc, "{{.Title}}")
	var parsed struct {
		Info struct {
			Title string `json:"title"`
		} `json:"info"`
	}
	require.NoError(t, json.Unmarshal([]byte(doc), &parsed))
	require.True(t, strings.HasPrefix(parsed.Info.Title, "Agartha"))
}
