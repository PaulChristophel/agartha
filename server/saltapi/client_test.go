package saltapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestPayload(t *testing.T) {
	for _, test := range []struct {
		name    string
		command model.JobCommand
		want    string
	}{
		{
			"minions", model.JobCommand{Client: "local", Async: true, Tgt: " a, b,", TgtType: "list", Fun: "test.ping", Timeout: "9"},
			`{"client":"local_async","fun":"test.ping","tgt":["a","b"],"tgt_type":"list","timeout":9}`,
		},
		{
			"a batch is never asynchronous", model.JobCommand{Client: "local", Async: true, Batch: "10%", Tgt: "*", TgtType: "glob", Fun: "state.apply", Kwargs: map[string]any{"test": true}},
			`{"client":"local_batch","fun":"state.apply","tgt":"*","tgt_type":"glob","timeout":30,"batch":"10%","kwarg":{"test":true}}`,
		},
		{
			"runners need both kinds of arguments", model.JobCommand{Client: "runner", Async: true, Batch: "2", Fun: "jobs.active", Args: []any{1}},
			`{"client":"runner_async","fun":"jobs.active","arg":[1],"kwarg":{}}`,
		},
		{
			"several functions", model.JobCommand{Client: "local", Tgt: "*", TgtType: "glob", Fun: "state.sls,cmd.run", Args: []any{[]any{"web", map[string]any{"__kwarg__": true, "test": true}}, []any{"id"}}},
			`{"client":"local","fun":["state.sls","cmd.run"],"tgt":"*","tgt_type":"glob","arg":[["web",{"__kwarg__":true,"test":true}],["id"]]}`,
		},
		{
			"several functions without arguments", model.JobCommand{Client: "local", Tgt: "*", TgtType: "glob", Fun: "test.ping, test.version"},
			`{"client":"local","fun":["test.ping","test.version"],"tgt":"*","tgt_type":"glob","arg":[[],[]]}`,
		},
		{
			"salt-ssh", model.JobCommand{Client: "ssh", Async: true, Tgt: "*", TgtType: "glob", Fun: "test.ping"},
			`{"client":"ssh","fun":"test.ping","tgt":"*","tgt_type":"glob"}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := json.Marshal(Payload(test.command))
			require.NoError(t, err)
			require.JSONEq(t, test.want, string(got))
		})
	}
}

func TestSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/salt/login" && string(body) == `{"eauth":"agartha","password":"secret","username":"me"}`:
			_, _ = w.Write([]byte(`{"return":[{"user":"me","token":"t1","perms":[".*"]}]}`))
		case r.URL.Path == "/salt/logout" && r.Header.Get("X-Auth-Token") == "t1":
			_, _ = w.Write([]byte(`{"return":"Your token has been cleared"}`))
		case r.URL.Path == "/salt/" && r.Header.Get("X-Auth-Token") == "t1":
			_, _ = w.Write([]byte(`{"return":[{"jid":"7","minions":["a"]}]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer server.Close()
	client := New(config.SaltOptions{URL: server.URL + "/salt"})

	_, _, err := client.Login(t.Context(), "me", "wrong", "agartha")
	require.ErrorIs(t, err, ErrDenied)
	session, permissions, err := client.Login(t.Context(), "me", "secret", "agartha")
	require.NoError(t, err)
	require.Equal(t, []any{".*"}, permissions)
	started, err := session.Start(t.Context(), model.JobCommand{Client: "local", Tgt: "a", TgtType: "glob", Fun: "test.ping"})
	require.NoError(t, err)
	require.Equal(t, Started{JID: "7", Minions: []string{"a"}}, started)
	require.NoError(t, session.Logout(t.Context()))

	server.Close()
	_, err = session.Start(t.Context(), model.JobCommand{Client: "local"})
	require.ErrorContains(t, err, "can't be reached")
	require.NotContains(t, err.Error(), "http://")
}
