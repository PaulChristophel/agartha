//go:build e2e

// Package e2e tests Agartha together with a real Salt master, a minion with Ansible and PostgreSQL,
// only through Agartha's HTTP API. docker-compose/script/e2e-test.sh starts them and the tests.
package e2e

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	minion = "e2e-minion"
	// startLimit is for Salt to start and accept the minion.
	startLimit = 3 * time.Minute
	runLimit   = 3 * time.Minute
)

type client struct {
	address string
	http    *http.Client
	secret  string
	// header is sent with each request.
	header http.Header
}

// call sends a request as the web pages do, with the session cookie, and returns the status, or 0
// without an answer. No answer may have the secret.
func (c *client) call(t *testing.T, method, path string, input, output any) (int, http.Header) {
	t.Helper()
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		require.NoError(t, err)
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(t.Context(), method, c.address+path, body)
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	maps.Copy(request.Header, c.header)
	response, err := c.http.Do(request)
	if err != nil {
		t.Logf("%s %s: %v", method, path, err)
		return 0, nil
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	for _, form := range []string{c.secret, base64.StdEncoding.EncodeToString([]byte(c.secret))} {
		if bytes.Contains(answer, []byte(form)) {
			t.Fatalf("the answer to %s %s has the secret of the credential", method, path)
		}
	}
	if output != nil && response.StatusCode < http.StatusMultipleChoices {
		require.NoErrorf(t, json.Unmarshal(answer, output), "%s %s", method, path)
	} else if response.StatusCode >= http.StatusBadRequest {
		t.Logf("%s %s answered with status %d: %.500s", method, path, response.StatusCode, answer)
	}
	return response.StatusCode, response.Header
}

// must is a call that has to succeed.
func (c *client) must(t *testing.T, method, path string, input, output any) http.Header {
	t.Helper()
	status, header := c.call(t, method, path, input, output)
	require.Truef(t, status >= http.StatusOK && status < http.StatusMultipleChoices, "%s %s: status %d", method, path, status)
	return header
}

// eventually repeats a check until it succeeds or the time is up.
func eventually(t *testing.T, limit time.Duration, what string, check func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); !check(); time.Sleep(time.Second) {
		require.Truef(t, time.Now().Before(deadline), "not within %s: %s", limit, what)
	}
}

type run struct {
	ID         uint            `json:"id"`
	ScheduleID *uint           `json:"schedule_id"`
	State      string          `json:"state"`
	JID        string          `json:"jid"`
	Minions    []string        `json:"minions"`
	Problems   json.RawMessage `json:"problems"`
	Message    string          `json:"message"`
	CreatedAt  time.Time       `json:"created_at"`
	FinishedAt *time.Time      `json:"finished_at"`
}

func requireSucceeded(t *testing.T, run run) {
	t.Helper()
	require.Equalf(t, "succeeded", run.State, "message %q, problems %s", run.Message, run.Problems)
	require.Equal(t, []string{minion}, run.Minions)
	require.NotEmpty(t, run.JID)
}

type job struct {
	Load    json.RawMessage `json:"load"`
	Returns []struct {
		ID      string          `json:"id"`
		Fun     string          `json:"fun"`
		Success bool            `json:"success"`
		Return  json.RawMessage `json:"return"`
	} `json:"returns"`
}

// result waits for the return of the minion, which Salt stores in the database.
func (c *client) result(t *testing.T, jid string) job {
	t.Helper()
	require.NotEmpty(t, jid)
	var found job
	eventually(t, runLimit, "a return of job "+jid, func() bool {
		found = job{}
		status, _ := c.call(t, http.MethodGet, "/api/v1/jobs/"+jid, nil, &found)
		return status == http.StatusOK && len(found.Returns) > 0
	})
	require.Len(t, found.Returns, 1)
	require.Equal(t, minion, found.Returns[0].ID)
	require.Truef(t, found.Returns[0].Success, "job %s failed: %.2000s", jid, found.Returns[0].Return)
	return found
}

func random(t *testing.T) string {
	t.Helper()
	value := make([]byte, 8)
	_, err := rand.Read(value)
	require.NoError(t, err)
	return hex.EncodeToString(value)
}

func setting(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	require.NotEmptyf(t, value, "%s is not set; start the test with: make test-e2e", name)
	return value
}

func newClient(t *testing.T) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &client{
		address: setting(t, "AGARTHA_E2E_URL"), secret: setting(t, "AGARTHA_E2E_SECRET"),
		http: &http.Client{Jar: jar, Timeout: 30 * time.Second},
	}
}

// signInLocally starts a session of Agartha, without Salt.
func (c *client) signInLocally(t *testing.T) {
	t.Helper()
	c.must(t, http.MethodPost, "/auth/token", map[string]any{
		"username": setting(t, "AGARTHA_E2E_USER"), "password": setting(t, "AGARTHA_E2E_PASSWORD"), "method": "local",
	}, nil)
}

func TestAgarthaWithSalt(t *testing.T) {
	c := newClient(t)
	// Each part needs the ones before.
	for _, part := range []struct {
		name string
		test func(*testing.T, *client)
	}{
		{"sign in", signIn},
		{"run a Salt command", runCommand},
		{"run a playbook with a credential", runPlaybook},
		{"run a playbook with an older Ansible", runOldAnsible},
		{"start a scheduled job", runSchedule},
		{"show the files of the Salt master", readRoots},
		{"apply states written in Agartha", applyTrees},
		{"use what an earlier release saved", afterUpdate},
		{"hold back changes during a freeze", freezeChanges},
		{"report results to Git", reportToGit},
		{"go on with a rollout after a restart", restartRollout},
		{"keep track of a job that Salt just got", restartWhileStarting},
		{"keep track of a job when salt-api stops before it answers", loseAnswer},
		{"go on with a rollout after Salt and the database restart", restartOthers},
	} {
		if !t.Run(part.name, func(t *testing.T) { part.test(t, c) }) {
			t.FailNow()
		}
	}
}

func signIn(t *testing.T, c *client) {
	c.signInLocally(t)
	// This one goes to Salt, whose agartha eauth module checks it.
	eventually(t, startLimit, "a sign-in to Salt", func() bool {
		status, _ := c.call(t, http.MethodPost, "/api/v1/netapi/login", map[string]any{}, nil)
		return status == http.StatusOK
	})
	eventually(t, startLimit, "an answer of the minion", func() bool {
		var answer struct {
			Return []map[string]any `json:"return"`
		}
		status, _ := c.call(t, http.MethodPost, "/api/v1/netapi", []map[string]any{
			{"client": "local", "tgt": minion, "fun": "test.ping", "timeout": 5},
		}, &answer)
		return status == http.StatusOK && len(answer.Return) == 1 && answer.Return[0][minion] == true
	})
}

func runCommand(t *testing.T, c *client) {
	text := random(t)
	var started struct {
		Return []struct {
			JID     string   `json:"jid"`
			Minions []string `json:"minions"`
		} `json:"return"`
	}
	c.must(t, http.MethodPost, "/api/v1/netapi", []map[string]any{
		{"client": "local_async", "tgt": minion, "tgt_type": "glob", "fun": "test.echo", "arg": []string{text}},
	}, &started)
	require.Len(t, started.Return, 1)
	require.Equal(t, []string{minion}, started.Return[0].Minions)
	require.JSONEq(t, `"`+text+`"`, string(c.result(t, started.Return[0].JID).Returns[0].Return))
}

// secretPlaybook prints a hash, which proves that the playbook got the secret.
const secretPlaybook = `- hosts: all
  gather_facts: false
  tasks:
    - ansible.builtin.debug:
        msg: "received {{ e2e_secret | hash('sha256') }}"
`

// received is what secretPlaybook prints.
func (c *client) received() string {
	return fmt.Sprintf("received %x", sha256.Sum256([]byte(c.secret)))
}

func runPlaybook(t *testing.T, c *client) {
	var credential, playbook struct {
		ID uint `json:"id"`
	}
	c.must(t, http.MethodPost, "/api/v1/credentials", map[string]any{
		"name": "End-to-end secret", "kind": "secret_variables",
		"secret": map[string]any{"variables": map[string]any{"e2e_secret": c.secret}},
	}, &credential)
	c.must(t, http.MethodPost, "/api/v1/playbooks", map[string]any{"name": "End-to-end", "content": secretPlaybook}, &playbook)

	var started run
	c.must(t, http.MethodPost, "/api/v1/runs", map[string]any{"name": "End-to-end playbook", "playbook": map[string]any{
		"playbook_id": playbook.ID, "place": "minions", "tgt": minion, "tgtType": "glob", "credentials": []uint{credential.ID},
	}}, &started)
	eventually(t, runLimit, "the end of the playbook", func() bool {
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d?wait=10", started.ID), nil, &started)
		return started.FinishedAt != nil
	})
	requireSucceeded(t, started)

	done := c.result(t, started.JID)
	require.Equal(t, "ansible.playbooks", done.Returns[0].Fun)
	require.Contains(t, string(done.Returns[0].Return), c.received())
	// The job names the file with the secret instead. The calls above and below look for the secret.
	require.Contains(t, string(done.Load), "@/var/cache/salt/agartha/playbooks/secrets-")
	searchSecret(t, c, started.JID)
}

// runOldAnsible runs a playbook from a runner, with its own Ansible and with the oldest supported one.
func runOldAnsible(t *testing.T, c *client) {
	var inventory, playbook struct {
		ID uint `json:"id"`
	}
	c.must(t, http.MethodPost, "/api/v1/inventories", map[string]any{
		"name": "End-to-end devices", "tgt": minion, "tgtType": "devices",
		"devices": map[string]any{"devices": []map[string]any{
			{"name": "device", "variables": map[string]any{"ansible_connection": "local"}},
		}},
	}, &inventory)
	c.must(t, http.MethodPost, "/api/v1/playbooks", map[string]any{"name": "End-to-end version", "content": `- hosts: all
  tasks:
    - ansible.builtin.debug:
        msg: "Ansible {{ ansible_version.full }}"
`}, &playbook)
	start := func(environment string) run {
		var started run
		c.must(t, http.MethodPost, "/api/v1/runs", map[string]any{"name": "End-to-end version", "playbook": map[string]any{
			"playbook_id": playbook.ID, "place": "runner", "tgt": fmt.Sprint(inventory.ID), "tgtType": "inventory", "environment": environment,
		}}, &started)
		eventually(t, runLimit, "the end of the playbook", func() bool {
			c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/runs/%d?wait=10", started.ID), nil, &started)
			return started.FinishedAt != nil
		})
		return started
	}
	for environment, version := range map[string]string{"": "Ansible 2.22.", "2.16": "Ansible 2.16."} {
		done := start(environment)
		requireSucceeded(t, done)
		require.Contains(t, string(c.result(t, done.JID).Returns[0].Return), version)
	}
	missing := start("1.0")
	require.Equal(t, "failed", missing.State)
	// result only takes jobs that succeeded. The run has finished, so the return is there.
	var failed job
	c.must(t, http.MethodGet, "/api/v1/jobs/"+missing.JID, nil, &failed)
	require.Len(t, failed.Returns, 1)
	require.Contains(t, string(failed.Returns[0].Return), "no Ansible environment 1.0. It has: 2.16")
}

// searchSecret reads what Agartha shows about jobs and credentials. The client fails if the secret
// is in any of it.
func searchSecret(t *testing.T, c *client, jid string) {
	for _, path := range []string{"/api/v1/credentials", "/api/v1/runs", "/api/v1/playbooks", "/api/v1/audit_log"} {
		c.must(t, http.MethodGet, path, nil, nil)
	}
	// All jobs, because Agartha starts several to deliver the credential.
	for path, wanted := range map[string]string{
		"/api/v1/jid?load_load=true":                              jid,
		"/api/v1/salt_return?load_return=true&load_full_ret=true": jid,
		"/api/v1/salt_event/?load_data=true":                      "salt/job/" + jid + "/new",
		"/api/v1/salt_cache?load_data=true":                       minion,
	} {
		all := strings.Builder{}
		for page, pages := 1, 1; page <= pages; page++ {
			var listed struct {
				Paging struct {
					NumPages int `json:"num_pages"`
				} `json:"paging"`
				Results json.RawMessage `json:"results"`
			}
			c.must(t, http.MethodGet, fmt.Sprintf("%s&per_page=50&page=%d", path, page), nil, &listed)
			pages = listed.Paging.NumPages
			all.Write(listed.Results)
		}
		// Otherwise the search would find nothing because it looked at nothing.
		require.Containsf(t, all.String(), wanted, "%s doesn't list the playbook's job", path)
	}
}

func runSchedule(t *testing.T, c *client) {
	text := random(t)
	var saved, schedule struct {
		ID      uint `json:"id"`
		LastRun *run `json:"last_run"`
	}
	header := c.must(t, http.MethodPost, "/api/v1/saved_jobs", map[string]any{
		"name": "End-to-end schedule", "command": map[string]any{
			"client": "local", "async": true, "tgt": minion, "tgtType": "glob", "fun": "test.echo", "args": []string{text},
		},
	}, &saved)
	// The clock of the containers can differ, such as in a virtual machine.
	now, err := http.ParseTime(header.Get("Date"))
	require.NoError(t, err)
	due := now.Add(5 * time.Second)
	c.must(t, http.MethodPost, "/api/v1/schedules", map[string]any{
		"job_id": saved.ID, "run_at": due, "time_zone": "UTC", "enabled": true, "time_limit": 2, "notify": "never",
	}, &schedule)
	require.Nil(t, schedule.LastRun)

	eventually(t, runLimit, "the end of the scheduled job", func() bool {
		c.must(t, http.MethodGet, fmt.Sprintf("/api/v1/schedules/%d", schedule.ID), nil, &schedule)
		return schedule.LastRun != nil && schedule.LastRun.FinishedAt != nil
	})
	requireSucceeded(t, *schedule.LastRun)
	require.False(t, schedule.LastRun.CreatedAt.Before(due), "the job started before its time")
	require.JSONEq(t, `"`+text+`"`, string(c.result(t, schedule.LastRun.JID).Returns[0].Return))
}
