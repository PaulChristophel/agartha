package saltTrees

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const token = "0123456789abcdef0123456789abcdef01234567"

type fakeSalt struct {
	t      *testing.T
	want   model.JobCommand
	answer string
	err    error
}

func (f fakeSalt) Call(_ context.Context, command model.JobCommand) ([]any, error) {
	require.Equal(f.t, f.want, command)
	var answers []any
	if f.answer != "" {
		require.NoError(f.t, json.Unmarshal([]byte(f.answer), &answers))
	}
	return answers, f.err
}

func TestMaster(t *testing.T) {
	gin.SetMode(gin.TestMode)
	listStates := model.JobCommand{Client: "wheel", Fun: "file_roots.list_roots"}
	readPillar := model.JobCommand{Client: "wheel", Fun: "pillar_roots.read", Args: []any{"web/init.sls", "base"}}
	for _, test := range []struct {
		name   string
		path   string
		limits bool
		want   model.JobCommand
		answer string
		err    error
		status int
		body   string
	}{
		{
			name: "lists the files by environment", path: "/states", limits: true, want: listStates,
			answer: `[{"data": {"success": true, "return": {"dev": [], "base": [{"/srv/salt": {"web": {"init.sls": "f", "files": {"a.png": "f"}}, "top.sls": "f", ".git": {"HEAD": "f"}}, "/srv/formulas": {}}]}}}]`,
			status: 200,
			body:   `[{"saltenv":"base","path":"/srv/formulas","files":[]},{"saltenv":"base","path":"/srv/salt","files":["top.sls","web/files/a.png","web/init.sls"]}]`,
		},
		{
			name: "keeps the order in which Salt searches", path: "/pillar/file?saltenv=base&path=web/init.sls", want: readPillar,
			answer: `[{"data": {"success": true, "return": [{"/srv/z/web/init.sls": "a: 1"}, {"/srv/a/web/init.sls": "a: 2"}]}}]`,
			status: 200,
			body:   `[{"path":"/srv/z/web/init.sls","content":"a: 1"},{"path":"/srv/a/web/init.sls","content":"a: 2"}]`,
		},
		{name: "shows no binary files", path: "/pillar/file?saltenv=base&path=web/init.sls", want: readPillar, answer: `[{"data": {"success": true, "return": []}}]`, status: 200, body: `[]`},
		{name: "refuses large files", path: "/pillar/file?saltenv=base&path=web/init.sls", want: readPillar, answer: `[{"data": {"success": true, "return": [{"/srv/a": "` + strings.Repeat("a", maxShown+1) + `"}]}}]`, status: 502, body: "larger than 1 MB"},
		{name: "keeps pillar from those who may not read all", path: "/pillar", limits: true, status: 403, body: saltaccess.PillarRefusal},
		{name: "keeps pillar files from them too", path: "/pillar/file?saltenv=base&path=top.sls", limits: true, status: 403, body: saltaccess.PillarRefusal},
		{name: "names the missing permission", path: "/states", want: listStates, err: saltapi.ErrDenied, status: 401, body: "file_roots.list_roots"},
		{name: "passes on other errors", path: "/states", want: listStates, err: errors.New("no connection"), status: 502, body: "No connection."},
		{name: "tells when the function fails", path: "/states", want: listStates, answer: `[{"data": {"success": false, "return": "Exception occurred"}}]`, status: 502, body: "log of the master"},
		{name: "rejects other answers", path: "/states", want: listStates, answer: `[{"data": {"success": true, "return": ["a"]}}]`, status: 502, body: "not valid"},
		{name: "rejects paths out of the folder", path: "/states/file?saltenv=base&path=../../etc/shadow", status: 400},
		{name: "rejects absolute paths", path: "/states/file?saltenv=base&path=/etc/shadow", status: 400},
		{name: "needs an environment", path: "/states/file?path=top.sls", status: 400},
		{name: "knows only states and pillar", path: "/keys", status: 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := master{call: func(given string) caller {
				require.Equal(t, token, given)
				if test.want.Fun == "" {
					t.Error("Salt must not be asked")
				}
				return fakeSalt{t: t, want: test.want, answer: test.answer, err: test.err}
			}}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				if test.limits {
					saltaccess.Set(c, saltaccess.Scope{AllMinions: true})
				} else {
					saltaccess.Set(c, saltaccess.Everything())
				}
			})
			router.GET("/:kind", m.roots)
			router.GET("/:kind/file", m.file)
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			request.Header.Set("X-Auth-Token", token)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			require.Equal(t, test.status, response.Code, response.Body.String())
			if test.status == http.StatusOK {
				require.JSONEq(t, test.body, response.Body.String())
			} else {
				require.Contains(t, response.Body.String(), test.body)
			}
		})
	}
}

func TestBuild(t *testing.T) {
	binary := []byte{0x89, 'P', 'N', 'G', 0, 0xff}
	archive, err := build(model.TreeStates, nil, Input{
		Changes: map[string]*string{"init.sls": new("a: {test.nop: []}"), "old.sls": new("b")},
		Uploads: map[string][]byte{"files/logo.png": binary},
	}, false)
	require.NoError(t, err)
	changed, err := build(model.TreeStates, archive, Input{Changes: map[string]*string{"old.sls": nil}}, false)
	require.NoError(t, err)
	files, err := playbooks.Unpack(changed)
	require.NoError(t, err)
	require.Len(t, files, 2)
	require.Equal(t, "files/logo.png", files[0].Path)
	require.Equal(t, binary, files[0].Base64)
	require.Equal(t, "a: {test.nop: []}", files[1].Content)

	same, err := build(model.TreeStates, changed, Input{}, false)
	require.NoError(t, err)
	require.Equal(t, changed, same)

	for name, test := range map[string]struct {
		kind    string
		input   Input
		message string
	}{
		"nothing":       {model.TreeStates, Input{}, "at least one file"},
		"a bad path":    {model.TreeStates, Input{Uploads: map[string][]byte{"../a": binary}}, "can't be used as a file name"},
		"a large file":  {model.TreeStates, Input{Uploads: map[string][]byte{"a": make([]byte, maxFile+1)}}, "larger than 2 MB"},
		"no init.sls":   {model.TreeStates, Input{Minions: []string{"*"}, Changes: map[string]*string{"a.sls": new("a")}}, "need an init.sls"},
		"other files":   {model.TreePillar, Input{Changes: map[string]*string{"init.sls": new("a: 1"), "b.sls": new("a: 1")}}, "single file named init.sls"},
		"another name":  {model.TreePillar, Input{Changes: map[string]*string{"web.sls": new("a: 1")}}, "single file named init.sls"},
		"binary pillar": {model.TreePillar, Input{Uploads: map[string][]byte{"init.sls": binary}}, "UTF-8"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := build(test.kind, nil, test.input, false)
			require.ErrorContains(t, err, test.message)
		})
	}
}

func TestCheckPillar(t *testing.T) {
	repeated := "a: &a " + strings.Repeat("x", 10<<10) + "\nb: [" + strings.Repeat("*a, ", 100) + "]\n"
	for content, message := range map[string]string{
		"port: 80\nnames: [a, b]\n1: one\n":    "",
		"text: 'a {{ b }} c'":                  "",
		"":                                     "must be a YAML mapping",
		"- a":                                  "must be a YAML mapping",
		"a: [":                                 "not valid YAML",
		"{% set a = 1 %}\nb: {{ a }}":          "Templates don't work",
		"#!py\ndef run(): return {}":           "plain YAML",
		"#!yaml\na: 1":                         "Renderers",
		"a: 1\n---\nb: 2":                      "single YAML document",
		"a: " + strings.Repeat("a", maxPillar): "larger than 64 KB",
		repeated:                               "with its aliases",
	} {
		err := checkPillar(content)
		if message == "" {
			require.NoError(t, err, content)
		} else {
			require.ErrorContains(t, err, message)
		}
	}
}

func TestCheckMinions(t *testing.T) {
	// The user may use Salt on web* and db1, but not apply states to mail*.
	var permissions any
	require.NoError(t, json.Unmarshal([]byte(`[{"web*": [".*"]}, {"db1": [".*"]}, {"mail*": ["test.ping", "state.highstate"]}]`), &permissions))
	limited := saltaccess.Parse(permissions)
	for _, test := range []struct {
		name            string
		kind            string
		minions, before []string
		scope           saltaccess.Scope
		want            string
	}{
		{name: "minions and patterns from the permissions", minions: []string{"web*", "web1", "db1"}, scope: limited},
		{name: "a wider pattern", minions: []string{"*"}, scope: limited, want: "don't cover *"},
		{name: "another minion", minions: []string{"db2"}, scope: limited, want: "don't cover db2"},
		{name: "what someone else added", minions: []string{"db*"}, before: []string{"db*"}, scope: limited},
		{name: "everything", minions: []string{"*"}, scope: saltaccess.Everything()},
		{name: "a part of what the permissions cover", minions: []string{"G@os:Debian and web*", "L@web1,db1"}, scope: limited},
		{name: "a grain", minions: []string{"G@os:Debian"}, scope: limited, want: "don't cover G@os:Debian. Use single minions, or a target from your permissions"},
		{name: "a broken target", minions: []string{"web* and"}, scope: saltaccess.Everything(), want: "is not a valid target"},
		{name: "too many", minions: make([]string, maxPatterns+1), scope: saltaccess.Everything(), want: "at most 100"},
		{name: "pillar for those", minions: []string{"mail*", "mail1"}, scope: limited},
		{name: "states", kind: model.TreeStates, minions: []string{"web*", "web1", "db1"}, scope: limited},
		{name: "states elsewhere", kind: model.TreeStates, minions: []string{"mail1"}, scope: limited, want: "run state.apply on mail1"},
		{name: "a pattern for states elsewhere", kind: model.TreeStates, minions: []string{"mail*"}, scope: limited, want: "web*, db1."},
		{name: "states for superusers that Salt refuses", kind: model.TreeStates, minions: []string{"web1"}, scope: saltaccess.Everything(), want: "run state.apply on web1,"},
		{name: "states for superusers", kind: model.TreeStates, minions: []string{"*"}, scope: saltaccess.Everything().Commands(saltaccess.Parse("state.*"))},
		{name: "states without minions", kind: model.TreeStates},
	} {
		t.Run(test.name, func(t *testing.T) {
			kind := test.kind
			if kind == "" {
				kind = model.TreePillar
			}
			problem := checkMinions(kind, test.minions, test.before, test.scope)
			if test.want == "" {
				require.Empty(t, problem)
			} else {
				require.Contains(t, problem, test.want)
			}
		})
	}
}

func TestCheckSaltenv(t *testing.T) {
	var allowed []string
	h := handler{environments: func() []string { return allowed }}
	require.Empty(t, h.checkSaltenv("my-dev"))
	require.NotEmpty(t, h.checkSaltenv("__env__"))
	require.NotEmpty(t, h.checkSaltenv("a/b"))
	allowed = []string{"base", "prod"}
	require.Empty(t, h.checkSaltenv("prod"))
	require.Contains(t, h.checkSaltenv("dev"), "base, prod")
}
