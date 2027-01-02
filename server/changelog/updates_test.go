package changelog

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheck(t *testing.T) {
	latest := "v0.67.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_, _ = fmt.Fprintf(w, `{"tag_name": %q, "html_url": "https://example.test/%s"}`, latest, latest)
		case "/v0.67.0/CHANGELOG.md":
			_, _ = fmt.Fprint(w, "# Changelog\n\n## 0.67.0 (2027-01-03)\n\n- c\n\n## 0.66.0 (2027-01-02)\n\n- b\n\n## 0.65.0 (2027-01-01)\n\n- a\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	enabled := true
	c := &Checker{
		Running: "v0.65.0", Enabled: func() bool { return enabled }, Client: server.Client(),
		LatestURL: server.URL + "/latest", ChangelogURL: server.URL + "/%s/CHANGELOG.md",
	}
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	update, checked := c.Update()
	if update == nil || checked.IsZero() {
		t.Fatal("no update found")
	}
	if update.Version != "0.67.0" || len(update.Releases) != 2 || update.Releases[1].Version != "0.66.0" {
		t.Errorf("update: %+v", update)
	}

	enabled = false
	if update, _ := c.Update(); update != nil {
		t.Error("update shown while checks are off")
	}

	enabled, latest = true, "v0.65.0"
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if update, _ := c.Update(); update != nil {
		t.Errorf("update for the running version: %+v", update)
	}
}
