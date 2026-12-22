// Package secretstores reads secrets from HashiCorp Vault, 1Password, AWS Secrets Manager and Azure Key
// Vault.
package secretstores

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

const (
	// Timeout is how long reading the secrets of one credential may take.
	Timeout = 20 * time.Second
	// maxAnswer is how much an answer of a store may hold.
	maxAnswer = 1 << 20
)

// The ways to sign in to HashiCorp Vault.
const (
	AuthToken   = "token"
	AuthAppRole = "approle"
)

// Settings say how to reach a store.
type Settings = model.StoreSettings

// Store is a connection to a store.
type Store interface {
	// Verify checks whether the store accepts the sign-in.
	Verify(ctx context.Context) error
	// Read returns the value that a reference points to.
	Read(ctx context.Context, reference string) (any, error)
	Close(ctx context.Context)
}

// Client opens stores, but only on configured hosts. Without that limit, users could make the server
// send requests to addresses that only it can reach.
type Client struct {
	hosts []string
	http  *http.Client
}

// New creates a client for the given hosts.
func New(hosts []string) *Client {
	client := &Client{hosts: []string{}}
	for _, host := range hosts {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			client.hosts = append(client.hosts, host)
		}
	}
	client.http = &http.Client{Timeout: Timeout, CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if request.URL.Scheme != "https" {
			return errors.New("redirected to an address without https://")
		}
		return client.check(request.URL.Host)
	}}
	return client
}

// Hosts returns the hosts that may be used.
func (c *Client) Hosts() []string {
	if c == nil {
		return []string{}
	}
	return c.hosts
}

func (c *Client) check(host string) error {
	if !slices.Contains(c.Hosts(), strings.ToLower(host)) {
		return fmt.Errorf("the host %s is not in credentials.store_hosts of the configuration of Agartha", host)
	}
	return nil
}

// Open connects to a store. The secret is the token, or the secret ID of an AppRole.
func (c *Client) Open(ctx context.Context, kind string, settings Settings, secret string) (Store, error) {
	switch {
	case kind == model.CredentialOnePassword && settings.Address == "":
		return c.openServiceAccount(ctx, secret)
	case kind == model.CredentialAWSSecrets:
		return c.openAWS(settings, secret)
	case kind == model.CredentialAzureKeyVault:
		return c.openAzure(ctx, settings, secret)
	}
	address, err := url.Parse(settings.Address)
	if err != nil || address.Scheme != "https" || address.Host == "" {
		return nil, errors.New("the address must start with https://")
	}
	if err := c.check(address.Host); err != nil {
		return nil, err
	}
	api := api{client: c.http, address: address, header: http.Header{}}
	switch kind {
	case model.CredentialHashiCorpVault:
		return openVault(ctx, api, settings, secret)
	case model.CredentialOnePassword:
		api.header.Set("Authorization", "Bearer "+secret)
		return &connect{api: api, items: map[string]*connectItem{}}, nil
	}
	return nil, errors.New("the kind of secret store is not known")
}

// Check normalizes the settings of a store.
func Check(kind string, settings Settings) (Settings, string) {
	clean := Settings{Address: strings.TrimRight(strings.TrimSpace(settings.Address), "/")}
	if clean.Address != "" || kind == model.CredentialHashiCorpVault || kind == model.CredentialAzureKeyVault {
		address, err := url.Parse(clean.Address)
		if err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" || len(clean.Address) > 500 {
			return clean, "The address must start with https:// and hold no credentials."
		}
	}
	if kind == model.CredentialAWSSecrets || kind == model.CredentialAzureKeyVault {
		return checkCloud(kind, settings, clean)
	}
	if kind != model.CredentialHashiCorpVault {
		return clean, ""
	}
	clean.Namespace, clean.Auth = strings.Trim(strings.TrimSpace(settings.Namespace), "/"), settings.Auth
	if strings.ContainsFunc(clean.Namespace, control) || len(clean.Namespace) > 500 {
		return clean, "The namespace is not valid."
	}
	switch clean.Auth {
	case AuthToken:
	case AuthAppRole:
		clean.RoleID, clean.Mount = strings.TrimSpace(settings.RoleID), strings.Trim(strings.TrimSpace(settings.Mount), "/")
		if clean.RoleID == "" || len(clean.RoleID) > 500 {
			return clean, "The role ID of the AppRole is required."
		}
		if clean.Mount == "" {
			clean.Mount = "approle"
		}
		if _, err := segments(clean.Mount); err != nil || len(clean.Mount) > 500 {
			return clean, "The mount path of the AppRole is not valid."
		}
	default:
		return clean, "Choose a token or an AppRole to sign in to HashiCorp Vault."
	}
	return clean, ""
}

// CheckReference tells what is wrong with a reference to a secret, if anything.
func CheckReference(kind, reference string) string {
	if len(reference) > 1000 {
		return "A reference has at most 1000 characters."
	}
	var err error
	switch kind {
	case model.CredentialOnePassword:
		_, err = parseItemReference(reference)
	case model.CredentialAWSSecrets:
		_, _, err = parseAWSReference(reference)
	case model.CredentialAzureKeyVault:
		_, _, _, err = parseAzureReference(reference)
	default:
		_, _, err = parseVaultReference(reference)
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func control(letter rune) bool { return letter < ' ' || letter == 0x7f }

// segments splits a path, and refuses those that lead elsewhere.
func segments(path string) ([]string, error) {
	parts := strings.Split(path, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsFunc(part, control) {
			return nil, errors.New("the path is not valid")
		}
	}
	return parts, nil
}

// api sends requests to one server.
type api struct {
	client  *http.Client
	address *url.URL
	header  http.Header
}

// status is an answer other than success.
type status struct {
	code int
	host string
}

func (s status) Error() string {
	return fmt.Sprintf("the server on %s answered with status %d", s.host, s.code)
}

// call sends a request and decodes the answer. The path is made of segments, which it escapes.
func (a api) call(ctx context.Context, method string, path []string, query url.Values, body, answer any) error {
	address := *a.address
	for _, part := range path {
		address.RawPath = address.EscapedPath() + "/" + url.PathEscape(part)
		address.Path += "/" + part
	}
	address.RawQuery = query.Encode()
	var content io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		content = strings.NewReader(string(encoded))
	}
	request, err := http.NewRequestWithContext(ctx, method, address.String(), content)
	if err != nil {
		return errors.New("the address is not valid")
	}
	request.Header = a.header.Clone()
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := a.client.Do(request)
	if err != nil {
		var network net.Error
		if errors.As(err, &network) && network.Timeout() {
			return fmt.Errorf("the answer from %s took too long", a.address.Host)
		}
		// Leave out the address that url.Error adds.
		if failed, ok := errors.AsType[*url.Error](err); ok {
			err = failed.Err
		}
		return fmt.Errorf("can't reach %s: %w", a.address.Host, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode/100 != 2 {
		return status{response.StatusCode, a.address.Host}
	}
	if answer == nil || response.StatusCode == http.StatusNoContent {
		return nil
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxAnswer))
	decoder.UseNumber()
	if err := decoder.Decode(answer); err != nil {
		return fmt.Errorf("the answer from %s can't be read", a.address.Host)
	}
	return nil
}

func answered(err error, codes ...int) bool {
	failed, ok := errors.AsType[status](err)
	return ok && slices.Contains(codes, failed.code)
}
