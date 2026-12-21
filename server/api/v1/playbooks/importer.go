package playbooks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Repositories may be larger than what is kept of them.
const maxDownloadSize = 20 << 20

// importer downloads playbooks, but only from configured hosts. Without that limit, users could
// make the server request addresses that only it can reach.
type importer struct {
	hosts     []string
	client    *http.Client
	gitClient *http.Client
}

func newImporter(hosts []string) importer {
	allowed := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			allowed = append(allowed, host)
		}
	}
	i := importer{hosts: allowed}
	redirect := func(request *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return i.check(request.URL)
	}
	i.client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: redirect}
	i.gitClient = gitClient(redirect)
	return i
}

func (i importer) check(address *url.URL) error {
	if address.Scheme != "https" || address.Host == "" || address.User != nil {
		return errors.New("the address must start with https:// and hold no credentials")
	}
	if !slices.Contains(i.hosts, strings.ToLower(address.Host)) {
		return fmt.Errorf("importing from %s is not allowed. Allowed hosts: %s", address.Host, strings.Join(i.hosts, ", "))
	}
	return nil
}

// load downloads a single playbook, or a whole repository or one of its folders.
func (i importer) load(ctx context.Context, rawURL string) (Imported, error) {
	if len(i.hosts) == 0 {
		return Imported{}, errors.New("importing playbooks is turned off")
	}
	address, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return Imported{}, errors.New("the address is not valid")
	}
	if err := i.check(address); err != nil {
		return Imported{}, err
	}
	if source := repositoryArchive(address); source != nil {
		archive, err := i.download(ctx, source.address, maxDownloadSize)
		if err != nil {
			return Imported{}, err
		}
		return importProject(source.name, archive, source.folder)
	}
	content, err := i.download(ctx, rawFile(address), maxContentSize)
	if err != nil {
		return Imported{}, err
	}
	if _, err := parse(string(content)); err != nil {
		return Imported{}, err
	}
	name := path.Base(address.Path)
	return Imported{Name: strings.TrimSuffix(name, path.Ext(name)), Content: string(content)}, nil
}

func (i importer) download(ctx context.Context, address *url.URL, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, errors.New("the address is not valid")
	}
	response, err := i.client.Do(request)
	if err != nil {
		// Leave out the address that url.Error adds, since redirects can carry tokens.
		if urlError, ok := errors.AsType[*url.Error](err); ok {
			err = urlError.Err
		}
		return nil, fmt.Errorf("the download failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the download failed: %s answered %s", response.Request.URL.Host, response.Status)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, errors.New("the download was interrupted")
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("the download is larger than %d KB", limit>>10)
	}
	return content, nil
}

// importProject keeps the files that a playbook can use.
func importProject(name string, archive []byte, folder string) (Imported, error) {
	files, err := readProject(archive, true, folder)
	if err != nil {
		return Imported{}, err
	}
	return files.imported(name)
}

// imported returns the project with its playbooks, the most likely one first.
func (files *project) imported(name string) (Imported, error) {
	entries := files.entries()
	if len(entries) == 0 {
		return Imported{}, errors.New("the project holds no playbook")
	}
	packed, err := files.pack()
	if err != nil {
		return Imported{}, err
	}
	content, err := files.content(entries[0])
	if err != nil {
		return Imported{}, err
	}
	return Imported{
		Name: name, Content: content, Archive: packed, Entry: entries[0], Entries: entries, Files: files.names(),
		Warnings: files.warnings,
	}, nil
}

type repositorySource struct {
	address *url.URL
	name    string
	folder  string
}

var repositoryPath = regexp.MustCompile(`^/([^/]+(?:/[^/]+)+?)(?:/-)?(?:/tree/([^/]+)(/.*)?)?/?$`)

// repositoryArchive recognizes the address of a repository, or of a folder in it, on GitHub or
// GitLab. A branch whose name holds a slash can't be told apart from a folder.
func repositoryArchive(address *url.URL) *repositorySource {
	if strings.Contains(address.Path, "/blob/") || strings.Contains(address.Path, "/raw/") || isPlaybookFile(address.Path) {
		return nil
	}
	match := repositoryPath.FindStringSubmatch(address.Path)
	if match == nil {
		return nil
	}
	repository, ref := strings.TrimSuffix(match[1], ".git"), match[2]
	if ref == "" {
		ref = "HEAD"
	}
	archive := &url.URL{Scheme: address.Scheme, Host: address.Host}
	name := path.Base(repository)
	if strings.Contains(address.Host, "gitlab") || strings.Contains(address.Path, "/-/") {
		archive.Path = fmt.Sprintf("/%s/-/archive/%s/%s.zip", repository, ref, name)
	} else {
		archive.Path = fmt.Sprintf("/%s/archive/%s.zip", repository, ref)
	}
	return &repositorySource{address: archive, name: name, folder: match[3]}
}

func isPlaybookFile(name string) bool {
	extension := strings.ToLower(path.Ext(name))
	return extension == ".yml" || extension == ".yaml"
}

// rawFile turns the address of a file's page on GitHub or GitLab into that of the file itself.
func rawFile(address *url.URL) *url.URL {
	raw := *address
	raw.RawPath = ""
	raw.Fragment = ""
	raw.Path = strings.Replace(raw.Path, "/blob/", "/raw/", 1)
	return &raw
}
