// Package gitreport marks commits on Git servers as pending, passed or failed. It knows the APIs of
// GitHub, GitLab, Gitea and Forgejo.
package gitreport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/gitsource"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

const (
	// Timeout is how long a request to a Git server may take.
	Timeout = 15 * time.Second
	// maxDescription is what GitHub takes. The others take more.
	maxDescription = 140
	maxLabel       = 100
	maxURL         = 1000
	maxAnswer      = 64 << 10
	// maxReason is how much of an answer to show.
	maxReason = 200
)

// The states of a mark.
const (
	Pending = "pending"
	Running = "running"
	Passed  = "passed"
	Failed  = "failed"
	// Skipped means that the job never ran.
	Skipped = "skipped"
)

var states = map[string]map[string]string{
	model.GitHub: {Pending: "pending", Running: "pending", Passed: "success", Failed: "failure", Skipped: "error"},
	model.GitLab: {Pending: "pending", Running: "running", Passed: "success", Failed: "failed", Skipped: "canceled"},
	model.Gitea:  {Pending: "pending", Running: "pending", Passed: "success", Failed: "failure", Skipped: "error"},
}

var pathSegment = regexp.MustCompile(`^[\w.~+-]{1,255}$`)

// Mark is what to show at a commit. Everyone who can see the repository can read it.
type Mark struct {
	State       string
	Description string
	// Link is the page of the run, or empty.
	Link string
}

// Key tells marks apart that look different on the server. GitLab refuses to set a state again.
func (m Mark) Key(report model.GitReport) string {
	if report.Server == model.GitLab {
		return states[report.Server][m.State]
	}
	return m.State + ": " + m.Description
}

// RetryError tells that the same request can work later.
type RetryError struct{ error }

func (e RetryError) Unwrap() error { return e.error }

// Retry marks an error as one that can pass.
func Retry(err error) error { return RetryError{err} }

// loadError hides what the database said from the people who see the run.
type loadError struct{ cause error }

func (loadError) Error() string { return "the credential can't be loaded" }

// Cause returns what to log about an error.
func Cause(err error) error {
	if load, ok := errors.AsType[loadError](err); ok {
		return load.cause
	}
	return err
}

// Reporter talks to the Git servers.
type Reporter struct {
	database *gorm.DB
	// box is nil when the credential store is off.
	box *credentials.Box
	// hosts are the servers that Agartha may reach, as for reading repositories.
	hosts gitsource.Hosts
	http  *http.Client
}

// New creates a reporter that only reaches the given hosts.
func New(database *gorm.DB, box *credentials.Box, hosts gitsource.Hosts) *Reporter {
	return NewWithTransport(database, box, hosts, nil)
}

// NewWithTransport creates a reporter that sends its requests in another way, such as in tests.
func NewWithTransport(database *gorm.DB, box *credentials.Box, hosts gitsource.Hosts, transport http.RoundTripper) *Reporter {
	return &Reporter{database: database, box: box, hosts: hosts, http: &http.Client{
		Timeout: Timeout, Transport: transport,
		// The token must not go anywhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// place is a repository on a server.
type place struct {
	host string
	// prefix is the path of a Gitea server that has its host not for itself, or empty.
	prefix string
	// repository is its path, such as team/plays.
	repository string
}

// locate reads the address of a repository.
func (r *Reporter) locate(report model.GitReport) (place, error) {
	if states[report.Server] == nil {
		return place{}, errors.New("the Git server must be github, gitlab or gitea")
	}
	if len(report.URL) > maxURL {
		return place{}, errors.New("the address of the repository is too long")
	}
	address, err := url.Parse(report.URL)
	if err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return place{}, errors.New("the address of the repository must start with https:// and hold no credentials")
	}
	host := strings.ToLower(address.Host)
	if !slices.Contains(r.hosts, host) {
		return place{}, fmt.Errorf("reporting to %s is not allowed. An administrator can add it to playbooks.import_hosts", host)
	}
	segments := strings.Split(strings.TrimSuffix(strings.Trim(address.Path, "/"), ".git"), "/")
	valid := len(segments) >= 2 && (report.Server != model.GitHub || len(segments) == 2)
	for _, segment := range segments {
		valid = valid && pathSegment.MatchString(segment) && segment != "." && segment != ".."
	}
	if !valid {
		return place{}, errors.New("the address must be that of a repository, such as https://git.example.com/team/plays")
	}
	found := place{host: host}
	if owner := len(segments) - 2; report.Server == model.Gitea && owner > 0 {
		found.prefix, segments = "/"+strings.Join(segments[:owner], "/"), segments[owner:]
	}
	found.repository = strings.Join(segments, "/")
	return found, nil
}

// api returns the address of the repository in the API of its server.
func (p place) api(server string) string {
	switch server {
	case model.GitLab:
		return "https://" + p.host + "/api/v4/projects/" + url.PathEscape(p.repository)
	case model.Gitea:
		return "https://" + p.host + p.prefix + "/api/v1/repos/" + p.repository
	}
	if p.host == "github.com" || strings.HasSuffix(p.host, ".ghe.com") {
		return "https://api." + p.host + "/repos/" + p.repository
	}
	return "https://" + p.host + "/api/v3/repos/" + p.repository
}

// Validate returns what is wrong with where to report, or an empty text. The error is for failures of
// Agartha itself.
func (r *Reporter) Validate(ctx context.Context, user model.AuthUser, report model.GitReport) (string, error) {
	if _, err := r.locate(report); err != nil {
		return sentence(err), nil
	}
	if len(report.Label) > maxLabel || strings.ContainsFunc(report.Label, func(char rune) bool { return char < ' ' }) {
		return fmt.Sprintf("The label can have %d characters at most, in one line.", maxLabel), nil
	}
	if r.box == nil {
		return sentence(credentials.ErrOff), nil
	}
	_, err := r.credential(ctx, user, report)
	if problem, ok := errors.AsType[problemError](err); ok {
		return sentence(problem), nil
	}
	return "", Cause(err)
}

// problemError is a reason that the user can do something about.
type problemError struct{ error }

func (r *Reporter) credential(ctx context.Context, user model.AuthUser, report model.GitReport) (model.Credential, error) {
	usable, err := credentials.Usable(ctx, r.database, user, []uint{report.CredentialID})
	switch {
	case errors.Is(err, credentials.ErrMissing):
		return model.Credential{}, problemError{fmt.Errorf("the credential %w", credentials.ErrMissing)}
	case err != nil:
		return model.Credential{}, RetryError{loadError{err}}
	case len(usable) != 1 || usable[0].Kind != model.CredentialGitToken:
		return model.Credential{}, problemError{errors.New("the credential must be a Git access token")}
	}
	return usable[0], nil
}

// token returns the token of the report, if the user may still use it.
func (r *Reporter) token(ctx context.Context, user model.AuthUser, report model.GitReport) (string, error) {
	if r.box == nil {
		return "", credentials.ErrOff
	}
	credential, err := r.credential(ctx, user, report)
	if err != nil {
		return "", err
	}
	secret, err := r.box.Secret(ctx, r.database, credential)
	if err != nil {
		if credential.StoreID != nil {
			// The store may be down.
			return "", RetryError{fmt.Errorf("%s: %w", credential.Name, err)}
		}
		return "", fmt.Errorf("%s: %w", credential.Name, err)
	}
	return secret.Token, nil
}

// Same tells whether a webhook came from the repository of the report.
func (r *Reporter) Same(report model.GitReport, repository string) bool {
	found, err := r.locate(report)
	return err == nil && strings.EqualFold(found.repository, repository)
}

// Check finds out whether the user's token can read the repository. Whether it may also mark commits only
// shows when it does.
func (r *Reporter) Check(ctx context.Context, user model.AuthUser, report model.GitReport) error {
	found, err := r.locate(report)
	if err != nil {
		return err
	}
	token, err := r.token(ctx, user, report)
	if err != nil {
		return err
	}
	return r.send(ctx, report.Server, found, http.MethodGet, "", token, nil)
}

// Send marks a commit. The ref is its branch or tag.
func (r *Reporter) Send(ctx context.Context, user model.AuthUser, report model.GitReport, commit, ref string, mark Mark) error {
	found, err := r.locate(report)
	if err != nil {
		return err
	}
	token, err := r.token(ctx, user, report)
	if err != nil {
		return err
	}
	body := map[string]string{"state": states[report.Server][mark.State], "description": shorten(mark.Description, maxDescription)}
	if report.Server == model.GitLab {
		body["name"] = report.Label
		if ref != "" {
			body["ref"] = ref
		}
	} else {
		body["context"] = report.Label
	}
	if mark.Link != "" {
		body["target_url"] = mark.Link
	}
	return r.send(ctx, report.Server, found, http.MethodPost, "/statuses/"+commit, token, body)
}

func (r *Reporter) send(ctx context.Context, server string, where place, method, path, token string, input map[string]string) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode the report: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, where.api(server)+path, body)
	if err != nil {
		return errors.New("the address of the repository is not valid")
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "agartha")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	switch server {
	case model.GitLab:
		request.Header.Set("PRIVATE-TOKEN", token)
	case model.Gitea:
		request.Header.Set("Authorization", "token "+token)
	default:
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := r.http.Do(request)
	if err != nil {
		if failure, ok := errors.AsType[*url.Error](err); ok {
			err = failure.Err
		}
		return RetryError{fmt.Errorf("the Git server %s can't be reached: %w", where.host, err)}
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	return refusal(server, where.host, token, response, answer)
}

// refusal explains an answer that isn't a success. It returns nil if the commit has the state already, such as when
// an earlier answer got lost.
func refusal(server, host, token string, response *http.Response, answer []byte) error {
	reason := ""
	var told struct {
		Message any    `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(answer, &told) == nil {
		reason, _ = told.Message.(string)
		if reason == "" {
			reason = told.Error
		}
	}
	if server == model.GitLab && response.StatusCode == http.StatusBadRequest && strings.HasPrefix(reason, "Cannot transition status") {
		return nil
	}
	text := fmt.Sprintf("the Git server %s answered with status %d", host, response.StatusCode)
	if reason = strings.TrimSuffix(strings.Join(strings.Fields(reason), " "), "."); reason != "" && !strings.Contains(reason, token) {
		text += " (" + shorten(reason, maxReason) + ")"
	}
	limited := response.StatusCode == http.StatusForbidden && (response.Header.Get("X-RateLimit-Remaining") == "0" || response.Header.Get("Retry-After") != "")
	switch code := response.StatusCode; {
	case limited || code >= 500 || code == http.StatusRequestTimeout || code == http.StatusConflict || code == http.StatusTooManyRequests:
		return RetryError{errors.New(text)}
	case code == http.StatusUnauthorized:
		text += ". The token is wrong or has expired"
	case code == http.StatusForbidden || code == http.StatusNotFound:
		text += ". Check the address, and that the token may write commit statuses there"
	case code >= 300 && code < 400:
		text += ". The repository may have moved, so check its address"
	}
	return errors.New(text)
}

func shorten(text string, length int) string {
	characters := []rune(text)
	if len(characters) <= length {
		return text
	}
	return string(characters[:length-1]) + "…"
}

func sentence(err error) string {
	message := err.Error()
	return strings.ToUpper(message[:1]) + strings.TrimSuffix(message[1:], ".") + "."
}
