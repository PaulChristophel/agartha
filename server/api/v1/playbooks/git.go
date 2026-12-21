package playbooks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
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
	// maxRepositorySize is what a branch may need, compressed. It is held in memory.
	maxRepositorySize = 50 << 20
	gitTimeout        = time.Minute
)

// repository is a branch or tag of a Git repository.
type repository struct {
	// URL starts with https://.
	URL string
	// Ref is a branch or a tag. Without one, it is the default branch.
	Ref string
	// Username is for servers that want the one that belongs to the token.
	Username, Token string
}

// splitAddress takes the address of a repository's page apart, which can name a branch and a folder.
func splitAddress(rawURL, ref, folder string) (string, string, string, error) {
	address, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", "", "", errors.New("the address is not valid")
	}
	if address.RawQuery != "" || address.Fragment != "" {
		return "", "", "", errors.New("the address must be that of a repository, without a question mark or #")
	}
	ref, folder = strings.TrimSpace(ref), strings.Trim(strings.TrimSpace(folder), "/")
	if match := repositoryPath.FindStringSubmatch(address.Path); match != nil && match[2] != "" {
		address.Path, address.RawPath = "/"+match[1], ""
		if ref == "" {
			ref = match[2]
		}
		if folder == "" {
			folder = strings.Trim(match[3], "/")
		}
	}
	address.Path = strings.TrimRight(address.Path, "/")
	if address.Path == "" {
		return "", "", "", errors.New("the address names no repository")
	}
	if folder != "" && !safePath(folder) {
		return "", "", "", errors.New("the folder is not valid")
	}
	return address.String(), ref, folder, nil
}

// open connects to a repository and returns the commit that the branch or tag is at.
func (i importer) open(ctx context.Context, source repository) (transport.UploadPackSession, *packp.AdvRefs, plumbing.Hash, error) {
	var commit plumbing.Hash
	if len(i.hosts) == 0 {
		return nil, nil, commit, errors.New("importing playbooks is turned off")
	}
	address, err := url.Parse(source.URL)
	if err != nil {
		return nil, nil, commit, errors.New("the address is not valid")
	}
	if err := i.check(address); err != nil {
		return nil, nil, commit, err
	}
	endpoint, err := transport.NewEndpoint(source.URL)
	if err != nil {
		return nil, nil, commit, errors.New("the address is not valid")
	}
	var auth transport.AuthMethod
	if source.Token != "" {
		username := source.Username
		if username == "" {
			// Servers ignore it, but it can't be empty.
			username = "git"
		}
		auth = &githttp.BasicAuth{Username: username, Password: source.Token}
	}
	session, err := githttp.NewClient(i.gitClient).NewUploadPackSession(endpoint, auth)
	if err != nil {
		return nil, nil, commit, gitError(address.Host, source, err)
	}
	refs, err := session.AdvertisedReferencesContext(ctx)
	if err != nil {
		return nil, nil, commit, gitError(address.Host, source, err)
	}
	if source.Ref == "" {
		if refs.Head == nil {
			return nil, nil, commit, errors.New("the repository has no default branch")
		}
		return session, refs, *refs.Head, nil
	}
	for _, name := range []string{"refs/heads/" + source.Ref, "refs/tags/" + source.Ref} {
		// The commit that an annotated tag points to.
		if hash, found := refs.Peeled[name]; found {
			return session, refs, hash, nil
		}
		if hash, found := refs.References[name]; found {
			return session, refs, hash, nil
		}
	}
	return nil, nil, commit, fmt.Errorf("the repository has no branch or tag %q", source.Ref)
}

// gitError explains why Git failed, without the address that url.Error adds.
func gitError(host string, source repository, err error) error {
	switch {
	case errors.Is(err, transport.ErrAuthenticationRequired), errors.Is(err, transport.ErrAuthorizationFailed):
		if source.Token != "" {
			return fmt.Errorf("the access token was refused by %s", host)
		}
		return fmt.Errorf("there is no such public repository on %s. A private one needs an access token", host)
	case errors.Is(err, transport.ErrRepositoryNotFound):
		if source.Token != "" {
			return fmt.Errorf("there is no such repository on %s, or the access token may not read it", host)
		}
		return fmt.Errorf("there is no such public repository on %s. A private one needs an access token", host)
	case errors.Is(err, transport.ErrEmptyRemoteRepository):
		return errors.New("the repository is empty")
	case errors.Is(err, errRepositorySize):
		return errRepositorySize
	}
	var network net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &network) && network.Timeout()) {
		return fmt.Errorf("the answer from %s took too long", host)
	}
	if urlError, ok := errors.AsType[*url.Error](err); ok {
		err = urlError.Err
	}
	return fmt.Errorf("the repository can't be read from %s: %w", host, err)
}

var errRepositorySize = fmt.Errorf("the repository is larger than %d MB", maxRepositorySize>>20)

type limited struct {
	reader io.Reader
	left   int64
}

func (l *limited) Read(buffer []byte) (int, error) {
	read, err := l.reader.Read(buffer)
	if l.left -= int64(read); l.left < 0 {
		return 0, errRepositorySize
	}
	return read, err
}

// head returns the commit that a branch or tag is at.
func (i importer) head(ctx context.Context, source repository) (string, error) {
	_, _, commit, err := i.open(ctx, source)
	return commit.String(), err
}

// fetch downloads a branch or tag without its history, and keeps the files in the folder. It also
// returns the commit.
func (i importer) fetch(ctx context.Context, source repository, folder string) (*project, string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	session, refs, commit, err := i.open(ctx, source)
	if err != nil {
		return nil, "", err
	}
	host, _, _ := strings.Cut(strings.TrimPrefix(source.URL, "https://"), "/")
	request := packp.NewUploadPackRequest()
	request.Wants = []plumbing.Hash{commit}
	for _, wanted := range []capability.Capability{capability.Shallow, capability.OFSDelta, capability.NoProgress} {
		if !refs.Capabilities.Supports(wanted) {
			continue
		}
		if err := request.Capabilities.Set(wanted); err != nil {
			return nil, "", err
		}
		if wanted == capability.Shallow {
			request.Depth = packp.DepthCommits(1)
		}
	}
	response, err := session.UploadPack(ctx, request)
	if err != nil {
		return nil, "", gitError(host, source, err)
	}
	defer func() { _ = response.Close() }()
	storage := filesystem.NewStorage(memfs.New(), cache.NewObjectLRU(8*cache.MiByte))
	if err := packfile.UpdateObjectStorage(storage, &limited{reader: response, left: maxRepositorySize}); err != nil {
		return nil, "", gitError(host, source, err)
	}
	loaded, err := object.GetCommit(storage, commit)
	if err != nil {
		return nil, "", gitError(host, source, err)
	}
	tree, err := loaded.Tree()
	if err == nil && folder != "" {
		if tree, err = tree.Tree(folder); err != nil {
			return nil, "", fmt.Errorf("the repository has no folder %q", folder)
		}
	}
	if err != nil {
		return nil, "", gitError(host, source, err)
	}
	files, err := filesOf(tree)
	return files, commit.String(), err
}

// filesOf reads the files of a tree, within the same limits as those of a zip file.
func filesOf(tree *object.Tree) (*project, error) {
	result := &project{files: map[string]projectFile{}}
	left, total, links, modules := object.NewTreeWalker(tree, true, nil), 0, 0, 0
	defer left.Close()
	for {
		name, entry, err := left.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.New("the files of the repository can't be read")
		}
		switch {
		case entry.Mode == filemode.Dir || ignored(name):
			continue
		case entry.Mode == filemode.Submodule:
			modules++
			continue
		case entry.Mode == filemode.Symlink:
			links++
			continue
		case !safePath(name):
			return nil, fmt.Errorf("the repository holds the unsafe path %q", name)
		case len(result.files) == maxProjectFiles:
			return nil, fmt.Errorf("the project has more than %d files. Choose the folder with the playbook", maxProjectFiles)
		}
		file, err := tree.TreeEntryFile(&entry)
		if err != nil {
			return nil, fmt.Errorf("%s can't be read from the repository", name)
		}
		if total += int(min(file.Size, maxProjectSize+1)); total > maxProjectSize {
			return nil, fmt.Errorf("the project is larger than %d MB. Choose the folder with the playbook", maxProjectSize>>20)
		}
		content, err := file.Contents()
		if err != nil {
			return nil, fmt.Errorf("%s can't be read from the repository", name)
		}
		result.files[name] = projectFile{data: []byte(content), executable: entry.Mode == filemode.Executable}
	}
	if len(result.files) == 0 {
		return nil, errors.New("the repository holds no files in that folder")
	}
	if links > 0 {
		result.warnings = append(result.warnings, fmt.Sprintf("Left out %d symbolic links, which projects can't hold.", links))
	}
	if modules > 0 {
		result.warnings = append(result.warnings, fmt.Sprintf("Left out %d Git submodules.", modules))
	}
	return result, nil
}

// repositoryName suggests a name for the playbook.
func repositoryName(address, folder string) string {
	if folder != "" {
		return path.Base(folder)
	}
	return strings.TrimSuffix(path.Base(address), ".git")
}

func gitClient(redirect func(*http.Request, []*http.Request) error) *http.Client {
	return &http.Client{Timeout: gitTimeout, CheckRedirect: redirect}
}
