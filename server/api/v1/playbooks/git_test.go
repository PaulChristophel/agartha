package playbooks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// serveGit answers as "git http-backend" does, which some distributions package on its own.
func serveGit(w http.ResponseWriter, r *http.Request, git, folder string) {
	name, service, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	repository := filepath.Join(folder, filepath.Base(name))
	if _, err := os.Stat(repository); err != nil {
		http.NotFound(w, r)
		return
	}
	arguments := []string{"upload-pack", "--stateless-rpc"}
	if service == "info/refs" {
		arguments = append(arguments, "--advertise-refs")
		w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
		_, _ = w.Write([]byte("001e# service=git-upload-pack\n0000"))
	} else {
		w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
	}
	command := exec.Command(git, append(arguments, repository)...)
	command.Stdin, command.Stdout = r.Body, w
	_ = command.Run()
}

// gitServer serves repositories over HTTPS with Git itself. The private one wants a token.
func gitServer(t *testing.T) (importer, string, func(...string) string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	folder := t.TempDir()
	run := func(arguments ...string) string {
		t.Helper()
		command := exec.Command(git, append([]string{"-C", filepath.Join(folder, "work")}, arguments...)...)
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
		return strings.TrimSpace(string(output))
	}
	require.NoError(t, os.Mkdir(filepath.Join(folder, "work"), 0o700))
	run("init", "-q", "-b", "main")
	write := func(name, content string, mode os.FileMode) {
		file := filepath.Join(folder, "work", name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte(content), mode))
	}
	write("ansible/site.yml", "- hosts: all\n  roles: [web]\n", 0o600)
	write("ansible/roles/web/tasks/main.yml", "- ping:\n", 0o600)
	write("ansible/run.sh", "#!/bin/sh\n", 0o700)
	write("README.md", "hello\n", 0o600)
	require.NoError(t, os.Symlink("site.yml", filepath.Join(folder, "work", "ansible", "link.yml")))
	run("add", ".")
	run("commit", "-qm", "one")
	run("tag", "-am", "first", "v1")
	run("clone", "-q", "--bare", ".", filepath.Join(folder, "open.git"))
	run("clone", "-q", "--bare", ".", filepath.Join(folder, "private.git"))
	run("remote", "add", "open", filepath.Join(folder, "open.git"))

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, token, _ := r.BasicAuth(); strings.HasPrefix(r.URL.Path, "/private") && (name != "deploy" || token != "right") {
			w.Header().Set("WWW-Authenticate", "Basic")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/moved") {
			http.Redirect(w, r, "https://elsewhere.example"+r.URL.Path, http.StatusFound)
			return
		}
		serveGit(w, r, git, folder)
	}))
	t.Cleanup(server.Close)
	i := newImporter([]string{strings.TrimPrefix(server.URL, "https://")})
	i.gitClient.Transport = server.Client().Transport
	return i, server.URL, run
}

func TestFetchRepository(t *testing.T) {
	i, address, git := gitServer(t)
	first := git("rev-parse", "HEAD")

	files, commit, err := i.fetch(t.Context(), repository{URL: address + "/open.git"}, "ansible")
	require.NoError(t, err)
	require.Equal(t, first, commit)
	require.Equal(t, []string{"roles/web/tasks/main.yml", "run.sh", "site.yml"}, files.names())
	require.True(t, files.files["run.sh"].executable)
	require.False(t, files.files["site.yml"].executable)
	require.Equal(t, []string{"Left out 1 symbolic links, which projects can't hold."}, files.warnings)

	git("rm", "-q", "README.md")
	git("commit", "-qm", "two")
	git("push", "-q", "open", "main:main", "main:refs/heads/next/step")
	second := git("rev-parse", "HEAD")
	for ref, expected := range map[string]string{"": second, "main": second, "next/step": second, "v1": first} {
		commit, err := i.head(t.Context(), repository{URL: address + "/open.git", Ref: ref})
		require.NoError(t, err, ref)
		require.Equal(t, expected, commit, ref)
		_, commit, err = i.fetch(t.Context(), repository{URL: address + "/open.git", Ref: ref}, "")
		require.NoError(t, err, ref)
		require.Equal(t, expected, commit, ref)
	}

	_, _, err = i.fetch(t.Context(), repository{URL: address + "/private.git", Username: "deploy", Token: "right"}, "")
	require.NoError(t, err)

	for name, test := range map[string]struct {
		source  repository
		folder  string
		problem string
	}{
		"missing branch":     {repository{URL: address + "/open.git", Ref: "gone"}, "", `no branch or tag "gone"`},
		"missing folder":     {repository{URL: address + "/open.git"}, "gone", `no folder "gone"`},
		"missing repository": {repository{URL: address + "/gone.git"}, "", "no such public repository"},
		"no token":           {repository{URL: address + "/private.git"}, "", "needs an access token"},
		"wrong token":        {repository{URL: address + "/private.git", Username: "deploy", Token: "wrong"}, "", "access token was refused"},
		"other host":         {repository{URL: "https://127.0.0.2/open.git"}, "", "is not allowed"},
		"redirect elsewhere": {repository{URL: address + "/moved.git", Token: "secret"}, "", "is not allowed"},
		"no TLS":             {repository{URL: "http://127.0.0.1/open.git"}, "", "must start with https://"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := i.fetch(t.Context(), test.source, test.folder)
			require.ErrorContains(t, err, test.problem)
			if test.source.Token != "" {
				require.NotContains(t, err.Error(), test.source.Token)
			}
		})
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = i.head(stopped, repository{URL: address + "/open.git"})
	require.Error(t, err)
}

func TestSplitAddress(t *testing.T) {
	for given, expected := range map[[3]string][3]string{
		{"https://github.com/o/r", "", ""}:                          {"https://github.com/o/r", "", ""},
		{" https://github.com/o/r/ ", " dev ", "/a/b/"}:             {"https://github.com/o/r", "dev", "a/b"},
		{"https://github.com/o/r/tree/main/a/b", "", ""}:            {"https://github.com/o/r", "main", "a/b"},
		{"https://github.com/o/r/tree/main/a", "dev", "c"}:          {"https://github.com/o/r", "dev", "c"},
		{"https://gitlab.example/g/s/r/-/tree/main/a", "", ""}:      {"https://gitlab.example/g/s/r", "main", "a"},
		{"https://git.example/scm/team/repository.git", "main", ""}: {"https://git.example/scm/team/repository.git", "main", ""},
	} {
		address, ref, folder, err := splitAddress(given[0], given[1], given[2])
		require.NoError(t, err)
		require.Equal(t, expected, [3]string{address, ref, folder})
	}
	for _, given := range [][2]string{{"https://github.com", ""}, {"https://github.com/o/r?x=1", ""}, {"https://github.com/o/r", "../x"}} {
		_, _, _, err := splitAddress(given[0], "", given[1])
		require.Error(t, err, given)
	}
}
