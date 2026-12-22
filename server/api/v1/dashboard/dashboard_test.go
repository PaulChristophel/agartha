package dashboard

import (
	"fmt"
	"testing"
	"time"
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
