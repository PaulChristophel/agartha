package netapi

import (
	"context"
	"errors"
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
)

// fakeSalt answers like salt-api and counts the commands.
type fakeSalt struct {
	salt    string
	ansible string // the output of ansible-playbook --version
	denyCmd bool
	fail    bool
	calls   map[string]int
}

func (f *fakeSalt) Call(_ context.Context, command model.JobCommand) ([]any, error) {
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[command.Fun]++
	if f.fail {
		return nil, errors.New("connection refused")
	}
	if command.Fun == "salt.cmd" {
		if f.denyCmd {
			return nil, saltapi.ErrDenied
		}
		return []any{map[string]any{"retcode": 0.0, "stdout": f.ansible}}, nil
	}
	return []any{f.salt}, nil
}

func TestVersionsAreKeptForAnHour(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	cache := &versionCache{now: func() time.Time { return now }}
	salt := &fakeSalt{salt: "3008.6", ansible: "ansible-playbook [core 2.22.1]\n  config file = None\n"}

	for range 3 {
		got, err := cache.get(context.Background(), salt)
		if err != nil || got.Salt != "3008.6" || got.Ansible != "2.22.1" || got.AnsibleProblem != "" {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	if salt.calls["salt_version.version"] != 1 || salt.calls["salt.cmd"] != 1 {
		t.Fatalf("Salt was asked %v", salt.calls)
	}

	now = now.Add(versionsFor)
	salt.salt = "3008.7"
	if got, _ := cache.get(context.Background(), salt); got.Salt != "3008.7" || salt.calls["salt.cmd"] != 2 {
		t.Fatalf("after an hour: %+v, %v", got, salt.calls)
	}

	// When Salt doesn't answer, the old versions do.
	now = now.Add(versionsFor)
	salt.fail = true
	if got, err := cache.get(context.Background(), salt); err != nil || got.Salt != "3008.7" {
		t.Fatalf("without Salt: %+v, %v", got, err)
	}
}

func TestAnsibleVersionWaitsForSomeoneAllowed(t *testing.T) {
	cache := &versionCache{now: time.Now}
	salt := &fakeSalt{salt: "3008.6", ansible: "ansible-playbook [core 2.20.12]", denyCmd: true}

	got, err := cache.get(context.Background(), salt)
	if err != nil || got.Ansible != "" || got.AnsibleProblem == "" {
		t.Fatalf("denied: %+v, %v", got, err)
	}
	salt.denyCmd = false
	if got, _ := cache.get(context.Background(), salt); got.Ansible != "2.20.12" {
		t.Fatalf("allowed: %+v", got)
	}
	salt.denyCmd = true
	if got, _ := cache.get(context.Background(), salt); got.Ansible != "2.20.12" || got.AnsibleProblem != "" {
		t.Fatalf("kept: %+v", got)
	}
	if salt.calls["salt_version.version"] != 1 {
		t.Fatalf("Salt was asked %v", salt.calls)
	}
}

func TestVersionBeforeAnsibleCore(t *testing.T) {
	cache := &versionCache{now: time.Now}
	salt := &fakeSalt{salt: "3008.6", ansible: "ansible-playbook 2.9.27\n  config file = None"}
	if got, _ := cache.get(context.Background(), salt); got.Ansible != "2.9.27" || got.AnsibleProblem != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestMissingAnsible(t *testing.T) {
	cache := &versionCache{now: time.Now}
	salt := &fakeSalt{salt: "3008.6", ansible: ""}
	got, _ := cache.get(context.Background(), salt)
	if got.Ansible != "" || got.AnsibleProblem != "Ansible isn't installed on the Salt master" {
		t.Fatalf("got %+v", got)
	}
}

func TestVersionsWithoutSalt(t *testing.T) {
	cache := &versionCache{now: time.Now}
	if _, err := cache.get(context.Background(), &fakeSalt{fail: true}); err == nil {
		t.Fatal("no error without Salt")
	}
	_, err := cache.get(context.Background(), &deniedSalt{})
	if !errors.Is(err, saltapi.ErrDenied) {
		t.Fatalf("got %v", err)
	}
}

type deniedSalt struct{}

func (deniedSalt) Call(context.Context, model.JobCommand) ([]any, error) {
	return nil, saltapi.ErrDenied
}

func TestRecordedVersions(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	got, ok := parseRecorded(`{"salt": "3008.6", "ansible": "2.22.1"}`, at)
	if !ok || got.Salt != "3008.6" || got.Ansible != "2.22.1" || got.AnsibleProblem != "" || !got.CheckedAt.Equal(at) {
		t.Fatalf("got %+v, %v", got, ok)
	}
	got, ok = parseRecorded(`{"salt": "3008.6", "ansible": ""}`, at)
	if !ok || got.AnsibleProblem == "" {
		t.Fatalf("without Ansible: %+v, %v", got, ok)
	}
	for _, data := range []string{`{"ansible": "2.22.1"}`, `"3008.6"`, `not json`} {
		if _, ok := parseRecorded(data, at); ok {
			t.Fatalf("accepted %s", data)
		}
	}
}
