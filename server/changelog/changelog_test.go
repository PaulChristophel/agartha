package changelog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# Changelog

Intro.

## 0.2.0 (2027-01-02)

### Added

- Teams. [#5](https://github.com/PaulChristophel/agartha/pull/5)

## 0.1.0 (2027-01-01)

### Fixed

- A bug.
`

func TestParse(t *testing.T) {
	releases := Parse([]byte(sample))
	if len(releases) != 2 {
		t.Fatalf("got %d releases", len(releases))
	}
	if releases[0].Version != "0.2.0" || releases[0].Date != "2027-01-02" {
		t.Errorf("first release: %+v", releases[0])
	}
	if releases[1].Notes != "### Fixed\n\n- A bug." {
		t.Errorf("notes: %q", releases[1].Notes)
	}
	if _, ok := Find(releases, "v0.1.0"); !ok {
		t.Error("v0.1.0 not found")
	}
}

func writeFragments(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReadFragmentsRejectsBadNames(t *testing.T) {
	for _, name := range []string{"nodot.md", "1.feature.md", "2.fixed.txt", ".fixed.md"} {
		dir := writeFragments(t, map[string]string{name: "x"})
		if _, err := ReadFragments(dir); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	dir := writeFragments(t, map[string]string{"3.fixed.md": "  \n"})
	if _, err := ReadFragments(dir); err == nil {
		t.Error("empty fragment: no error")
	}
}

func TestRenderAndInsert(t *testing.T) {
	dir := writeFragments(t, map[string]string{
		"README.md":        "ignored",
		"12.added.md":      "Show the changelog.\nWith a second line.",
		"upkeep.fixed.md":  "Stop a crash.",
		"7.security.md":    "Hide a hash.",
		"9.removed.md":     "Drop the old page.",
		"10.deprecated.md": "The v2 cache API.",
		"11.upgrade.md":    "Set `session.key` first.",
	})
	fragments, err := ReadFragments(dir)
	if err != nil {
		t.Fatal(err)
	}
	section := Render("v0.3.0", "2027-01-03", fragments)
	want := `## 0.3.0 (2027-01-03)

### Upgrade Notes

- Set ` + "`session.key`" + ` first. [#11](https://github.com/PaulChristophel/agartha/pull/11)

### Removed

- Drop the old page. [#9](https://github.com/PaulChristophel/agartha/pull/9)

### Deprecated

- The v2 cache API. [#10](https://github.com/PaulChristophel/agartha/pull/10)

### Fixed

- Stop a crash.

### Added

- Show the changelog.
  With a second line. [#12](https://github.com/PaulChristophel/agartha/pull/12)

### Security

- Hide a hash. [#7](https://github.com/PaulChristophel/agartha/pull/7)
`
	if section != want {
		t.Errorf("section:\n%s", section)
	}

	out, err := Insert([]byte(sample), section)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "# Changelog\n\nIntro.\n\n## 0.3.0 (2027-01-03)\n") {
		t.Errorf("inserted in the wrong place:\n%s", out)
	}
	if !strings.Contains(string(out), "- Hide a hash. [#7](https://github.com/PaulChristophel/agartha/pull/7)\n\n## 0.2.0") {
		t.Errorf("older releases not kept:\n%s", out)
	}
	if got := Parse(out); len(got) != 3 {
		t.Errorf("got %d releases after inserting", len(got))
	}
	if _, err := Insert(out, section); err == nil {
		t.Error("inserting the same version twice: no error")
	}
}

func TestRenderWithoutFragments(t *testing.T) {
	if got := Render("0.3.1", "2027-01-04", nil); !strings.Contains(got, "- Updated dependencies.") {
		t.Errorf("got %q", got)
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.66.0", "v0.65.0", true},
		{"v0.65.10", "0.65.9", true},
		{"1.0.0", "0.99.99", true},
		{"0.65.0", "0.65.0", false},
		{"0.64.0", "0.65.0", false},
		{"0.66.0", "devel", false},
		{"0.66.0", "v0.65.0-20240718-d07d286", false},
		{"", "0.65.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
	if IsRelease("devel") || !IsRelease("v1.2.3") {
		t.Error("IsRelease")
	}
}
