package gitsource

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"golang.org/x/crypto/ssh"
)

const defaultPort = 22

func init() {
	// The files of the account that runs Agartha must not change where a connection goes.
	gitssh.DefaultSSHConfig = nil
}

func sshEndpoint(address string) (*transport.Endpoint, error) {
	invalid := errors.New("the address must start with https:// or ssh://, or look like git@host:path")
	if strings.ContainsFunc(address, func(letter rune) bool { return letter <= ' ' || letter == 0x7f }) {
		return nil, invalid
	}
	endpoint, err := transport.NewEndpoint(address)
	if err != nil || endpoint.Protocol != "ssh" || endpoint.Host == "" {
		return nil, invalid
	}
	if endpoint.Password != "" {
		return nil, errors.New("the address must hold no password")
	}
	if name := strings.Trim(endpoint.Path, "/"); name == "" || strings.HasPrefix(endpoint.Path, "-") {
		return nil, errors.New("the address names no repository")
	}
	return endpoint, nil
}

func (c *Client) openSSH(ctx context.Context, source Repository, found *connection) error {
	endpoint, err := sshEndpoint(source.URL)
	if err != nil {
		return err
	}
	found.host = endpoint.Host
	if endpoint.Port != 0 && endpoint.Port != defaultPort {
		found.host = net.JoinHostPort(endpoint.Host, strconv.Itoa(endpoint.Port))
	}
	if err := c.Hosts.checkHost(found.host); err != nil {
		return err
	}
	switch {
	case source.Token != "":
		return errors.New("an address for SSH needs an SSH private key instead of an access token")
	case source.Key == "":
		return errors.New("an address for SSH needs an SSH private key from the Credentials page")
	}
	signer, err := ssh.ParsePrivateKey([]byte(source.Key))
	if err != nil {
		return errors.New("the SSH key can't be read")
	}
	if endpoint.User == "" {
		endpoint.User = source.Username
	}
	if endpoint.User == "" {
		endpoint.User = gitssh.DefaultUsername
	}
	var refused error
	var shown string
	config := ssh.ClientConfig{Timeout: 20 * time.Second, HostKeyAlgorithms: preferred}
	callback := func(_ string, _ net.Addr, key ssh.PublicKey) error {
		shown = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
		switch {
		case source.HostKey == shown || (source.HostKey == "" && source.NewHost):
			return nil
		case source.HostKey == "":
			refused = fmt.Errorf("the SSH key of %s isn't trusted yet. Look the repository up first", found.host)
		default:
			refused = fmt.Errorf("the SSH key of %s changed to %s. If that is right, choose the repository again", found.host, ssh.FingerprintSHA256(key))
		}
		return refused
	}
	if source.HostKey != "" {
		trusted, _, _, _, err := ssh.ParseAuthorizedKey([]byte(source.HostKey))
		if err != nil {
			return errors.New("the key of the SSH server can't be read")
		}
		config.HostKeyAlgorithms = algorithms(trusted.Type())
	}
	// The library replaces every field of its own configuration with these.
	config.User, config.Auth, config.HostKeyCallback = endpoint.User, []ssh.AuthMethod{ssh.PublicKeys(signer)}, callback
	auth := &gitssh.PublicKeys{User: endpoint.User, Signer: signer, HostKeyCallback: callback}

	type result struct {
		session transport.UploadPackSession
		err     error
	}
	// The library can wait forever for a server that accepts connections but says nothing.
	done := make(chan result, 1)
	go func() {
		session, err := gitssh.NewClient(&config).NewUploadPackSession(endpoint, auth)
		if ctx.Err() != nil && session != nil && err == nil {
			_ = session.Close()
		}
		done <- result{session, err}
	}()
	select {
	case <-ctx.Done():
		return explain(ctx, found.host, source, ctx.Err())
	case opened := <-done:
		switch {
		case opened.err == nil:
			found.session, found.hostKey = opened.session, shown
			return nil
		case refused != nil:
			return refused
		case strings.Contains(opened.err.Error(), "unable to authenticate"):
			return fmt.Errorf("the SSH key was refused by %s for the user %s", found.host, endpoint.User)
		}
		return explain(ctx, found.host, source, opened.err)
	}
}

// preferred starts with the kind of key whose fingerprint servers publish the most.
var preferred = []string{
	ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256,
}

// algorithms makes a server show the kind of key that is trusted, if it has several.
func algorithms(kind string) []string {
	if kind == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{kind}
}

// Fingerprint returns the usual short form of a host key, or an empty text.
func Fingerprint(hostKey string) string {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(hostKey))
	if err != nil {
		return ""
	}
	return key.Type() + " " + ssh.FingerprintSHA256(key)
}

// CheckHostKey returns a host key in its usual form.
func CheckHostKey(address, hostKey string) (string, error) {
	if !IsSSH(address) {
		return "", nil
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(hostKey))
	if err != nil {
		return "", errors.New("the key of the SSH server is missing. Look the repository up first")
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))), nil
}
