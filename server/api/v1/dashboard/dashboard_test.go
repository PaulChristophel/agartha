package dashboard

import (
	"fmt"
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

func TestQuietMinions(t *testing.T) {
	quiet := quietOf([]string{"web1", "web2", "db1", "pi1"}, []string{"web1", "other"})
	if fmt.Sprint(quiet) != "[web2 db1 pi1]" {
		t.Fatalf("quiet: %v", quiet)
	}
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	older := old.AddDate(0, 0, -5)
	got := ordered(quiet, map[string]time.Time{"web2": old, "db1": older})
	names := []string{}
	for _, minion := range got {
		names = append(names, minion.ID)
	}
	// Never returned first, then the longest quiet.
	if fmt.Sprint(names) != "[pi1 db1 web2]" || got[0].LastReturn != nil || !got[1].LastReturn.Equal(older) {
		t.Fatalf("ordered: %v", got)
	}
}

func TestQuietMinionsAreLimited(t *testing.T) {
	quiet := make([]string, listedQuiet+5)
	for i := range quiet {
		quiet[i] = fmt.Sprint("m", i)
	}
	if got := ordered(quiet, nil); len(got) != listedQuiet {
		t.Fatalf("listed %d", len(got))
	}
}

func TestTroubled(t *testing.T) {
	devices := func(names ...string) *model.DeviceList {
		list := &model.DeviceList{}
		for _, name := range names {
			list.Devices = append(list.Devices, model.Device{Name: name})
		}
		return list
	}
	lists := []model.Inventory{
		{ID: 1, Name: "Lobby", Devices: devices("pi1", "pi2", "pi3")},
		{ID: 2, Name: "Fine", Devices: devices("ok1")},
		{ID: 3, Name: "Smart"},
	}
	statuses := []model.DeviceStatus{
		{InventoryID: 1, Host: "pi1", Recap: model.HostRecap{Unreachable: 1}},
		{InventoryID: 1, Host: "pi2", Recap: model.HostRecap{Failures: 2}},
		// No longer in the list.
		{InventoryID: 1, Host: "gone", Recap: model.HostRecap{Failures: 1}},
		{InventoryID: 2, Host: "ok1", Recap: model.HostRecap{Ok: 4}},
	}
	got := troubled(lists, statuses)
	if len(got) != 1 || got[0].Name != "Lobby" || got[0].Count != 2 {
		t.Fatalf("troubled: %+v", got)
	}
	if first, second := got[0].Devices[0], got[0].Devices[1]; !first.Unreachable || second.Unreachable || second.Failures != 2 {
		t.Fatalf("devices: %+v", got[0].Devices)
	}
}

func TestTroubledIsLimited(t *testing.T) {
	list := model.Inventory{ID: 1, Devices: &model.DeviceList{}}
	var statuses []model.DeviceStatus
	for i := range listedDevices + 3 {
		name := fmt.Sprint("d", i)
		list.Devices.Devices = append(list.Devices.Devices, model.Device{Name: name})
		statuses = append(statuses, model.DeviceStatus{InventoryID: 1, Host: name, Recap: model.HostRecap{Failures: 1}})
	}
	got := troubled([]model.Inventory{list}, statuses)
	if got[0].Count != listedDevices+3 || len(got[0].Devices) != listedDevices {
		t.Fatalf("count %d, listed %d", got[0].Count, len(got[0].Devices))
	}
}

func TestProblems(t *testing.T) {
	now := time.Now()
	got := problems(
		[]SyncProblem{{ID: 1, Name: "site", Error: "no such ref", CheckedAt: now.Add(-time.Hour)}},
		[]SyncProblem{{ID: 1, Name: "lab", Error: "auth failed", CheckedAt: now}},
	)
	if len(got) != 2 || got[0].Kind != "inventory" || got[1].Kind != "playbook" {
		t.Fatalf("problems: %+v", got)
	}
}
