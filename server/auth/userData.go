package auth

import (
	"cmp"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"

	"github.com/gin-gonic/gin"
	"github.com/go-ldap/ldap/v3"
	"go.uber.org/zap"
)

type userData struct {
	Username          string
	FirstName         string
	LastName          string
	Email             string
	SamAccountName    string
	UserPrincipalName string
	// Groups are the distinguished names of the LDAP groups, if GroupsKnown is set.
	Groups      []string
	GroupsKnown bool
}

func auth(creds credentials, c *gin.Context) (userData, error) {
	var userData userData
	var err error
	if creds.Method != "local" && creds.Method != "ldap" && creds.Method != "cas" {
		return userData, fmt.Errorf("unsupported authentication method %q", creds.Method)
	}
	if _, enabled := enabledMethods[creds.Method]; !enabled {
		return userData, fmt.Errorf("authentication method %q is not enabled", creds.Method)
	}
	switch creds.Method {
	case "ldap":
		userData, err = authLDAP(creds.Username, creds.Password)
	case "cas":
		userData, err = authCAS(creds.Username, c)
	case "local":
		userData, err = authLocal(creds.Username, creds.Password)
	}

	return userData, err
}

func authLocal(username, password string) (userData, error) {
	var user model.AuthUser
	result := db.DB.Raw(`
		SELECT id, username, first_name, last_name, email, is_active
		FROM auth_user
		WHERE username = ?
		  AND is_active = TRUE
		  AND password = crypt(?, password)
		LIMIT 1
	`, username, password).Scan(&user)
	if result.Error != nil {
		return userData{}, fmt.Errorf("failed to check the local credentials: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return userData{}, fmt.Errorf("invalid local credentials: %w", errWrongPassword)
	}

	return userData{
		Username:          user.Username,
		FirstName:         user.FirstName,
		LastName:          user.LastName,
		Email:             user.Email,
		SamAccountName:    user.Username,
		UserPrincipalName: user.Username,
	}, nil
}

func authCAS(username string, c *gin.Context) (userData, error) {
	var log = logger.GetLogger()
	var userData userData

	ticket := c.Query("ticket")
	if ticket == "" {
		return userData, errors.New("no CAS ticket provided")
	}

	validateURL, err := casURL(casOptions.ValidatePath)
	if err != nil {
		return userData, err
	}
	query := validateURL.Query()
	query.Set("ticket", ticket)
	query.Set("service", casOptions.ServiceURL)
	validateURL.RawQuery = query.Encode()

	resp, err := casHTTPClient.Get(validateURL.String())
	if err != nil {
		return userData, fmt.Errorf("failed to validate CAS ticket: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			// Optionally log the error
			log.Error("failed to close response body", zap.Error(cerr))
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return userData, errors.New("CAS ticket validation failed")
	}

	var serviceResponse CASServiceResponse
	decoder := xml.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if err := decoder.Decode(&serviceResponse); err != nil {
		return userData, fmt.Errorf("failed to parse CAS validation response: %w", err)
	}
	if serviceResponse.AuthenticationSuccess == nil {
		return userData, errors.New("CAS ticket was not authenticated")
	}
	assertedUsername := strings.TrimSpace(serviceResponse.AuthenticationSuccess.User)
	if assertedUsername == "" {
		return userData, errors.New("CAS response did not include an authenticated user")
	}
	if username != "" && !strings.EqualFold(username, assertedUsername) {
		log.Warn("CAS asserted a different username than the login request", zap.String("requested_username", username), zap.String("asserted_username", assertedUsername))
	}

	userData.Username = assertedUsername
	userData.SamAccountName = assertedUsername
	userData.UserPrincipalName = assertedUsername
	// Only some servers send these, and only at /p3/serviceValidate.
	attributes := serviceResponse.AuthenticationSuccess.Attributes
	userData.FirstName = strings.TrimSpace(attributes.GivenName)
	userData.LastName = strings.TrimSpace(attributes.Surname)
	userData.Email = strings.TrimSpace(cmp.Or(attributes.Mail, attributes.Email))

	return userData, nil
}

func authLDAP(username, password string) (userData, error) {
	var log = logger.GetLogger()
	var userData userData
	accountName, userPrincipalName, err := normalizeLDAPUsername(username, ldapOptions.LDAPDomainDefault)
	if err != nil {
		return userData, err
	}
	if password == "" {
		return userData, errors.New("LDAP password is empty")
	}
	userData.SamAccountName = accountName
	userData.UserPrincipalName = userPrincipalName

	l, err := connectLDAP()
	if err != nil {
		return userData, err
	}
	defer closeLDAP(l)

	// First bind with the user credentials to authenticate
	log.Debug("binding to ldap server", zap.String("server", ldapOptions.Server), zap.String("user", userData.UserPrincipalName))
	err = l.Bind(userData.UserPrincipalName, password)
	if ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) {
		return userData, fmt.Errorf("failed to bind: %w: %w", errWrongPassword, err)
	}
	if err != nil {
		return userData, fmt.Errorf("failed to bind: %w", err)
	}

	entries, err := searchLDAP(l, userData.SamAccountName)
	if err != nil {
		return userData, err
	}
	if len(entries) != 1 {
		return userData, fmt.Errorf("user does not exist or too many entries returned")
	}

	entry := entries[0]
	authenticatedUsername := strings.TrimSpace(entry.GetAttributeValue("sAMAccountName"))
	if authenticatedUsername == "" {
		return userData, errors.New("LDAP entry did not include sAMAccountName")
	}
	userData.Username = authenticatedUsername
	userData.SamAccountName = authenticatedUsername
	userData.FirstName = entry.GetAttributeValue("givenName")
	userData.LastName = entry.GetAttributeValue("sn")
	userData.Email = entry.GetAttributeValue("mail")
	userData.Groups, userData.GroupsKnown = entry.GetAttributeValues("memberOf"), true
	return userData, nil
}

func connectLDAP() (ldapConnection, error) {
	l, err := ldapDialURL(ldapOptions.Server)
	if err != nil {
		return nil, fmt.Errorf("failed to connect: %w", err)
	}
	if ldapOptions.StartTLS {
		tlsConfig := &tls.Config{
			MinVersion: tls.VersionTLS12,
		}
		if ldapURL, parseErr := url.Parse(ldapOptions.Server); parseErr == nil {
			if ldapURL.Scheme == "ldaps" {
				closeLDAP(l)
				return nil, errors.New("ldap start_tls requires an ldap:// server URL, not ldaps://")
			}
			tlsConfig.ServerName = ldapURL.Hostname()
		}

		if err := l.StartTLS(tlsConfig); err != nil {
			closeLDAP(l)
			return nil, fmt.Errorf("failed to start TLS: %w", err)
		}
	}
	return l, nil
}

func closeLDAP(l ldapConnection) {
	if err := l.Close(); err != nil {
		logger.GetLogger().Error("failed to close ldap connection", zap.Error(err))
	}
}

// searchLDAP looks up a user with the service account, which has permissions to search.
func searchLDAP(l ldapConnection, username string) ([]*ldap.Entry, error) {
	if err := l.Bind(ldapOptions.User, ldapOptions.Password); err != nil {
		return nil, fmt.Errorf("failed to bind as service user: %w", err)
	}
	// Authorization: check that the user satisfies the LDAP filter
	filter := fmt.Sprintf(ldapOptions.Filter, ldap.EscapeFilter(username))
	searchRequest := ldap.NewSearchRequest(
		ldapOptions.BaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
		filter,
		[]string{"dn", "sAMAccountName", "givenName", "sn", "mail", "memberOf"},
		nil,
	)
	sr, err := l.Search(searchRequest)
	if err != nil {
		return nil, fmt.Errorf("failed to execute search: %w", err)
	}
	return sr.Entries, nil
}

// ldapGroups looks up the groups of a user whom a sign-in service sent. A user who isn't in the
// directory has none.
func ldapGroups(username string) ([]string, error) {
	l, err := connectLDAP()
	if err != nil {
		return nil, err
	}
	defer closeLDAP(l)
	entries, err := searchLDAP(l, username)
	switch {
	case err != nil:
		return nil, err
	case len(entries) == 0:
		return nil, nil
	case len(entries) > 1:
		return nil, errors.New("too many entries returned")
	case !strings.EqualFold(entries[0].GetAttributeValue("sAMAccountName"), username):
		return nil, errors.New("the directory returned someone else")
	}
	return entries[0].GetAttributeValues("memberOf"), nil
}

func normalizeLDAPUsername(username, defaultDomain string) (string, string, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return "", "", errors.New("LDAP username is empty")
	}
	if strings.Count(username, "@") > 1 {
		return "", "", errors.New("LDAP username contains multiple @ separators")
	}

	accountName, domain, hasDomain := strings.Cut(username, "@")
	accountName = strings.TrimSpace(accountName)
	if accountName == "" {
		return "", "", errors.New("LDAP account name is empty")
	}
	if hasDomain {
		domain = strings.TrimSpace(domain)
		if domain == "" {
			return "", "", errors.New("LDAP username domain is empty")
		}
		return accountName, accountName + "@" + domain, nil
	}

	defaultDomain = strings.TrimSpace(defaultDomain)
	if defaultDomain == "" {
		return "", "", errors.New("LDAP default domain is empty")
	}
	return accountName, accountName + "@" + defaultDomain, nil
}
