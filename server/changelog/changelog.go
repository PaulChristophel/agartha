// Package changelog reads CHANGELOG.md and builds its releases from the fragments in changelog/, in
// the way of towncrier, which Salt uses: each change adds a fragment named NAME.TYPE.md, and a
// release gathers them under a heading for each type.
package changelog

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// PullURL is where a fragment named after a number links to.
const PullURL = "https://github.com/PaulChristophel/agartha/pull/"

// Release is one version in the changelog.
type Release struct {
	Version string `json:"version" example:"0.66.0"`
	Date    string `json:"date" example:"2027-01-04"`
	// Notes are the release's sections in Markdown, without its heading.
	Notes string `json:"notes"`
}

// Type is a kind of change. Types are listed in the order their sections appear.
type Type struct {
	Key   string
	Title string
}

// Types are those of Salt's changelog, after the notes for administrators, which come first so
// that nobody misses them.
var Types = []Type{
	{"upgrade", "Upgrade Notes"},
	{"removed", "Removed"},
	{"deprecated", "Deprecated"},
	{"changed", "Changed"},
	{"fixed", "Fixed"},
	{"added", "Added"},
	{"security", "Security"},
}

// heading matches a release's heading, such as "## 0.66.0 (2027-01-04)".
var heading = regexp.MustCompile(`^## v?(\d+\.\d+\.\d+\S*)(?: \((\d{4}-\d{2}-\d{2})\))?\s*$`)

// Parse reads the releases in a changelog, newest first as they are written.
func Parse(md []byte) []Release {
	var releases []Release
	var notes strings.Builder
	flush := func() {
		if len(releases) > 0 {
			releases[len(releases)-1].Notes = strings.TrimSpace(notes.String())
		}
		notes.Reset()
	}
	scanner := bufio.NewScanner(bytes.NewReader(md))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if m := heading.FindStringSubmatch(line); m != nil {
			flush()
			releases = append(releases, Release{Version: m[1], Date: m[2]})
			continue
		}
		if len(releases) > 0 {
			notes.WriteString(line)
			notes.WriteByte('\n')
		}
	}
	flush()
	return releases
}

// Find returns the release with the version, with or without a leading v.
func Find(releases []Release, version string) (Release, bool) {
	version = strings.TrimPrefix(version, "v")
	for _, r := range releases {
		if r.Version == version {
			return r, true
		}
	}
	return Release{}, false
}

// Fragment is one change, waiting for the next release.
type Fragment struct {
	// Name is a pull request's number, or any other name that tells fragments apart.
	Name string
	Type string
	Text string
	Path string
}

// ignored are files in the fragments' directory that aren't fragments.
var ignored = map[string]bool{"README.md": true, ".gitkeep": true, ".gitignore": true}

// ReadFragments reads the fragments in dir. A file that isn't named NAME.TYPE.md, whose type is
// unknown or that is empty is an error, so that no change is lost from the changelog.
func ReadFragments(dir string) ([]Fragment, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var fragments []Fragment
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() || ignored[entry.Name()] {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		base, ok := strings.CutSuffix(entry.Name(), ".md")
		dot := strings.LastIndexByte(base, '.')
		if !ok || dot <= 0 {
			errs = append(errs, fmt.Errorf("%s: name it NAME.TYPE.md, such as 250.fixed.md", path))
			continue
		}
		name, kind := base[:dot], base[dot+1:]
		if !knownType(kind) {
			errs = append(errs, fmt.Errorf("%s: unknown type %q; use one of %s", path, kind, typeKeys()))
			continue
		}
		text, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if strings.TrimSpace(string(text)) == "" {
			errs = append(errs, fmt.Errorf("%s: is empty", path))
			continue
		}
		fragments = append(fragments, Fragment{Name: name, Type: kind, Text: strings.TrimSpace(string(text)), Path: path})
	}
	return fragments, errors.Join(errs...)
}

func knownType(key string) bool {
	for _, t := range Types {
		if t.Key == key {
			return true
		}
	}
	return false
}

func typeKeys() string {
	keys := make([]string, len(Types))
	for i, t := range Types {
		keys[i] = t.Key
	}
	return strings.Join(keys, ", ")
}

// Render writes a release's section: its heading, then a list for each type that has fragments.
// Fragments named after a number link to that pull request. Without fragments the release says that
// only dependencies changed, which is what the nightly releases hold.
func Render(version, date string, fragments []Fragment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s (%s)\n", strings.TrimPrefix(version, "v"), date)
	if len(fragments) == 0 {
		b.WriteString("\n### Changed\n\n- Updated dependencies.\n")
		return b.String()
	}
	for _, t := range Types {
		var items []string
		for _, f := range fragments {
			if f.Type == t.Key {
				items = append(items, item(f))
			}
		}
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n### %s\n\n", t.Title)
		for _, it := range items {
			b.WriteString(it)
		}
	}
	return b.String()
}

// item is a fragment as a list item. Lines after the first are indented to stay in the item.
func item(f Fragment) string {
	lines := strings.Split(f.Text, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "" {
			lines[i] = "  " + lines[i]
		}
	}
	text := strings.Join(lines, "\n")
	if n, err := strconv.Atoi(f.Name); err == nil && n > 0 {
		text += fmt.Sprintf(" [#%d](%s%d)", n, PullURL, n)
	}
	return "- " + text + "\n"
}

// Insert puts a release's section above the newest release, after the changelog's introduction.
func Insert(md []byte, section string) ([]byte, error) {
	added := Parse([]byte(section))
	if len(added) != 1 {
		return nil, errors.New("the section must hold one release")
	}
	if _, ok := Find(Parse(md), added[0].Version); ok {
		return nil, fmt.Errorf("the changelog already has %s", added[0].Version)
	}
	lines := strings.SplitAfter(string(md), "\n")
	at := len(lines)
	for i, line := range lines {
		if heading.MatchString(strings.TrimRight(line, "\n")) {
			at = i
			break
		}
	}
	intro := strings.TrimRight(strings.Join(lines[:at], ""), "\n")
	rest := strings.Join(lines[at:], "")
	out := intro + "\n\n" + strings.TrimRight(section, "\n") + "\n"
	if rest != "" {
		out += "\n" + rest
	}
	return []byte(out), nil
}

// Newer tells whether version a is later than version b. Both are MAJOR.MINOR.PATCH, with or
// without a leading v. A version that isn't of that form, such as a development build, is never
// newer or older.
func Newer(a, b string) bool {
	x, okA := parseVersion(a)
	y, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// IsRelease reports whether version is a release, rather than a pre-release or development build.
func IsRelease(version string) bool {
	_, ok := parseVersion(version)
	return ok
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
