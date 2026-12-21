package runs

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func packed(t *testing.T, inventory string) string {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	_, err := writer.Write([]byte(inventory))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return asJSON(t, map[string]any{"inventory": buffer.Bytes(), "left_out": []string{"ansible_password"}})
}

func TestLaunchLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answer := asJSON(t, map[string]any{"retcode": 0, "stderr": "", "stdout": packed(t, `{"_meta":{}}`)})
		service, salt, sent := newTestService(t, map[string]string{"runner1": `true`}, map[string]string{"runner1": answer})
		signIn := func(context.Context) (session, func(), error) { return session{salt: salt}, func() {}, nil }
		lookup := Lookup{Runner: "runner1", File: "a.b.c.yml", Config: "plugin: a.b.c"}
		started, err := service.launchLookup(t.Context(), model.AuthUser{}, lookup, signIn)
		require.NoError(t, err)

		command := sent.sent[1]
		require.Regexp(t, `^# Agartha inventory lookup run [0-9a-f]{32}\n`, command["arg"].([]any)[0])
		var job map[string]any
		require.NoError(t, json.Unmarshal([]byte(object(command["kwarg"])["stdin"].(string)), &job))
		require.Equal(t, map[string]any{"file": "a.b.c.yml", "config": "plugin: a.b.c", "keep": []any{"*"}}, job["lookup"])

		returned, err := service.wait(t.Context(), started.jid)
		require.NoError(t, err)
		found, err := readFound(returned)
		require.NoError(t, err)
		require.JSONEq(t, `{"_meta":{}}`, string(found.Inventory))
		require.Equal(t, []string{"ansible_password"}, found.LeftOut)
	})
}

func TestReadFound(t *testing.T) {
	for _, test := range []struct {
		answer  any
		problem string
	}{
		{map[string]any{"retcode": 1.0, "stderr": "no such plugin.\n"}, "devices up: no such plugin"},
		{map[string]any{"retcode": 0.0, "stdout": "x"}, "can't be read"},
		{map[string]any{"retcode": 0.0, "stdout": `{"inventory":"eA=="}`}, "can't be read"},
		{"minion is down", "minion is down"},
	} {
		_, err := readFound(test.answer)
		require.ErrorContains(t, err, test.problem)
	}
}
