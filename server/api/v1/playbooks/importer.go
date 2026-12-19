package playbooks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
)

// importer downloads playbooks, but only from configured hosts. Without that limit, users could
// make the server request addresses that only it can reach.
type importer struct {
	hosts  []string
	client *http.Client
}

func newImporter(hosts []string) importer {
	allowed := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			allowed = append(allowed, host)
		}
	}
	i := importer{hosts: allowed}
	i.client = &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return i.check(request.URL)
		},
	}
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

// download returns the file's name and contents.
func (i importer) download(ctx context.Context, rawURL string) (string, string, error) {
	if len(i.hosts) == 0 {
		return "", "", errors.New("importing playbooks is turned off")
	}
	address, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", "", errors.New("the address is not valid")
	}
	if err := i.check(address); err != nil {
		return "", "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawFile(address).String(), nil)
	if err != nil {
		return "", "", errors.New("the address is not valid")
	}
	response, err := i.client.Do(request)
	if err != nil {
		// Leave out the address that url.Error adds, since redirects can carry tokens.
		if urlError, ok := errors.AsType[*url.Error](err); ok {
			err = urlError.Err
		}
		return "", "", fmt.Errorf("the download failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("the download failed: %s answered %s", response.Request.URL.Host, response.Status)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxContentSize+1))
	if err != nil {
		return "", "", errors.New("the download was interrupted")
	}
	if _, err := parse(string(content)); err != nil {
		return "", "", err
	}
	name := path.Base(address.Path)
	return strings.TrimSuffix(name, path.Ext(name)), string(content), nil
}

// rawFile turns the address of a file's page on GitHub or GitLab into that of the file itself.
func rawFile(address *url.URL) *url.URL {
	raw := *address
	raw.RawPath = ""
	raw.Fragment = ""
	raw.Path = strings.Replace(raw.Path, "/blob/", "/raw/", 1)
	return &raw
}
