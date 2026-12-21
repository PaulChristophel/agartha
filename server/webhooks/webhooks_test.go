package webhooks

import (
	"encoding/hex"
	"net/http"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

const (
	hash  = "1111111111111111111111111111111111111111"
	other = "2222222222222222222222222222222222222222"
	none  = "0000000000000000000000000000000000000000"
)

func TestVerify(t *testing.T) {
	secret, body := Secret([]byte("server key"), "abc"), []byte(`{"ref":"x"}`)
	require.NotEqual(t, secret, Secret([]byte("server key"), "abd"))
	require.NotEqual(t, secret, Secret([]byte("other key"), "abc"))
	signature := "sha256=" + hex.EncodeToString(sign([]byte(secret), body))
	for name, test := range map[string]struct {
		header, value string
		body          []byte
		valid         bool
	}{
		"GitHub":           {"X-Hub-Signature-256", signature, body, true},
		"changed body":     {"X-Hub-Signature-256", signature, []byte(`{"ref":"y"}`), false},
		"broken signature": {"X-Hub-Signature-256", "sha256=zz", body, false},
		"GitLab":           {"X-Gitlab-Token", secret, body, true},
		"wrong token":      {"X-Gitlab-Token", secret + "x", body, false},
		"nothing":          {"X-Other", "x", body, false},
		"the older SHA-1":  {"X-Hub-Signature", signature, body, false},
	} {
		require.Equal(t, test.valid, Verify(http.Header{http.CanonicalHeaderKey(test.header): {test.value}}, test.body, secret), name)
	}
}

func TestParse(t *testing.T) {
	push := map[string]string{"commit": hash, "branch": "release/1.2", "repository": "team/app"}
	for name, test := range map[string]struct {
		body, event string
		values      map[string]string
	}{
		"GitHub push":     {`{"ref":"refs/heads/release/1.2","after":"` + hash + `","head_commit":{"id":"` + hash + `"},"repository":{"full_name":"team/app"}}`, "push", push},
		"GitLab push":     {`{"object_kind":"push","ref":"refs/heads/release/1.2","after":"` + hash + `","checkout_sha":"` + hash + `","project":{"path_with_namespace":"team/app"},"repository":{"name":"app"}}`, "push", push},
		"tag with a text": {`{"ref":"refs/tags/v1","after":"` + other + `","head_commit":{"id":"` + hash + `"}}`, "tag", map[string]string{"commit": hash, "tag": "v1", "repository": ""}},
		"deleted branch":  {`{"ref":"refs/heads/old","after":"` + none + `"}`, "", nil},
		"another event":   {`{"object_kind":"note","ref":"refs/heads/main","after":"` + hash + `"}`, "", nil},
		"ping":            {`{"zen":"x"}`, "", nil},
	} {
		event, values, err := Parse(http.Header{}, []byte(test.body))
		require.NoError(t, err, name)
		require.Equal(t, test.event, event, name)
		require.Equal(t, test.values, values, name)
	}
	event, _, err := Parse(http.Header{"X-Github-Event": {"create"}}, []byte(`{"ref":"refs/heads/main","after":"`+hash+`"}`))
	require.NoError(t, err)
	require.Empty(t, event)

	for _, branch := range []string{"$(reboot)", "a;b", "a b", "-x", "a`b`", "{{ x }}"} {
		_, _, err := Parse(http.Header{}, []byte(`{"ref":"refs/heads/`+branch+`","after":"`+hash+`"}`))
		require.ErrorIs(t, err, ErrUnsafe, branch)
	}
	_, _, err = Parse(http.Header{}, []byte(`{"ref":"refs/heads/main","after":"$(reboot)"}`))
	require.ErrorIs(t, err, ErrUnsafe)
	_, _, err = Parse(http.Header{}, []byte("payload=%7B"))
	require.ErrorContains(t, err, "application/json")
}

func TestMatches(t *testing.T) {
	values := map[string]string{"branch": "release/1.2"}
	for pattern, expected := range map[string]bool{"": true, "release/*": true, "release/1.2": true, "main": false, "*": false} {
		require.Equal(t, expected, Matches(model.Webhook{Event: "push", Pattern: pattern}, "push", values), pattern)
	}
	require.False(t, Matches(model.Webhook{Event: "tag"}, "push", values))
	require.False(t, Matches(model.Webhook{}, "", nil))
	require.NotEmpty(t, Validate(model.Webhook{Event: "push", Pattern: "["}))
}
