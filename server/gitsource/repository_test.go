package gitsource

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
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
func gitServer(t *testing.T) (*Client, string, func(...string) string) {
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
	client := NewClient(NewHosts([]string{strings.TrimPrefix(server.URL, "https://")}))
	client.http.Transport = server.Client().Transport
	return client, server.URL, run
}

func names(t *testing.T, snapshot Snapshot, folder string) []string {
	t.Helper()
	files, err := snapshot.Read(folder, func(string) bool { return true }, 100, 1<<20)
	require.NoError(t, err)
	return slices.Sorted(maps.Keys(files.Files))
}

func TestFetch(t *testing.T) {
	client, address, git := gitServer(t)
	open := address + "/open.git"
	first := git("rev-parse", "HEAD")

	found, err := client.Fetch(t.Context(), Repository{URL: open})
	require.NoError(t, err)
	require.Equal(t, first, found.Commit)
	files, err := found.Read("ansible", func(name string) bool { return name != "site.yml" }, 2, 100)
	require.NoError(t, err)
	require.Len(t, files.Files, 2)
	require.Equal(t, 1, files.Links)
	require.True(t, files.Files["run.sh"].Executable)
	require.False(t, files.Files["roles/web/tasks/main.yml"].Executable)
	_, err = found.Read("gone", func(string) bool { return true }, 2, 100)
	require.ErrorContains(t, err, `no folder "gone"`)
	_, err = found.Read("", func(string) bool { return true }, 2, 100)
	require.ErrorContains(t, err, "more than 2 files")
	_, err = found.Read("", func(string) bool { return true }, 20, 10)
	require.ErrorContains(t, err, "larger than")

	git("rm", "-q", "README.md")
	git("commit", "-qm", "two")
	git("push", "-q", "open", "main:main", "main:refs/heads/next/step")
	second := git("rev-parse", "HEAD")
	for ref, expected := range map[string]string{"": second, "main": second, "next/step": second, "v1": first} {
		commit, err := client.Head(t.Context(), Repository{URL: open, Ref: ref})
		require.NoError(t, err, ref)
		require.Equal(t, expected, commit, ref)
		found, err := client.Fetch(t.Context(), Repository{URL: open, Ref: ref})
		require.NoError(t, err, ref)
		require.Equal(t, expected, found.Commit, ref)
	}

	_, err = client.Fetch(t.Context(), Repository{URL: address + "/private.git", Username: "deploy", Token: "right"})
	require.NoError(t, err)

	for name, test := range map[string]struct {
		source  Repository
		problem string
	}{
		"missing branch":     {Repository{URL: open, Ref: "gone"}, `no branch or tag "gone"`},
		"missing repository": {Repository{URL: address + "/gone.git"}, "no such public repository"},
		"no token":           {Repository{URL: address + "/private.git"}, "needs an access token"},
		"wrong token":        {Repository{URL: address + "/private.git", Username: "deploy", Token: "wrong"}, "access token was refused"},
		"SSH key":            {Repository{URL: open, Key: "key"}, "needs a Git access token"},
		"other host":         {Repository{URL: "https://127.0.0.2/open.git"}, "is not allowed"},
		"redirect elsewhere": {Repository{URL: address + "/moved.git", Token: "secret"}, "is not allowed"},
		"no TLS":             {Repository{URL: "http://127.0.0.1/open.git"}, "must start with https://"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := client.Fetch(t.Context(), test.source)
			require.ErrorContains(t, err, test.problem)
			if test.source.Token != "" {
				require.NotContains(t, err.Error(), test.source.Token)
			}
		})
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = client.Head(stopped, Repository{URL: open})
	require.Error(t, err)
}

func TestSplitAddress(t *testing.T) {
	for given, expected := range map[[2]string][3]string{
		{"https://github.com/o/r", ""}:                          {"https://github.com/o/r", "", ""},
		{" https://github.com/o/r/ ", " dev "}:                  {"https://github.com/o/r", "dev", ""},
		{"https://github.com/o/r/tree/main/a/b", ""}:            {"https://github.com/o/r", "main", "a/b"},
		{"https://github.com/o/r/tree/main/a", "dev"}:           {"https://github.com/o/r", "dev", "a"},
		{"https://gitlab.example/g/s/r/-/tree/main/a", ""}:      {"https://gitlab.example/g/s/r", "main", "a"},
		{"https://git.example/scm/team/repository.git", "main"}: {"https://git.example/scm/team/repository.git", "main", ""},
		{"git@github.com:o/r.git", "main"}:                      {"git@github.com:o/r.git", "main", ""},
		{"ssh://git@git.example:7999/o/r.git", ""}:              {"ssh://git@git.example:7999/o/r.git", "", ""},
	} {
		address, ref, folder, err := SplitAddress(given[0], given[1])
		require.NoError(t, err)
		require.Equal(t, expected, [3]string{address, ref, folder})
	}
	for _, given := range []string{"https://github.com", "https://github.com/o/r?x=1", "/etc", "github.com", "ssh://git@github.com", "ssh://git:pw@github.com/a", "git@github.com:-x", "git@github.com:a b", "file:///etc"} {
		_, _, _, err := SplitAddress(given, "")
		require.Error(t, err, given)
	}
	require.Equal(t, "r", Name("git@github.com:o/r.git", ""))
	require.Equal(t, "r", Name("git@github.com:r.git", ""))
	require.Equal(t, "plays", Name("https://github.com/o/r", "a/plays"))
}

func newKey(t *testing.T) (ssh.Signer, string) {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	block, err := ssh.MarshalPrivateKey(private, "")
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(private)
	require.NoError(t, err)
	return signer, string(pem.EncodeToMemory(block))
}

// sshServer lets a user with a key run git-upload-pack in a folder.
func sshServer(t *testing.T, folder string, host ssh.Signer, user string, allowed ssh.PublicKey) string {
	t.Helper()
	config := &ssh.ServerConfig{PublicKeyCallback: func(connection ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if connection.User() != user || !bytes.Equal(key.Marshal(), allowed.Marshal()) {
			return nil, errors.New("not allowed")
		}
		return nil, nil
	}}
	config.AddHostKey(host)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	serve := func(plain net.Conn) {
		defer func() { _ = plain.Close() }()
		_, channels, requests, err := ssh.NewServerConn(plain, config)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for offered := range channels {
			channel, requests, err := offered.Accept()
			if err != nil {
				return
			}
			for request := range requests {
				_ = request.Reply(request.Type == "exec", nil)
				if request.Type != "exec" {
					continue
				}
				var asked struct{ Command string }
				_ = ssh.Unmarshal(request.Payload, &asked)
				name := strings.Trim(strings.TrimPrefix(asked.Command, "git-upload-pack "), "'/")
				command := exec.Command("git", "upload-pack", filepath.Join(folder, name))
				command.Stdout, command.Stderr = channel, channel.Stderr()
				input, _ := command.StdinPipe()
				go func() { _, _ = io.Copy(input, channel); _ = input.Close() }()
				status := uint32(0)
				if command.Run() != nil {
					status = 128
				}
				_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
				_ = channel.Close()
			}
		}
	}
	go func() {
		for {
			plain, err := listener.Accept()
			if err != nil {
				return
			}
			go serve(plain)
		}
	}()
	return listener.Addr().String()
}

func TestFetchSSH(t *testing.T) {
	_, _, git := gitServer(t)
	folder := filepath.Dir(git("rev-parse", "--show-toplevel"))
	host, _ := newKey(t)
	signer, key := newKey(t)
	_, wrong := newKey(t)
	at := sshServer(t, folder, host, "deploy", signer.PublicKey())
	client, address := NewClient(NewHosts([]string{at})), "ssh://deploy@"+at+"/open.git"

	found, err := client.Fetch(t.Context(), Repository{URL: address, Key: key, NewHost: true})
	require.NoError(t, err)
	require.Contains(t, names(t, found, "ansible"), "site.yml")
	require.Equal(t, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(host.PublicKey()))), found.HostKey)
	require.Contains(t, Fingerprint(found.HostKey), "ssh-ed25519 SHA256:")
	trusted := found.HostKey
	commit, err := client.Head(t.Context(), Repository{URL: "ssh://" + at + "/open.git", Username: "deploy", Key: key, HostKey: trusted})
	require.NoError(t, err)
	require.Equal(t, found.Commit, commit)

	other, _ := newKey(t)
	for name, test := range map[string]struct {
		source  Repository
		problem string
	}{
		"unknown host key":   {Repository{URL: address, Key: key}, "isn't trusted yet"},
		"changed host key":   {Repository{URL: address, Key: key, NewHost: true, HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(other.PublicKey())))}, "changed to SHA256:"},
		"wrong key":          {Repository{URL: address, Key: wrong, HostKey: trusted}, "SSH key was refused"},
		"no key":             {Repository{URL: address}, "needs an SSH private key"},
		"token":              {Repository{URL: address, Token: "x"}, "instead of an access token"},
		"missing repository": {Repository{URL: "ssh://deploy@" + at + "/gone.git", Key: key, HostKey: trusted}, "repository"},
		"other host":         {Repository{URL: "git@127.0.0.1:open.git", Key: key}, "is not allowed"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := client.Fetch(t.Context(), test.source)
			require.ErrorContains(t, err, test.problem)
		})
	}
}

func TestSilentSSHServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	_, key := newKey(t)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	at := listener.Addr().String()
	_, err = NewClient(NewHosts([]string{at})).Head(ctx, Repository{URL: "ssh://git@" + at + "/a.git", Key: key, NewHost: true})
	require.ErrorContains(t, err, "took too long")
}
