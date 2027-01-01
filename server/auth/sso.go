package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

const (
	ssoCookieName = "agarthaSSO"
	ssoLifetime   = 10 * time.Minute
	maxUsername   = 150
)

// The sign-in page explains these.
const (
	ssoExpired     = "expired"
	ssoDenied      = "denied"
	ssoUnavailable = "unavailable"
	ssoInactive    = "inactive"
	ssoLocal       = "local_account"
	ssoTokensOnly  = "tokens_only"
	ssoFailed      = "failed"
)

var errSSOUnavailable = errors.New("the sign-in service could not be reached")

// ssoAttempt ties the answer of a sign-in service to the browser that asked for it.
type ssoAttempt struct {
	Method   string `json:"method"`
	State    string `json:"state,omitempty"`
	Nonce    string `json:"nonce,omitempty"`
	Verifier string `json:"verifier,omitempty"`
	jwt.RegisteredClaims
}

// addSSORoutes registers the enabled sign-in services.
func addSSORoutes(root gin.IRoutes) {
	if _, enabled := enabledMethods["cas"]; enabled {
		root.GET("/auth/cas/login", startCAS)
		root.GET(config.CASCallbackPath, finishCAS)
	}
	if _, enabled := enabledMethods["oidc"]; enabled {
		root.GET("/auth/oidc/login", startOIDC)
		root.GET(config.OIDCCallbackPath, finishOIDC)
	}
}

// startCAS sends the browser to the CAS sign-in page.
//
//	@Summary		Starts signing in with CAS.
//	@Description	Redirects the browser to CAS, which sends it back to /cas.
//	@Tags			Auth
//	@Success		302
//	@router			/auth/cas/login [get]
func startCAS(c *gin.Context) {
	target, err := casURL(casOptions.LoginPath)
	if err != nil {
		failSSO(c, http.StatusInternalServerError, ssoFailed, err)
		return
	}
	query := target.Query()
	query.Set("service", casOptions.ServiceURL)
	target.RawQuery = query.Encode()
	startSSO(c, ssoAttempt{Method: "cas"}, target.String())
}

func finishCAS(c *gin.Context) {
	if _, ok := takeAttempt(c, "cas"); !ok {
		return
	}
	user, err := authCAS("", c)
	finishSSO(c, "cas", user, err)
}

// startOIDC sends the browser to the OpenID Connect provider.
//
//	@Summary		Starts signing in with OpenID Connect.
//	@Description	Redirects the browser to the provider, which sends it back to /auth/oidc/callback.
//	@Tags			Auth
//	@Success		302
//	@router			/auth/oidc/login [get]
func startOIDC(c *gin.Context) {
	provider, err := oidcClient.get()
	if err != nil {
		failSSO(c, http.StatusBadGateway, ssoUnavailable, err)
		return
	}
	attempt := ssoAttempt{
		Method:   "oidc",
		State:    rand.Text(),
		Nonce:    rand.Text(),
		Verifier: oauth2.GenerateVerifier(),
	}
	startSSO(c, attempt, oauthConfig(provider).AuthCodeURL(
		attempt.State, oidc.Nonce(attempt.Nonce), oauth2.S256ChallengeOption(attempt.Verifier)))
}

func finishOIDC(c *gin.Context) {
	attempt, ok := takeAttempt(c, "oidc")
	if !ok {
		return
	}
	user, err := authOIDC(c, attempt)
	finishSSO(c, "oidc", user, err)
}

func startSSO(c *gin.Context, attempt ssoAttempt, target string) {
	// Another site must not start a sign-in that it could then finish with its own account.
	if c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	attempt.ExpiresAt = jwt.NewNumericDate(time.Now().Add(ssoLifetime))
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, attempt).SignedString(ssoKey())
	if err != nil {
		failSSO(c, http.StatusInternalServerError, ssoFailed, err)
		return
	}
	setSSOCookie(c, signed, int(ssoLifetime.Seconds()))
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, target)
}

// takeAttempt returns the sign-in that this browser started. Each one counts once.
func takeAttempt(c *gin.Context, method string) (ssoAttempt, bool) {
	c.Header("Cache-Control", "no-store")
	var attempt ssoAttempt
	signed, err := c.Cookie(ssoCookieName)
	if err == nil {
		_, err = jwt.ParseWithClaims(signed, &attempt, func(*jwt.Token) (any, error) { return ssoKey(), nil },
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	}
	setSSOCookie(c, "", -1)
	if err != nil || attempt.Method != method {
		// Nobody tried to sign in.
		audit.From(c).Skip()
		redirectToLogin(c, "sso_error", ssoExpired)
		return attempt, false
	}
	audit.From(c).SetSignIn("", method)
	return attempt, true
}

func finishSSO(c *gin.Context, method string, user userData, err error) {
	if err == nil {
		err = checkUsername(user.Username)
	}
	if err != nil {
		code := ssoFailed
		status := http.StatusUnauthorized
		if _, unreachable := errors.AsType[*url.Error](err); unreachable || errors.Is(err, errSSOUnavailable) {
			code, status = ssoUnavailable, http.StatusBadGateway
		} else if _, ok := errors.AsType[*oidcDenied](err); ok {
			code = ssoDenied
		}
		failSSO(c, status, code, err)
		return
	}
	audit.From(c).SetSignIn(user.Username, method)
	if _, failure := signIn(c, user, method); failure != nil {
		failSSO(c, failure.status, failure.code, failure)
		return
	}
	// The sign-in page still has to get a Salt token.
	redirectToLogin(c, "sso", "done")
}

func failSSO(c *gin.Context, status int, code string, err error) {
	reason := failureReason(err)
	logger.GetLogger().Error("Single sign-on failed", zap.String("reason", reason))
	// The browser gets a redirect, so the log needs the status.
	audit.From(c).FailWith(status, reason)
	redirectToLogin(c, "sso_error", code)
}

func redirectToLogin(c *gin.Context, name, value string) {
	c.Redirect(http.StatusFound, "/login?"+url.Values{name: {value}}.Encode())
}

// ssoKey differs from the key of access tokens, so that neither can stand in for the other.
func ssoKey() []byte {
	mac := hmac.New(sha256.New, jwtSecret)
	mac.Write([]byte("agartha single sign-on"))
	return mac.Sum(nil)
}

func setSSOCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     ssoCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   sessionCookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func checkUsername(username string) error {
	if username == "" || utf8.RuneCountInString(username) > maxUsername ||
		!utf8.ValidString(username) || strings.ContainsFunc(username, unicode.IsControl) {
		return errors.New("the sign-in service sent a username that is empty, too long or not valid")
	}
	return nil
}

func casURL(path string) (*url.URL, error) {
	server, err := url.Parse(casOptions.Server)
	if err != nil {
		return nil, fmt.Errorf("invalid CAS server URL: %w", err)
	}
	return server.JoinPath(path), nil
}

type oidcDenied struct{ reason string }

func (e *oidcDenied) Error() string { return "the sign-in service refused: " + e.reason }

// oidcProvider loads the provider's settings when they are first needed, so that Agartha starts
// while the provider is down.
type oidcProvider struct {
	mutex    sync.Mutex
	provider *oidc.Provider
}

var (
	oidcClient     = &oidcProvider{}
	oidcHTTPClient = &http.Client{Timeout: 10 * time.Second}
)

func (p *oidcProvider) get() (*oidc.Provider, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.provider != nil {
		return p.provider, nil
	}
	// The provider keeps using this context to fetch new signing keys.
	provider, err := oidc.NewProvider(oidc.ClientContext(context.Background(), oidcHTTPClient), oidcOptions.Issuer)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errSSOUnavailable, err)
	}
	p.provider = provider
	return provider, nil
}

func oauthConfig(provider *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     oidcOptions.ClientID,
		ClientSecret: oidcOptions.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  oidcOptions.RedirectURL,
		Scopes:       oidcOptions.Scopes,
	}
}

func authOIDC(c *gin.Context, attempt ssoAttempt) (userData, error) {
	if state := c.Query("state"); attempt.State == "" || subtle.ConstantTimeCompare([]byte(state), []byte(attempt.State)) != 1 {
		return userData{}, errors.New("the answer belongs to another sign-in")
	}
	if code := c.Query("error"); code != "" {
		return userData{}, &oidcDenied{strings.TrimSpace(code + " " + c.Query("error_description"))}
	}
	provider, err := oidcClient.get()
	if err != nil {
		return userData{}, err
	}
	ctx := oidc.ClientContext(c.Request.Context(), oidcHTTPClient)
	token, err := oauthConfig(provider).Exchange(ctx, c.Query("code"), oauth2.VerifierOption(attempt.Verifier))
	if err != nil {
		if refused, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
			// The full error repeats the provider's whole answer.
			return userData{}, fmt.Errorf("the sign-in service refused the code: HTTP %d %s", refused.Response.StatusCode, refused.ErrorCode)
		}
		return userData{}, fmt.Errorf("exchange the code: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return userData{}, errors.New("the sign-in service sent no ID token")
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: oidcOptions.ClientID}).Verify(ctx, raw)
	if err != nil {
		return userData{}, fmt.Errorf("the ID token is not valid: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(attempt.Nonce)) != 1 {
		return userData{}, errors.New("the ID token belongs to another sign-in")
	}
	claims := map[string]any{}
	if err := idToken.Claims(&claims); err != nil {
		return userData{}, fmt.Errorf("read the ID token: %w", err)
	}
	if text(claims, oidcOptions.UsernameClaim) == "" && provider.UserInfoEndpoint() != "" {
		// Some providers keep the ID token short.
		info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
		if err != nil {
			return userData{}, fmt.Errorf("read the user's details: %w", err)
		}
		if info.Subject != idToken.Subject {
			return userData{}, errors.New("the user's details belong to someone else")
		}
		if err := info.Claims(&claims); err != nil {
			return userData{}, fmt.Errorf("read the user's details: %w", err)
		}
	}
	return oidcUser(claims)
}

func oidcUser(claims map[string]any) (userData, error) {
	username := text(claims, oidcOptions.UsernameClaim)
	if username == "" {
		return userData{}, fmt.Errorf("the sign-in service sent no %q claim", oidcOptions.UsernameClaim)
	}
	if oidcOptions.UsernameClaim == "email" {
		if verified, known := claims["email_verified"]; known && verified != true && verified != "true" {
			return userData{}, errors.New("the email address is not verified")
		}
	}
	if domain := strings.TrimPrefix(oidcOptions.UsernameDomain, "@"); domain != "" {
		name, actual, found := strings.Cut(username, "@")
		if !found || name == "" || !strings.EqualFold(actual, domain) {
			return userData{}, fmt.Errorf("the username %q is not in the domain %q", username, domain)
		}
		username = name
	}
	return userData{
		Username:          username,
		SamAccountName:    username,
		UserPrincipalName: username,
		FirstName:         text(claims, "given_name"),
		LastName:          text(claims, "family_name"),
		Email:             text(claims, "email"),
	}, nil
}

func text(claims map[string]any, name string) string {
	value, _ := claims[name].(string)
	return strings.TrimSpace(value)
}

// singleLogoutURL is where the browser must go to also end the session of the sign-in service.
func singleLogoutURL(method string) string {
	if !singleLogout {
		return ""
	}
	switch method {
	case "cas":
		if target, err := casURL(casOptions.LogoutPath); err == nil {
			return target.String()
		}
	case "oidc":
		provider, err := oidcClient.get()
		if err != nil {
			return ""
		}
		var metadata struct {
			EndSession string `json:"end_session_endpoint"`
		}
		if provider.Claims(&metadata) != nil || metadata.EndSession == "" {
			return ""
		}
		target, err := url.Parse(metadata.EndSession)
		if err != nil || (target.Scheme != "https" && target.Scheme != "http") {
			return ""
		}
		query := target.Query()
		query.Set("client_id", oidcOptions.ClientID)
		if back, err := url.Parse(oidcOptions.RedirectURL); err == nil {
			query.Set("post_logout_redirect_uri", back.Scheme+"://"+back.Host+"/login")
		}
		target.RawQuery = query.Encode()
		return target.String()
	}
	return ""
}
