package runs

import (
	"encoding/json"
	"testing"
	"testing/synctest"

	"github.com/PaulChristophel/agartha/server/credentials"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestRestartSilentMinions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t,
			map[string]string{"web1": `true`, "web2": silent, "web3": silent, "web4": silent},
			map[string]string{"web2": `{"return":true,"retcode":0}`, "web3": `{"stderr":"Permission denied (publickey).","retcode":255}`},
			// It takes a while to start.
			map[string]string{"web2": silent},
			map[string]string{"web2": `true`},
			map[string]string{"web1": writtenOut, "web2": writtenOut},
			map[string]string{"web1": writtenOut, "web2": writtenOut},
			map[string]string{"web1": `{}`, "web2": `{}`},
		)
		got, err := service.startOnMinions(t.Context(), session, single, model.PlaybookJob{
			Tgt: "web*", TgtType: "glob", RestartSilent: true,
		}, credentials.Bundle{})
		require.NoError(t, err)
		require.Equal(t, []string{"web1", "web2"}, got.minions)
		require.Equal(t, []model.RunProblem{
			{Minion: "web3", Message: "The minion did not answer, and salt-ssh can't restart it: Permission denied (publickey)."},
			{Minion: "web4", Message: "The minion did not answer, and salt-ssh can't restart it, because the roster of the Salt master doesn't have it."},
		}, got.problems)
		require.Equal(t, []model.RecoveredMinion{{Minion: "web2", How: model.RecoveredByRestart}}, got.recovered)
		require.JSONEq(t, `{"client":"ssh","fun":"service.restart","tgt":["web2","web3","web4"],"tgt_type":"list","arg":["salt-minion"]}`, asJSON(t, salt.sent[1]))
		require.Equal(t, []any{"web2"}, salt.sent[2]["tgt"])
		require.Equal(t, []any{"web1", "web2"}, salt.sent[4]["tgt"])
	})
}

func TestRestartWithoutRoster(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t, map[string]string{"web1": silent}, nil)
		salt.broken = true
		ready, problems, _, err := service.answering(t.Context(), session, model.PlaybookJob{Tgt: "*", TgtType: "glob", RestartSilent: true})
		require.NoError(t, err)
		require.Empty(t, ready)
		require.Len(t, problems, 1)
		require.Contains(t, problems[0].Message, "status 500. Check that the roster")
	})
}

func TestRestartLeavesAnsweringMinionsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t, map[string]string{"web1": `true`}, map[string]string{"master": `{}`})
		got, err := service.startOnMaster(t.Context(), session, single, model.PlaybookJob{
			Tgt: "web*", TgtType: "glob", RestartSilent: true, SSHFallback: true,
		}, credentials.Bundle{User: "deploy"})
		require.NoError(t, err)
		require.Len(t, salt.sent, 2)
		require.Empty(t, got.recovered)
		require.NotContains(t, object(salt.sent[1]["kwarg"])["stdin"], sshGroup)
	})
}

func TestReachSilentMinionsOverSSH(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, salt := newTestService(t, map[string]string{"web2": silent, "web1": `true`}, map[string]string{"master": `{}`})
		got, err := service.startOnMaster(t.Context(), session, single, model.PlaybookJob{
			Tgt: "web*", TgtType: "glob", Groups: []string{"web"}, SSHFallback: true,
		}, credentials.Bundle{User: "deploy"})
		require.NoError(t, err)
		require.Empty(t, got.problems)
		require.Equal(t, []string{"web1", "web2"}, got.reached)
		require.Equal(t, []model.RecoveredMinion{{Minion: "web2", How: model.RecoveredBySSH, Message: noAnswer}}, got.recovered)
		var job map[string]any
		require.NoError(t, json.Unmarshal([]byte(object(salt.sent[1]["kwarg"])["stdin"].(string)), &job))
		require.JSONEq(t, `{"all":{"hosts":{"web1":{},"web2":{"ansible_connection":"ssh"}},"vars":{"ansible_connection":"agartha_salt"},"children":{
			"web":{"hosts":{"web1":{},"web2":{"ansible_connection":"ssh"}}},
			"agartha_over_ssh":{"hosts":{"web2":{}},"vars":{"ansible_user":"deploy","ansible_become":true,"ansible_group_priority":0}}}}}`, asJSON(t, job["inventory"]))
	})
}

// A failed restart must still show once SSH helped.
func TestRecoveredMinionsKeepTheReason(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, _ := newTestService(t,
			map[string]string{"web1": silent, "web2": silent},
			map[string]string{"web1": `{"return":true,"retcode":0}`, "web2": `{"stderr":"Unit is masked.","retcode":1}`},
			map[string]string{"web1": `true`},
			map[string]string{"master": `{}`},
		)
		got, err := service.startOnMaster(t.Context(), session, single, model.PlaybookJob{
			Tgt: "web*", TgtType: "glob", RestartSilent: true, SSHFallback: true,
		}, credentials.Bundle{})
		require.NoError(t, err)
		require.Equal(t, []model.RecoveredMinion{
			{Minion: "web1", How: model.RecoveredByRestart},
			{Minion: "web2", How: model.RecoveredBySSH, Message: "The minion did not answer, and salt-ssh can't restart it: Unit is masked."},
		}, got.recovered)
	})
}

// A restart counts even if the playbook can't start afterwards.
func TestRecoveredMinionsAfterAFailedLaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, session, _ := newTestService(t,
			map[string]string{"web1": silent, "web2": silent},
			map[string]string{"web1": `{"return":true,"retcode":0}`, "web2": `{"stderr":"Unit is masked.","retcode":1}`},
			map[string]string{"web1": `true`},
			// Salt doesn't start the job.
			map[string]string{},
		)
		got, err := service.startOnMaster(t.Context(), session, single, model.PlaybookJob{
			Tgt: "web*", TgtType: "glob", RestartSilent: true, SSHFallback: true,
		}, credentials.Bundle{})
		require.ErrorContains(t, err, "did not start")
		require.Equal(t, []model.RecoveredMinion{{Minion: "web1", How: model.RecoveredByRestart}}, got.recovered)
	})
}

func TestReachOverSSHKeepsWhatTheInventorySays(t *testing.T) {
	ansible := &model.InventoryAnsible{Variables: map[string]any{"ansible_user": "admin"}}
	inventory := masterInventory([]string{"web1"}, nil, ansible)
	reachOverSSH(inventory, []string{"web1"}, ansible, "root")
	group := object(object(object(inventory["all"])["children"])[sshGroup])
	require.Equal(t, map[string]any{"ansible_group_priority": 0}, group["vars"])
}

func TestValidateSilentMinions(t *testing.T) {
	job := model.PlaybookJob{PlaybookID: 1, Place: model.OnMaster, Tgt: "*", TgtType: "glob", RestartSilent: true, SSHFallback: true}
	require.Empty(t, ValidatePlaybook(job))
	job.Place = model.OnMinions
	require.Contains(t, ValidatePlaybook(job), "over SSH")
	job.SSHFallback = false
	require.Empty(t, ValidatePlaybook(job))
	job.Place, job.Tgt, job.TgtType = model.OnRunner, "1", model.TargetInventory
	require.Contains(t, ValidatePlaybook(job), "no Salt minion")
}
