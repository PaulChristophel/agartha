package changelog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Where the checker asks for the latest release and its changelog.
const (
	LatestReleaseURL = "https://api.github.com/repos/PaulChristophel/agartha/releases/latest"
	ChangelogURL     = "https://raw.githubusercontent.com/PaulChristophel/agartha/%s/CHANGELOG.md"
)

// checkEvery is how often the checker asks. Releases come at most a few times a day.
const checkEvery = 24 * time.Hour

// retryAfter is how soon the checker asks again after it failed.
const retryAfter = time.Hour

// Update tells of a release newer than the one running.
type Update struct {
	Version string `json:"version" example:"0.66.0"`
	URL     string `json:"url" example:"https://github.com/PaulChristophel/agartha/releases/tag/v0.66.0"`
	// Releases are those after the running one, newest first, as the latest changelog has them.
	Releases []Release `json:"releases"`
}

// Checker asks GitHub for the latest release now and then, and keeps what it found.
type Checker struct {
	// Running is the version that runs.
	Running string
	// Enabled tells whether to ask. It is read before each check.
	Enabled func() bool
	Client  *http.Client
	Log     *zap.Logger

	// LatestURL and ChangelogURL are where to ask; the defaults are GitHub's.
	LatestURL    string
	ChangelogURL string

	mu        sync.Mutex
	update    *Update
	checkedAt time.Time
}

// Update returns the newer release, or nil if there is none or the checker hasn't found one,
// and when the checker last succeeded.
func (c *Checker) Update() (*Update, time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Enabled != nil && !c.Enabled() {
		return nil, time.Time{}
	}
	return c.update, c.checkedAt
}

// Run checks until ctx ends. A development build never checks, because it has no version to compare.
func (c *Checker) Run(ctx context.Context) {
	if !IsRelease(c.Running) {
		return
	}
	wait := time.Minute // Let the server settle first.
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = checkEvery
		if c.Enabled != nil && !c.Enabled() {
			continue
		}
		if err := c.Check(ctx); err != nil {
			c.log().Info("Couldn't look for a newer release of Agartha", zap.Error(err))
			wait = retryAfter
		}
	}
}

// Check asks for the latest release once.
func (c *Checker) Check(ctx context.Context) error {
	var latest struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	body, err := c.get(ctx, c.latestURL(), "application/vnd.github+json")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, &latest); err != nil {
		return fmt.Errorf("read the latest release: %w", err)
	}

	var update *Update
	if Newer(latest.TagName, c.Running) {
		update = &Update{Version: trimV(latest.TagName), URL: latest.HTMLURL}
		// Without the changelog the overview still says that a release is out.
		if md, err := c.get(ctx, fmt.Sprintf(c.changelogURL(), latest.TagName), "text/plain"); err != nil {
			c.log().Info("Couldn't read the changelog of the latest release", zap.Error(err))
		} else {
			for _, r := range Parse(md) {
				if Newer(r.Version, c.Running) {
					update.Releases = append(update.Releases, r)
				}
			}
		}
	}

	c.mu.Lock()
	c.update, c.checkedAt = update, time.Now()
	c.mu.Unlock()
	return nil
}

func trimV(v string) string { return strings.TrimPrefix(v, "v") }

// maxBody is the most the checker reads of a response. The changelog is well under it.
const maxBody = 4 << 20

func (c *Checker) get(ctx context.Context, url, accept string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "agartha-update-check")
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}

func (c *Checker) latestURL() string {
	if c.LatestURL != "" {
		return c.LatestURL
	}
	return LatestReleaseURL
}

func (c *Checker) changelogURL() string {
	if c.ChangelogURL != "" {
		return c.ChangelogURL
	}
	return ChangelogURL
}

func (c *Checker) log() *zap.Logger {
	if c.Log != nil {
		return c.Log
	}
	return zap.NewNop()
}
