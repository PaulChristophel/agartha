package auth

import (
	"crypto/tls"
	"net/http"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/go-ldap/ldap/v3"
)

type ldapConnection interface {
	Bind(username, password string) error
	Close() error
	Search(searchRequest *ldap.SearchRequest) (*ldap.SearchResult, error)
	StartTLS(config *tls.Config) error
}

var jwtSecret []byte
var sessionCookieSecure bool
var ldapOptions config.LDAPOptions
var casOptions config.CASOptions
var oidcOptions config.OIDCOptions
var singleLogout bool
var enabledMethods = map[string]struct{}{}
var casHTTPClient = &http.Client{Timeout: 10 * time.Second}
var ldapDialURL = func(server string) (ldapConnection, error) {
	return ldap.DialURL(server)
}

func SetOptions(secret []byte, methods []string, ldap config.LDAPOptions, cas config.CASOptions, cookieSecure bool) {
	jwtSecret = secret
	sessionCookieSecure = cookieSecure
	ldapOptions = ldap
	casOptions = cas
	enabledMethods = make(map[string]struct{}, len(methods))
	for _, method := range methods {
		enabledMethods[method] = struct{}{}
	}
}

// SetSSOOptions configures OpenID Connect and what signing out ends.
func SetSSOOptions(options config.OIDCOptions, logout bool) {
	oidcOptions = options
	singleLogout = logout
	oidcClient = &oidcProvider{}
}
