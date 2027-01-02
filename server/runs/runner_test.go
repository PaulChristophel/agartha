package runs

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/PaulChristophel/agartha/server/credentials"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func lobby() model.PlaybookJob {
	return model.PlaybookJob{
		Place: model.OnRunner, Tgt: "3", TgtType: model.TargetInventory, Limit: "pi1",
		Devices: &model.DeviceTarget{Runner: "runner1", List: model.DeviceList{
			Devices: []model.Device{{Name: "pi1", Address: "192.0.2.1", HostKeys: []string{"ssh-ed25519 AAAA"}}},
		}},
	}
}

func TestStartOnRunner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t, map[string]string{"runner1": `true`}, map[string]string{"runner1": `{}`})
		service.GalaxyServer = func() string { return "https://galaxy.example.com/" }
		got, err := service.startOnRunner(t.Context(), session, single, lobby(), credentials.Bundle{}, false)
		require.NoError(t, err)
		require.Equal(t, launch{jid: "2", minions: []string{"runner1"}}, got)

		command := salt.sent[1]
		require.Equal(t, []any{"cmd.run_all", []any{"runner1"}, "list"}, []any{command["fun"], command["tgt"], command["tgt_type"]})
		script := command["arg"].([]any)[0].(string)
		// The web pages read this line.
		require.Regexp(t, `^# Agartha playbook 12 version 3 run [0-9a-f]{32}\n`, script)
		require.True(t, strings.HasSuffix(script, " runner"))
		require.NotContains(t, script, "192.0.2.1")

		var job map[string]any
		require.NoError(t, json.Unmarshal([]byte(object(command["kwarg"])["stdin"].(string)), &job))
		require.Equal(t, map[string]any{"pi1": []any{"ssh-ed25519 AAAA"}}, job["host_keys"])
		require.Equal(t, []any{"pi1", false, nil}, []any{job["limit"], job["test"], job["credentials"]})
		require.Equal(t, "https://galaxy.example.com/", job["galaxy_server"])
		require.JSONEq(t, `{"all":{"hosts":{"pi1":{"ansible_host":"192.0.2.1"}},"vars":{},"children":{}}}`, asJSON(t, job["inventory"]))
	})
}

func TestStartOnRunnerThatIsDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, _ := newTestService(t, map[string]string{"runner1": silent})
		_, err := service.startOnRunner(t.Context(), session, single, lobby(), credentials.Bundle{}, true)
		require.ErrorContains(t, err, "the runner runner1 didn't answer")
	})
}

func TestStartOnRunnerWithoutPermission(t *testing.T) {
	service, session, salt := newTestService(t)
	salt.denied = true
	_, err := service.startOnRunner(t.Context(), session, single, lobby(), credentials.Bundle{}, false)
	require.ErrorIs(t, err, ErrRunnerDenied)
	_, err = service.StopOnRunner(t.Context(), testToken, "runner1", "ab12")
	require.ErrorIs(t, err, ErrRunnerDenied)
}

func TestStopOnRunner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, _, _ := newTestService(t, map[string]string{"runner1": `{"stdout":"stopping","retcode":0}`}, map[string]string{"runner1": `{"stdout":"not running","retcode":0}`})
		for _, expected := range []bool{true, false} {
			stopping, err := service.StopOnRunner(t.Context(), testToken, "runner1", "ab12")
			require.NoError(t, err)
			require.Equal(t, expected, stopping)
		}
		for _, id := range [][2]string{{"runner1", "a; id"}, {"web*", "ab12"}, {"a,b", "ab12"}} {
			_, err := service.StopOnRunner(t.Context(), testToken, id[0], id[1])
			require.ErrorContains(t, err, "no valid ID")
		}
	})
}

func TestEnvironment(t *testing.T) {
	for _, name := range []string{"", "2.16", "network_old-1"} {
		require.True(t, environmentName.MatchString(name), name)
	}
	for _, name := range []string{".", "..", "../x", "a/b", "a b", "a'b", "$x", "-x", "a\n", strings.Repeat("a", 65)} {
		require.False(t, environmentName.MatchString(name), name)
	}
	require.NotContains(t, programScript("title", "ab12", model.OnRunner, ""), environmentsFolder)

	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t, map[string]string{"runner1": `true`}, map[string]string{"runner1": `{}`})
		job := lobby()
		job.Environment = "2.16"
		_, err := service.startOnRunner(t.Context(), session, single, job, credentials.Bundle{}, false)
		require.NoError(t, err)
		require.Contains(t, salt.sent[1]["arg"].([]any)[0], "\nPATH='/opt/agartha/ansible/2.16/bin':\"$PATH\"\n")
	})

	// The shell says which ones there are instead of using another version.
	output, err := exec.CommandContext(t.Context(), "/bin/sh", "-c", programScript("title", "ab12", model.OnRunner, "no-such-one")).CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(output), "The runner has no Ansible environment no-such-one. It has: ")
}
