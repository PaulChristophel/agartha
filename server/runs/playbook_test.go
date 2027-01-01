package runs

import (
	"context"
	"encoding/json"
	"github.com/PaulChristophel/agartha/server/credentials"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/model/custom"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const (
	base       = folder + "/12-v3-abcdef012345"
	silent     = "silent" // Minions with this answer are down.
	testToken  = "token"
	writtenOut = `{"result":true}`
)

// fakeSalt turns each command into a job with the next of the prepared answers.
type fakeSalt struct {
	t       *testing.T
	answers []map[string]string
	sent    []map[string]any
	denied  bool
	// broken makes salt-ssh fail as a whole.
	broken bool
}

func (f *fakeSalt) RoundTrip(request *http.Request) (*http.Response, error) {
	response := httptest.NewRecorder()
	if f.denied {
		response.WriteHeader(http.StatusUnauthorized)
		return response.Result(), nil
	}
	var commands []map[string]any
	require.NoError(f.t, json.NewDecoder(request.Body).Decode(&commands))
	require.Equal(f.t, testToken, request.Header.Get("X-Auth-Token"))
	f.sent = append(f.sent, commands...)
	require.LessOrEqual(f.t, len(f.sent), len(f.answers), "unexpected command %v", commands)
	if commands[0]["client"] == "ssh" && f.broken {
		response.WriteHeader(http.StatusInternalServerError)
		return response.Result(), nil
	}
	if commands[0]["client"] == "ssh" {
		// salt-ssh answers with the results themselves.
		returned := map[string]any{}
		for id, answer := range f.answers[len(f.sent)-1] {
			returned[id] = json.RawMessage(answer)
		}
		require.NoError(f.t, json.NewEncoder(response).Encode(map[string]any{"return": []any{returned}}))
		return response.Result(), nil
	}
	started := map[string]any{}
	if minions := f.answers[len(f.sent)-1]; len(minions) > 0 {
		started = map[string]any{"jid": strconv.Itoa(len(f.sent)), "minions": sortedKeys(minions)}
	}
	require.NoError(f.t, json.NewEncoder(response).Encode(map[string]any{"return": []any{started}}))
	return response.Result(), nil
}

func (f *fakeSalt) results(_ context.Context, jid string) ([]result, error) {
	number, _ := strconv.Atoi(jid)
	found := []result{}
	for _, id := range sortedKeys(f.answers[number-1]) {
		if answer := f.answers[number-1][id]; answer != silent {
			var data any
			require.NoError(f.t, json.Unmarshal([]byte(answer), &data))
			found = append(found, result{ID: id, Success: true, Return: custom.JSON{Data: data}})
		}
	}
	return found, nil
}

func (f *fakeSalt) outcomes(ctx context.Context, jid string) ([]result, error) {
	return f.results(ctx, jid)
}

func (f *fakeSalt) job(context.Context, string) (bool, []string, error) { return false, nil, nil }

func (f *fakeSalt) count(ctx context.Context, jid string) (int64, error) {
	found, err := f.results(ctx, jid)
	return int64(len(found)), err
}

// newTestService answers without a network, so that time can be faked.
func newTestService(t *testing.T, answers ...map[string]string) (*Service, *saltapi.Session, *fakeSalt) {
	salt := &fakeSalt{t: t, answers: answers}
	client := saltapi.NewWithTransport("http://salt", salt)
	return &Service{records: salt, salt: client, log: zap.NewNop(), pollInterval: time.Second}, client.Session(testToken), salt
}

var single = playbooks.Detail{ID: 12, ContentVersion: 3, Content: "- hosts: all\n", Checksum: "abcdef0123456789"}

func project() playbooks.Detail {
	detail := single
	detail.Archive, detail.Entry = []byte("PK"), "plays/site.yml"
	return detail
}

func asJSON(t *testing.T, value any) string {
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return string(encoded)
}

func TestStartOnMinionsCopiesThenRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t,
			map[string]string{"web1": writtenOut, "web2": writtenOut, "web3": silent},
			map[string]string{"web1": writtenOut, "web2": `{"result":false,"comment":"disk full"}`},
			map[string]string{"web1": `{}`},
		)
		got, err := service.startOnMinions(t.Context(), session, single, model.PlaybookJob{
			Tgt: "web*", TgtType: "glob", Groups: []string{"web", "db", "web"}, Variables: map[string]any{"who": "me"}, Tags: "a,b", Check: true,
		}, credentials.Bundle{})
		require.NoError(t, err)
		require.Equal(t, launch{jid: "3", minions: []string{"web1"}, problems: []model.RunProblem{
			{Minion: "web3", Message: "The minion did not answer."},
			{Minion: "web2", Message: "disk full"},
		}}, got)

		inventory := salt.sent[0]
		require.Equal(t, "local_async", inventory["client"])
		require.Equal(t, "web*", inventory["tgt"])
		require.Equal(t, []any{folder + "/inventory+db+web.json"}, inventory["arg"])
		written := object(inventory["kwarg"])
		require.JSONEq(t, `{"all":{"hosts":{"localhost":{"ansible_connection":"local"}},
			"children":{"agartha_minion":{"hosts":{"localhost":{}},"vars":{"ansible_group_priority":0,"ansible_python_interpreter":`+asJSON(t, saltPython)+`}},"db":{"hosts":{"localhost":{}}},"web":{"hosts":{"localhost":{}}}}}}`, written["contents"].(string))
		require.Equal(t, "0600", written["mode"])
		require.Equal(t, "0700", written["dir_mode"])
		require.Equal(t, []any{"web1", "web2"}, salt.sent[1]["tgt"])
		require.Equal(t, single.Content, object(salt.sent[1]["kwarg"])["contents"])
		require.JSONEq(t, `{"client":"local_async","fun":"ansible.playbooks","tgt":["web1"],"tgt_type":"list","arg":["`+base+`.yml"],
			"kwarg":{"inventory":"`+folder+`/inventory+db+web.json","extra_vars":{"who":"me"},"tags":"a,b","check":true,"diff":true}}`, asJSON(t, salt.sent[2]))
	})
}

func TestStartOnMinionsSendsProjectsOnlyWhereMissing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t,
			map[string]string{"web1": writtenOut, "web2": writtenOut, "web3": writtenOut},
			map[string]string{"web1": `["` + base + `.zip"]`, "web2": `[]`, "web3": silent},
			map[string]string{"web2": `true`, "web3": `"Traceback"`},
			map[string]string{"web1": `["plays/site.yml"]`, "web2": `["plays/site.yml"]`},
			map[string]string{"web1": `{}`, "web2": `{}`},
		)
		got, err := service.startOnMinions(t.Context(), session, project(), model.PlaybookJob{Tgt: "web*", TgtType: "glob"}, credentials.Bundle{})
		require.NoError(t, err)
		require.Equal(t, []model.RunProblem{{Minion: "web3", Message: "Traceback"}}, got.problems)
		require.JSONEq(t, `{"name":"12-v3-abcdef012345.zip","type":"f","size":"2b","maxdepth":1}`, asJSON(t, salt.sent[1]["kwarg"]))
		require.Equal(t, []any{"web2", "web3"}, salt.sent[2]["tgt"])
		require.JSONEq(t, `{"instr":"UEs=","outfile":"`+base+`.zip"}`, asJSON(t, salt.sent[2]["kwarg"]))
		require.Equal(t, []any{"web1", "web2"}, salt.sent[3]["tgt"])
		require.Equal(t, []any{base + ".zip", base}, salt.sent[3]["arg"])
		require.Equal(t, []any{base + "/plays/site.yml"}, salt.sent[4]["arg"])
		require.JSONEq(t, `{"inventory":"`+folder+`/inventory.json","rundir":"`+base+`"}`, asJSON(t, salt.sent[4]["kwarg"]))
	})
}

func TestStartOnMinionsInstallsRequirements(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		unpacked := `["plays/site.yml"]`
		service, session, salt := newTestService(t,
			map[string]string{"a": writtenOut, "b": writtenOut, "c": writtenOut},
			map[string]string{"a": `["` + base + `.zip"]`, "b": `["` + base + `.zip"]`, "c": `["` + base + `.zip"]`},
			map[string]string{"a": unpacked, "b": unpacked, "c": unpacked},
			map[string]string{"a": `{"retcode":0}`, "b": `{"retcode":1,"stderr":"[WARNING]: old\n\u001b[31m[ERROR]: no route\u001b[0m","stdout":"x"}`, "c": silent},
			map[string]string{"a": `{}`},
		)
		playbook := project()
		playbook.Requirements = []playbooks.Requirement{{File: "requirements.yml", Type: "role"}, {File: "requirements.yml", Type: "collection"}}
		begin := time.Now()
		got, err := service.startOnMinions(t.Context(), session, playbook, model.PlaybookJob{Tgt: "*", TgtType: "glob"}, credentials.Bundle{})
		require.NoError(t, err)
		require.Equal(t, []model.RunProblem{
			{Minion: "b", Message: "The requirements can't be installed: [ERROR]: no route"},
			{Minion: "c", Message: "The requirements were not installed in time (job 4)."},
		}, got.problems)
		require.Greater(t, time.Since(begin), installTime)
		script := salt.sent[3]["arg"].([]any)[0].(string)
		require.Contains(t, script, "ansible-galaxy role install -r 'requirements.yml' -p 'plays/roles' </dev/null\n"+
			"ansible-galaxy collection install -r 'requirements.yml' -p 'plays/collections' </dev/null\n"+
			"touch 'plays/.agartha-requirements'")
		require.Equal(t, base, object(salt.sent[3]["kwarg"])["cwd"])
		playbook.Entry = "site.yml"
		require.Contains(t, requirementsScript(playbook, ""), "-p './roles'")
		require.Contains(t, requirementsScript(playbook, "https://galaxy.example.com/api/"),
			"ansible-galaxy collection install --server 'https://galaxy.example.com/api/' -r 'requirements.yml'")
	})
}

func TestStartOnMinionsWithoutReadyMinions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, _ := newTestService(t, map[string]string{"web1": silent}, map[string]string{})
		job := model.PlaybookJob{Tgt: "web*", TgtType: "glob"}
		got, err := service.startOnMinions(t.Context(), session, single, job, credentials.Bundle{})
		require.NoError(t, err)
		require.Empty(t, got.jid)
		require.Len(t, got.problems, 1)
		_, err = service.startOnMinions(t.Context(), session, single, job, credentials.Bundle{})
		require.ErrorIs(t, err, errNoMatch)
	})
}

func TestStartOnMaster(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t, map[string]string{"web2": silent, "web1": `true`}, map[string]string{"master": `{}`})
		service.GalaxyServer = func() string { return "https://galaxy.example.com/" }
		got, err := service.startOnMaster(t.Context(), session, single, model.PlaybookJob{
			Tgt: "web*", TgtType: "glob", Groups: []string{"web", "db", "web"}, Variables: map[string]any{"who": "it's {{ me }}"}, Tags: "a,b", Check: true,
		}, credentials.Bundle{})
		require.NoError(t, err)
		require.Equal(t, launch{jid: "2", onMaster: true, reached: []string{"web1"}, problems: []model.RunProblem{{Minion: "web2", Message: noAnswer}}}, got)

		command := salt.sent[1]
		require.Equal(t, "runner_async", command["client"])
		require.Equal(t, "salt.cmd", command["fun"])
		args := command["arg"].([]any)
		require.Equal(t, "cmd.run_all", args[0])
		script := args[1].(string)
		require.Regexp(t, `^# Agartha playbook 12 version 3 run [0-9a-f]{32}\n`, script)
		// What users enter must not become part of the script.
		require.NotContains(t, script, "{{")
		// The shell quotes the program with single quotes, so none may be in it.
		require.Equal(t, 2, strings.Count(strings.SplitN(script, "exec python3 -c ", 2)[1], "'"))
		run := strings.Fields(strings.SplitN(script, "\n", 2)[0])[7]
		require.True(t, strings.HasSuffix(script, "' "+run+" master"))

		var job map[string]any
		require.NoError(t, json.Unmarshal([]byte(object(command["kwarg"])["stdin"].(string)), &job))
		files := object(job["files"])
		require.Contains(t, files["reporter.py"], "fire_event")
		require.Contains(t, files["agartha_progress.py"], "CallbackModule")
		delete(job, "files")
		require.JSONEq(t, `{"check":true,"diff":true,"forks":0,"verbosity":0,"credentials":null,"user":"","tags":"a,b","skip-tags":"","limit":"","variables":{"who":"it's {{ me }}"},
			"inventory":{"all":{"hosts":{"web1":{}},"vars":{"ansible_connection":"agartha_salt"},
				"children":{"db":{"hosts":{"web1":{}}},"web":{"hosts":{"web1":{}}}}}},
			"requirements":[],"entry":"playbook.yml","content":"- hosts: all\n","archive":null,"galaxy_server":"https://galaxy.example.com/"}`, asJSON(t, job))
	})
}

func TestStartOnMasterSendsProjects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t, map[string]string{"web1": `true`}, map[string]string{"master": `{}`})
		_, err := service.startOnMaster(t.Context(), session, project(), model.PlaybookJob{Tgt: "web*", TgtType: "glob"}, credentials.Bundle{})
		require.NoError(t, err)
		var job map[string]any
		require.NoError(t, json.Unmarshal([]byte(object(salt.sent[1]["kwarg"])["stdin"].(string)), &job))
		require.Equal(t, []any{"plays/site.yml", "", "UEs="}, []any{job["entry"], job["content"], job["archive"]})
		require.Equal(t, map[string]any{}, job["variables"])
	})
}

func TestStopOnMaster(t *testing.T) {
	answer := ""
	client := saltapi.NewWithTransport("http://salt", roundTrip(func(request *http.Request) *http.Response {
		var commands []map[string]any
		require.NoError(t, json.NewDecoder(request.Body).Decode(&commands))
		script := commands[0]["arg"].([]any)[1].(string)
		require.Equal(t, 2, strings.Count(script, "'"))
		require.True(t, strings.HasSuffix(script, "' ab12"))
		response := httptest.NewRecorder()
		_, _ = response.WriteString(`{"return":[` + answer + `]}`)
		return response.Result()
	}))
	service := &Service{salt: client}
	for output, expected := range map[string]bool{"stopping\\n": true, "not running\\n": false} {
		answer = `{"stdout":"` + output + `","stderr":"","retcode":0}`
		stopped, err := service.StopOnMaster(t.Context(), testToken, "ab12")
		require.NoError(t, err)
		require.Equal(t, expected, stopped)
	}
	answer = `{"stdout":"","stderr":"python3: not found","retcode":127}`
	_, err := service.StopOnMaster(t.Context(), testToken, "ab12")
	require.ErrorContains(t, err, "python3: not found")
	_, err = service.StopOnMaster(t.Context(), testToken, "a; id")
	require.ErrorContains(t, err, "no valid ID")
}

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(request *http.Request) (*http.Response, error) { return f(request), nil }
