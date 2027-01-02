package gitreport

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/gitsource"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestLocate(t *testing.T) {
	reporter := New(nil, nil, gitsource.NewHosts([]string{"github.com", "acme.ghe.com", "git.example.com", "git.example.com:8443"}))
	for _, test := range []struct{ server, url, api, problem string }{
		{model.GitHub, "https://github.com/team/plays", "https://api.github.com/repos/team/plays", ""},
		{model.GitHub, "https://GitHub.com/team/plays.git", "https://api.github.com/repos/team/plays", ""},
		{model.GitHub, "https://acme.ghe.com/team/plays", "https://api.acme.ghe.com/repos/team/plays", ""},
		{model.GitHub, "https://git.example.com/team/plays/", "https://git.example.com/api/v3/repos/team/plays", ""},
		{model.GitLab, "https://git.example.com/a/b/plays", "https://git.example.com/api/v4/projects/a%2Fb%2Fplays", ""},
		{model.Gitea, "https://git.example.com:8443/team/plays", "https://git.example.com:8443/api/v1/repos/team/plays", ""},
		{model.Gitea, "https://git.example.com/code/team/plays", "https://git.example.com/code/api/v1/repos/team/plays", ""},
		{model.GitHub, "https://github.com/team/plays/tree/main", "", "must be that of a repository"},
		{model.GitHub, "https://github.com/team", "", "must be that of a repository"},
		{model.GitLab, "https://git.example.com/../plays", "", "must be that of a repository"},
		{model.GitHub, "http://github.com/team/plays", "", "must start with https://"},
		{model.GitHub, "https://me:secret@github.com/team/plays", "", "hold no credentials"},
		{model.GitHub, "https://github.com/team/plays?x=1", "", "must start with"},
		{model.GitHub, "https://evil.example.com/team/plays", "", "not allowed"},
		{model.GitHub, "https://git.example.com:9000/team/plays", "", "not allowed"},
		{"svn", "https://github.com/team/plays", "", "must be github"},
	} {
		found, err := reporter.locate(model.GitReport{Server: test.server, URL: test.url})
		if test.problem != "" {
			require.ErrorContainsf(t, err, test.problem, "%s", test.url)
			continue
		}
		require.NoErrorf(t, err, "%s", test.url)
		require.Equal(t, test.api, found.api(test.server))
	}
	report := model.GitReport{Server: model.Gitea, URL: "https://git.example.com/code/Team/plays"}
	require.True(t, reporter.Same(report, "team/plays"))
	require.False(t, reporter.Same(report, "fork/plays"))
	require.False(t, reporter.Same(report, ""))
}

// server answers requests over HTTPS, and is the only host that the reporter may reach.
func server(t *testing.T, answer http.HandlerFunc) (*Reporter, string) {
	t.Helper()
	git := httptest.NewTLSServer(answer)
	t.Cleanup(git.Close)
	host := strings.TrimPrefix(git.URL, "https://")
	return NewWithTransport(nil, nil, gitsource.NewHosts([]string{host}), git.Client().Transport), git.URL
}

func (r *Reporter) try(t *testing.T, kind, address string, input map[string]string) error {
	t.Helper()
	where, err := r.locate(model.GitReport{Server: kind, URL: address + "/team/plays"})
	require.NoError(t, err)
	return r.send(t.Context(), kind, where, http.MethodPost, "/statuses/abc", "the-token", input)
}

func TestSend(t *testing.T) {
	for kind, want := range map[string]struct{ path, header, value string }{
		model.GitHub: {"/api/v3/repos/team/plays/statuses/abc", "Authorization", "Bearer the-token"},
		model.GitLab: {"/api/v4/projects/team%2Fplays/statuses/abc", "PRIVATE-TOKEN", "the-token"},
		model.Gitea:  {"/api/v1/repos/team/plays/statuses/abc", "Authorization", "token the-token"},
	} {
		got := map[string]string{}
		reporter, address := server(t, func(w http.ResponseWriter, request *http.Request) {
			if request.URL.EscapedPath() != want.path || request.Header.Get(want.header) != want.value || request.Method != http.MethodPost {
				w.WriteHeader(http.StatusTeapot)
				return
			}
			_ = json.NewDecoder(request.Body).Decode(&got)
			w.WriteHeader(http.StatusCreated)
		})
		require.NoError(t, reporter.try(t, kind, address, map[string]string{"state": "success"}), kind)
		require.Equal(t, map[string]string{"state": "success"}, got)
	}
}

func TestRefusals(t *testing.T) {
	for _, test := range []struct {
		kind   string
		status int
		header string
		body   string
		again  bool
		text   string
	}{
		{model.GitHub, 401, "", `{"message":"Bad credentials"}`, false, "status 401 (Bad credentials). The token is wrong"},
		{model.GitHub, 404, "", `{"message":"Not Found"}`, false, "may write commit statuses"},
		{model.GitHub, 403, "", "", false, "may write commit statuses"},
		{model.GitHub, 403, "Retry-After", "", true, "status 403"},
		{model.GitHub, 422, "", `{"message":"No commit found"}`, false, "No commit found"},
		{model.GitHub, 502, "", "<html>", true, "status 502"},
		{model.GitLab, 409, "", "", true, "status 409"},
		{model.GitLab, 400, "", `{"message":{"state":["is invalid"]}}`, false, "status 400"},
		{model.GitLab, 400, "", `{"message":"Cannot transition status via :run from :running (Reason(s): x)"}`, false, ""},
		{model.Gitea, 400, "", `{"message":"the-token is bad"}`, false, "status 400"},
	} {
		reporter, address := server(t, func(w http.ResponseWriter, _ *http.Request) {
			if test.header != "" {
				w.Header().Set(test.header, "60")
			}
			w.WriteHeader(test.status)
			_, _ = w.Write([]byte(test.body))
		})
		err := reporter.try(t, test.kind, address, map[string]string{})
		if test.text == "" {
			require.NoError(t, err)
			continue
		}
		require.ErrorContains(t, err, test.text)
		require.NotContains(t, err.Error(), "the-token")
		_, again := errors.AsType[RetryError](err)
		require.Equalf(t, test.again, again, "status %d", test.status)
	}
}

func TestTokenStaysOnItsServer(t *testing.T) {
	reached := false
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	reporter, address := server(t, func(w http.ResponseWriter, request *http.Request) {
		http.Redirect(w, request, other.URL, http.StatusTemporaryRedirect)
	})
	require.ErrorContains(t, reporter.try(t, model.GitHub, address, map[string]string{}), "may have moved")
	require.False(t, reached)

	reporter, address = server(t, nil)
	where, err := reporter.locate(model.GitReport{Server: model.GitHub, URL: address + "/team/plays"})
	require.NoError(t, err)
	where.host = "127.0.0.1:1"
	err = reporter.send(t.Context(), model.GitHub, where, http.MethodGet, "", "the-token", nil)
	require.ErrorContains(t, err, "can't be reached")
	_, again := errors.AsType[RetryError](err)
	require.True(t, again)
}

func TestShorten(t *testing.T) {
	require.Equal(t, "short", shorten("short", 5))
	require.Equal(t, "lön…", shorten("lönger", 4))
}
