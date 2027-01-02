// Package saltapi sends commands to salt-api on behalf of a user.
package saltapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

// ErrDenied means that Salt refused a command. It answers the same for missing rights and for a
// token that isn't valid any more.
var ErrDenied = errors.New("Salt refused this: the permissions don't allow it, or the Salt session ended") //nolint:staticcheck // Salt is a name.

// batchTimeout replaces Salt's 5 seconds, after which a batch leaves out slow minions.
const batchTimeout = 30

const maxAnswer = 256 << 20

// Client knows where salt-api is.
type Client struct {
	address string
	http    *http.Client
}

// NewTransport creates the transport for all connections to salt-api, which follows salt.insecure.
// Nothing else may use it, because without verification anyone in between can read and change what
// is sent.
func NewTransport(salt config.SaltOptions) *http.Transport {
	transport := &http.Transport{
		DialContext: (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	}
	if salt.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- the operator chose salt.insecure
	}
	return transport
}

// New creates a client for the salt-api in the configuration.
func New(salt config.SaltOptions) *Client {
	return NewWithTransport(salt.URL, NewTransport(salt))
}

// NewWithTransport creates a client that sends its requests through the transport.
func NewWithTransport(address string, transport http.RoundTripper) *Client {
	return &Client{address: address, http: &http.Client{
		// The token must not follow a redirect to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     transport,
	}}
}

// Session sends commands as a signed-in user.
type Session struct {
	client *Client
	token  string
}

// Session uses a token that the user got from Salt before.
func (c *Client) Session(token string) *Session {
	return &Session{client: c, token: token}
}

// Login signs in to Salt. It also returns the permissions of the user as decoded JSON.
func (c *Client) Login(ctx context.Context, username, password, eauth string) (*Session, any, error) {
	var logins []struct {
		User  string `json:"user"`
		Token string `json:"token"`
		Perms any    `json:"perms"`
	}
	credentials := map[string]string{"username": username, "password": password, "eauth": eauth}
	if err := c.post(ctx, "login", "", credentials, &logins); err != nil {
		return nil, nil, err
	}
	if len(logins) != 1 || logins[0].Token == "" || logins[0].User != username {
		return nil, nil, errors.New("the answer of Salt to the sign-in is not valid")
	}
	return c.Session(logins[0].Token), logins[0].Perms, nil
}

// Logout ends the session, so that its token is of no more use.
func (s *Session) Logout(ctx context.Context) error {
	return s.client.post(ctx, "logout", s.token, map[string]string{}, nil)
}

// Started is a job that Salt accepted.
type Started struct {
	// JID is empty if no minion matched the target.
	JID     string   `json:"jid"`
	Minions []string `json:"minions"`
}

// Start starts a command and doesn't wait for its result.
func (s *Session) Start(ctx context.Context, command model.JobCommand) (Started, error) {
	return s.StartAs(ctx, command, "")
}

// statusError is an answer of salt-api, or of a proxy before it, that has no result.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("salt-api answered with status %d", int(e)) }

// NotStarted tells whether an error means that Salt certainly didn't start the command: it refused the
// command, or never got it. After other errors, such as a lost connection, it may have.
func NotStarted(err error) bool {
	if _, refused := errors.AsType[RefusedError](err); refused || errors.Is(err, ErrDenied) {
		return true
	}
	if status, ok := errors.AsType[statusError](err); ok {
		return status < http.StatusInternalServerError
	}
	if _, untrusted := errors.AsType[*tls.CertificateVerificationError](err); untrusted {
		return true
	}
	failure, ok := errors.AsType[*net.OpError](err)
	return ok && failure.Op == "dial"
}

// StartAs is Start with an ID for the job, which Salt only takes for commands on minions. Without an
// ID, Salt chooses it.
func (s *Session) StartAs(ctx context.Context, command model.JobCommand, jid string) (Started, error) {
	command.Async, command.Batch = true, ""
	payload := Payload(command)
	if jid != "" {
		payload["jid"] = jid
	}
	var answers []Started
	if err := s.client.post(ctx, "", s.token, []any{payload}, &answers); err != nil {
		return Started{}, err
	}
	if len(answers) != 1 {
		return Started{}, errors.New("the answer of Salt is not valid")
	}
	return answers[0], nil
}

// Call runs a command and waits for its results, of which a batch has several.
func (s *Session) Call(ctx context.Context, command model.JobCommand) ([]any, error) {
	return s.CallAs(ctx, command, "")
}

// CallAs is Call with an ID for the job, which Salt only takes for salt-ssh here.
func (s *Session) CallAs(ctx context.Context, command model.JobCommand, jid string) ([]any, error) {
	command.Async = false
	payload := Payload(command)
	if jid != "" {
		payload["jid"] = jid
	}
	var answers []any
	err := s.client.post(ctx, "", s.token, []any{payload}, &answers)
	return answers, err
}

func (c *Client) post(ctx context.Context, path, token string, body, result any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request to Salt: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.address, "/")+"/"+path, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("address of salt-api: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if token != "" {
		request.Header.Set("X-Auth-Token", token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		// The address is of no use to users, who can read this.
		if failure, ok := errors.AsType[*url.Error](err); ok {
			err = failure.Err
		}
		return fmt.Errorf("salt-api can't be reached: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return ErrDenied
	case response.StatusCode == http.StatusBadRequest:
		if reason := Refusal(response.Body); reason != "" {
			return RefusedError(reason)
		}
		return statusError(response.StatusCode)
	case response.StatusCode != http.StatusOK:
		return statusError(response.StatusCode)
	case result == nil:
		return nil
	}
	answer := struct {
		Return any `json:"return"`
	}{Return: result}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer); err != nil {
		return fmt.Errorf("the answer of Salt is not valid: %w", err)
	}
	return nil
}

// combined splits the functions of a command that runs several at once, which only minions can do.
// Then the arguments are a list for each function.
func combined(command model.JobCommand) []string {
	if command.Client != "local" || !strings.Contains(command.Fun, ",") {
		return nil
	}
	functions := []string{}
	for name := range strings.SplitSeq(command.Fun, ",") {
		if name = strings.TrimSpace(name); name != "" {
			functions = append(functions, name)
		}
	}
	return functions
}

// Payload writes a command the way salt-api reads it. The Run page does the same in command.ts.
func Payload(command model.JobCommand) map[string]any {
	targeted := command.Client == "local" || command.Client == "ssh"
	batch := ""
	if command.Client == "local" {
		batch = command.Batch
	}
	client := command.Client
	switch {
	case batch != "":
		// local_async accepts a batch but ignores it, and would reach all minions at once.
		client = "local_batch"
	case command.Async && command.Client != "ssh":
		client += "_async"
	}
	payload := map[string]any{"client": client, "fun": command.Fun}
	if batch != "" {
		payload["batch"] = batch
	}
	if targeted {
		payload["tgt"], payload["tgt_type"] = any(command.Tgt), command.TgtType
		if command.TgtType == "list" {
			minions := []any{}
			for id := range strings.SplitSeq(command.Tgt, ",") {
				if id = strings.TrimSpace(id); id != "" {
					minions = append(minions, id)
				}
			}
			payload["tgt"] = minions
		}
		if timeout, err := strconv.Atoi(strings.TrimSpace(command.Timeout)); err == nil {
			payload["timeout"] = timeout
		} else if batch != "" {
			payload["timeout"] = batchTimeout
		}
	}
	if functions := combined(command); len(functions) > 0 {
		payload["fun"] = functions
		// Minions don't answer unless each function has a list, even without arguments.
		payload["arg"] = command.Args
		if len(command.Args) == 0 {
			lists := make([]any, len(functions))
			for i := range lists {
				lists[i] = []any{}
			}
			payload["arg"] = lists
		}
		return payload
	}
	args, kwargs := command.Args, command.Kwargs
	if args == nil {
		args = []any{}
	}
	if kwargs == nil {
		kwargs = map[string]any{}
	}
	// The runner and wheel clients only honor positional arguments when both keys are present.
	if len(args) > 0 || (!targeted && len(kwargs) > 0) {
		payload["arg"] = args
	}
	if len(kwargs) > 0 || (!targeted && len(args) > 0) {
		payload["kwarg"] = kwargs
	}
	return payload
}
