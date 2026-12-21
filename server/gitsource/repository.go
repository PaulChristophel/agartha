// Package gitsource reads Git repositories over HTTPS and SSH, and looks for new commits.
package gitsource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

const (
	// maxSize is what a branch may need, compressed. It is held in memory.
	maxSize = 50 << 20
	// Timeout is how long reading a repository may take.
	Timeout = time.Minute
)

// Hosts are the servers that Agartha may reach. Without that limit, users could make it send requests
// to addresses that only it can reach.
type Hosts []string

// NewHosts normalizes the names of hosts.
func NewHosts(names []string) Hosts {
	hosts := make(Hosts, 0, len(names))
	for _, host := range names {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

// Check refuses addresses that aren't HTTPS or whose host isn't allowed.
func (h Hosts) Check(address *url.URL) error {
	if address.Scheme != "https" || address.Host == "" || address.User != nil {
		return errors.New("the address must start with https:// and hold no credentials")
	}
	return h.checkHost(address.Host)
}

func (h Hosts) checkHost(host string) error {
	if len(h) == 0 {
		return errors.New("importing from other servers is turned off")
	}
	if !slices.Contains(h, strings.ToLower(host)) {
		return fmt.Errorf("importing from %s is not allowed. Allowed hosts: %s", host, strings.Join(h, ", "))
	}
	return nil
}

// Redirect keeps an HTTP client within the hosts.
func (h Hosts) Redirect(request *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	return h.Check(request.URL)
}

// Client reads repositories.
type Client struct {
	Hosts Hosts
	http  *http.Client
}

// NewClient creates a client that only reaches the given hosts.
func NewClient(hosts Hosts) *Client {
	return &Client{Hosts: hosts, http: &http.Client{Timeout: Timeout, CheckRedirect: hosts.Redirect}}
}

// Repository is a branch or tag of a Git repository.
type Repository struct {
	// URL starts with https:// or ssh://, or has the short form of SSH, such as git@host:path.
	URL string
	// Ref is a branch or a tag. Without one, it is the default branch.
	Ref string
	// Username is for servers that want the one that belongs to the token or key.
	Username, Token string
	// Key is a private SSH key.
	Key string
	// HostKey is what an SSH server must identify itself with, as in authorized_keys.
	HostKey string
	// NewHost accepts any key if there is no HostKey. The caller must let the user check the one in
	// Snapshot then.
	NewHost bool
}

// Snapshot is a repository as it was when it was read.
type Snapshot struct {
	Tree   *object.Tree
	Commit string
	// HostKey is what the SSH server identified itself with.
	HostKey string
}

// IsSSH reports whether an address is for SSH.
func IsSSH(address string) bool {
	return strings.HasPrefix(address, "ssh://") || !strings.Contains(address, "://")
}

// folderAddress matches the addresses of the pages of GitHub and GitLab for a branch and a folder.
var folderAddress = regexp.MustCompile(`^/(.+?)/(?:-/)?tree/([^/]+)(/.*)?$`)

// SplitAddress checks the address of a repository. It can be that of a page for a folder, which names
// the branch and the folder too.
func SplitAddress(raw, ref string) (address, branch, folder string, err error) {
	raw, ref = strings.TrimSpace(raw), strings.TrimSpace(ref)
	if IsSSH(raw) {
		if _, err := sshEndpoint(raw); err != nil {
			return "", "", "", err
		}
		return raw, ref, "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", "", "", errors.New("the address is not valid")
	}
	if parsed.Scheme != "https" {
		return "", "", "", errors.New("the address must start with https:// or ssh://, or look like git@host:path")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", "", errors.New("the address must be that of a repository, without a question mark or #")
	}
	if match := folderAddress.FindStringSubmatch(parsed.Path); match != nil {
		parsed.Path, parsed.RawPath = "/"+match[1], ""
		if ref == "" {
			ref = match[2]
		}
		folder = strings.Trim(match[3], "/")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	if parsed.Path == "" {
		return "", "", "", errors.New("the address names no repository")
	}
	return parsed.String(), ref, folder, nil
}

// SafePath reports whether a path stays within its folder and can be used everywhere.
func SafePath(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == '\\' })
}

// Name suggests a name for what a repository holds.
func Name(address, folder string) string {
	if folder != "" {
		return path.Base(folder)
	}
	if IsSSH(address) {
		address = address[strings.LastIndex(address, ":")+1:]
	}
	return strings.TrimSuffix(path.Base(address), ".git")
}

type connection struct {
	host    string
	session transport.UploadPackSession
	refs    *packp.AdvRefs
	commit  plumbing.Hash
	hostKey string
}

func (c connection) close() {
	if c.session != nil {
		_ = c.session.Close()
	}
}

// open connects to a repository and finds the commit that the branch or tag is at.
func (c *Client) open(ctx context.Context, source Repository) (connection, error) {
	var found connection
	var err error
	if IsSSH(source.URL) {
		err = c.openSSH(ctx, source, &found)
	} else {
		err = c.openHTTP(source, &found)
	}
	if err != nil {
		return found, err
	}
	if found.refs, err = found.session.AdvertisedReferencesContext(ctx); err != nil {
		found.close()
		return found, explain(ctx, found.host, source, err)
	}
	if found.commit, err = resolve(found.refs, source.Ref); err != nil {
		found.close()
	}
	return found, err
}

func (c *Client) openHTTP(source Repository, found *connection) error {
	address, err := url.Parse(source.URL)
	if err != nil {
		return errors.New("the address is not valid")
	}
	if err := c.Hosts.Check(address); err != nil {
		return err
	}
	if source.Key != "" {
		return errors.New("an address with https:// needs a Git access token instead of an SSH key")
	}
	endpoint, err := transport.NewEndpoint(source.URL)
	if err != nil {
		return errors.New("the address is not valid")
	}
	found.host = address.Host
	var auth transport.AuthMethod
	if source.Token != "" {
		username := source.Username
		if username == "" {
			// Servers ignore it, but it can't be empty.
			username = "git"
		}
		auth = &githttp.BasicAuth{Username: username, Password: source.Token}
	}
	if found.session, err = githttp.NewClient(c.http).NewUploadPackSession(endpoint, auth); err != nil {
		return explain(context.Background(), found.host, source, err)
	}
	return nil
}

func resolve(refs *packp.AdvRefs, ref string) (plumbing.Hash, error) {
	if ref == "" {
		if refs.Head == nil {
			return plumbing.ZeroHash, errors.New("the repository has no default branch")
		}
		return *refs.Head, nil
	}
	for _, name := range []string{"refs/heads/" + ref, "refs/tags/" + ref} {
		// The commit that an annotated tag points to.
		if hash, found := refs.Peeled[name]; found {
			return hash, nil
		}
		if hash, found := refs.References[name]; found {
			return hash, nil
		}
	}
	return plumbing.ZeroHash, fmt.Errorf("the repository has no branch or tag %q", ref)
}

// explain tells why Git failed, without the address that url.Error adds.
func explain(ctx context.Context, host string, source Repository, err error) error {
	secret := source.Token != "" || source.Key != ""
	switch {
	case errors.Is(err, transport.ErrAuthenticationRequired), errors.Is(err, transport.ErrAuthorizationFailed):
		if secret {
			return fmt.Errorf("the access token was refused by %s", host)
		}
		return fmt.Errorf("there is no such public repository on %s. A private one needs an access token", host)
	case errors.Is(err, transport.ErrRepositoryNotFound):
		if secret {
			return fmt.Errorf("there is no such repository on %s, or the credential may not read it", host)
		}
		return fmt.Errorf("there is no such public repository on %s. A private one needs an access token", host)
	case errors.Is(err, transport.ErrEmptyRemoteRepository):
		return errors.New("the repository is empty")
	case errors.Is(err, errSize):
		return errSize
	}
	var network net.Error
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &network) && network.Timeout()) {
		return fmt.Errorf("the answer from %s took too long", host)
	}
	if urlError, ok := errors.AsType[*url.Error](err); ok {
		err = urlError.Err
	}
	return fmt.Errorf("the repository can't be read from %s: %w", host, err)
}

var errSize = fmt.Errorf("the repository is larger than %d MB", maxSize>>20)

type limited struct {
	reader io.Reader
	left   int64
}

func (l *limited) Read(buffer []byte) (int, error) {
	read, err := l.reader.Read(buffer)
	if l.left -= int64(read); l.left < 0 {
		return 0, errSize
	}
	return read, err
}

// Head returns the commit that a branch or tag is at.
func (c *Client) Head(ctx context.Context, source Repository) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	opened, err := c.open(ctx, source)
	if err != nil {
		return "", err
	}
	opened.close()
	return opened.commit.String(), nil
}

// Fetch downloads a branch or tag without its history.
func (c *Client) Fetch(ctx context.Context, source Repository) (Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	opened, err := c.open(ctx, source)
	if err != nil {
		return Snapshot{}, err
	}
	defer opened.close()
	request := packp.NewUploadPackRequest()
	request.Wants = []plumbing.Hash{opened.commit}
	for _, wanted := range []capability.Capability{capability.Shallow, capability.OFSDelta, capability.NoProgress} {
		if !opened.refs.Capabilities.Supports(wanted) {
			continue
		}
		if err := request.Capabilities.Set(wanted); err != nil {
			return Snapshot{}, err
		}
		if wanted == capability.Shallow {
			request.Depth = packp.DepthCommits(1)
		}
	}
	response, err := opened.session.UploadPack(ctx, request)
	if err != nil {
		return Snapshot{}, explain(ctx, opened.host, source, err)
	}
	defer func() { _ = response.Close() }()
	storage := filesystem.NewStorage(memfs.New(), cache.NewObjectLRU(8*cache.MiByte))
	if err := packfile.UpdateObjectStorage(storage, &limited{reader: response, left: maxSize}); err != nil {
		return Snapshot{}, explain(ctx, opened.host, source, err)
	}
	commit, err := object.GetCommit(storage, opened.commit)
	if err != nil {
		return Snapshot{}, explain(ctx, opened.host, source, err)
	}
	tree, err := commit.Tree()
	if err != nil {
		return Snapshot{}, explain(ctx, opened.host, source, err)
	}
	return Snapshot{Tree: tree, Commit: opened.commit.String(), HostKey: opened.hostKey}, nil
}

// File is a file of a repository.
type File struct {
	Data       []byte
	Executable bool
}

// Files are what a folder of a repository holds, by their path in it.
type Files struct {
	Files map[string]File
	// Links and Modules are how many symbolic links and submodules were left out.
	Links, Modules int
}

// maxNames is how many files Names looks at.
const maxNames = 50000

// Names returns the paths of all files that are wanted, without reading them.
func (s Snapshot) Names(wanted func(string) bool) ([]string, error) {
	walker, names := object.NewTreeWalker(s.Tree, true, nil), []string{}
	defer walker.Close()
	for range maxNames {
		name, entry, err := walker.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.New("the files of the repository can't be read")
		}
		if (entry.Mode == filemode.Regular || entry.Mode == filemode.Executable || entry.Mode == filemode.Deprecated) && SafePath(name) && wanted(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// Read reads the files in a folder that are wanted, up to a number and a total size.
func (s Snapshot) Read(folder string, wanted func(string) bool, maxFiles, maxBytes int) (Files, error) {
	result := Files{Files: map[string]File{}}
	tree := s.Tree
	if folder != "" {
		var err error
		if tree, err = tree.Tree(folder); err != nil {
			return result, fmt.Errorf("the repository has no folder %q", folder)
		}
	}
	left, total := object.NewTreeWalker(tree, true, nil), 0
	defer left.Close()
	for {
		name, entry, err := left.Next()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return result, errors.New("the files of the repository can't be read")
		}
		switch {
		case entry.Mode == filemode.Dir || !wanted(name):
			continue
		case entry.Mode == filemode.Submodule:
			result.Modules++
			continue
		case entry.Mode == filemode.Symlink:
			result.Links++
			continue
		case !SafePath(name):
			return result, fmt.Errorf("the repository holds the unsafe path %q", name)
		case len(result.Files) == maxFiles:
			return result, fmt.Errorf("there are more than %d files. Choose a folder with fewer", maxFiles)
		}
		file, err := tree.TreeEntryFile(&entry)
		if err != nil {
			return result, fmt.Errorf("%s can't be read from the repository", name)
		}
		if total += int(min(file.Size, int64(maxBytes)+1)); total > maxBytes {
			return result, fmt.Errorf("the files are larger than %s. Choose a folder with fewer", size(maxBytes))
		}
		content, err := file.Contents()
		if err != nil {
			return result, fmt.Errorf("%s can't be read from the repository", name)
		}
		result.Files[name] = File{Data: []byte(content), Executable: entry.Mode == filemode.Executable}
	}
}

func size(bytes int) string {
	if bytes < 1<<20 {
		return strconv.Itoa(bytes>>10) + " KB"
	}
	return strconv.Itoa(bytes>>20) + " MB"
}
