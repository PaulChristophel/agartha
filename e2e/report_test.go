//go:build e2e

package e2e

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// forge calls the API of Forgejo as its administrator.
func forge(t *testing.T, method, path string, input, output any) {
	t.Helper()
	certificate, err := os.ReadFile(setting(t, "AGARTHA_E2E_GIT_CERTIFICATE"))
	require.NoError(t, err)
	trusted := x509.NewCertPool()
	require.True(t, trusted.AppendCertsFromPEM(certificate))
	git := http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: trusted}}}
	encoded, err := json.Marshal(input)
	require.NoError(t, err)
	request, err := http.NewRequestWithContext(t.Context(), method, setting(t, "AGARTHA_E2E_GIT_URL")+"/api/v1"+path, bytes.NewReader(encoded))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.SetBasicAuth(setting(t, "AGARTHA_E2E_USER"), setting(t, "AGARTHA_E2E_PASSWORD"))
	response, err := git.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Lessf(t, response.StatusCode, http.StatusMultipleChoices, "%s %s", method, path)
	if output != nil {
		require.NoError(t, json.NewDecoder(response.Body).Decode(output))
	}
}

// reportToGit pushes to a repository on Forgejo, whose webhook starts two jobs. The commit has to show the
// result of each.
func reportToGit(t *testing.T, c *client) {
	user := setting(t, "AGARTHA_E2E_USER")
	// Agartha reaches Forgejo under another name than the test does.
	repository := "https://forgejo:3000/" + user + "/plays"
	forge(t, http.MethodPost, "/user/repos", map[string]any{"name": "plays", "auto_init": true, "default_branch": "main"}, nil)
	var token struct {
		SHA1 string `json:"sha1"`
	}
	// The narrowest scope that Forgejo has for this.
	forge(t, http.MethodPost, "/users/"+user+"/tokens", map[string]any{"name": "statuses", "scopes": []string{"write:repository"}}, &token)
	credential := c.save(t, "/api/v1/credentials", map[string]any{
		"name": "Commit statuses", "kind": "git_token", "secret": map[string]any{"token": token.SHA1},
	})
	report := map[string]any{"server": "gitea", "url": repository, "credential_id": credential, "label": ""}
	c.must(t, http.MethodPost, "/api/v1/schedules/report/check", report, nil)
	status, _ := c.call(t, http.MethodPost, "/api/v1/schedules/report/check", map[string]any{
		"server": "gitea", "url": repository + "-missing", "credential_id": credential,
	}, nil)
	require.Equal(t, http.StatusBadGateway, status)

	for name, command := range map[string]string{"works": "sleep 15", "breaks": "exit 3"} {
		var schedule struct {
			Webhook struct {
				Path   string `json:"path"`
				Secret string `json:"secret"`
			} `json:"webhook"`
		}
		c.must(t, http.MethodPost, "/api/v1/schedules", map[string]any{
			"job_id": c.saveCommand(t, "End-to-end report "+name, "cmd.run", command), "webhook": map[string]any{"event": "push"},
			"time_zone": "UTC", "enabled": true, "time_limit": 5, "notify": "never", "report": report,
		}, &schedule)
		forge(t, http.MethodPost, "/repos/"+user+"/plays/hooks", map[string]any{
			"type": "forgejo", "active": true, "events": []string{"push"},
			"config": map[string]any{"url": "http://agartha:8080" + schedule.Webhook.Path, "content_type": "json", "secret": schedule.Webhook.Secret},
		}, nil)
	}
	var pushed struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	forge(t, http.MethodPost, "/repos/"+user+"/plays/contents/site.yml", map[string]any{
		"branch": "main", "message": "Add a playbook", "content": base64.StdEncoding.EncodeToString([]byte(secretPlaybook)),
	}, &pushed)

	type mark struct {
		Context     string `json:"context"`
		Status      string `json:"status"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	seen := map[string]bool{}
	latest := map[string]mark{}
	eventually(t, runLimit, "the results at the commit", func() bool {
		var marks []mark
		forge(t, http.MethodGet, fmt.Sprintf("/repos/%s/plays/commits/%s/statuses?sort=oldest", user, pushed.Commit.SHA), nil, &marks)
		for _, found := range marks {
			seen[found.Context+" "+found.Status] = true
			if found.Status != "pending" {
				latest[found.Context] = found
			}
		}
		return len(latest) == 2
	})
	require.True(t, seen["agartha/End-to-end report works pending"], "%v", seen)
	works, breaks := latest["agartha/End-to-end report works"], latest["agartha/End-to-end report breaks"]
	require.Equal(t, "success", works.Status)
	require.Equal(t, "Succeeded on 1 minion", works.Description)
	require.Contains(t, works.TargetURL, "https://agartha.example.com/job/")
	require.Equal(t, "failure", breaks.Status)
	require.Equal(t, "Failed on 1 of 1 minion", breaks.Description)
}
