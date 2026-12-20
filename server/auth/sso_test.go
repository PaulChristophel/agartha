package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// fakeProvider is an OpenID Connect provider that signs whatever claims a test sets.
type fakeProvider struct {
	*httptest.Server
	key      *rsa.PrivateKey
	claims   jwt.MapClaims
	userInfo map[string]any
	form     url.Values
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	provider := &fakeProvider{key: key}
	answer := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{
			"issuer":                                provider.URL,
			"authorization_endpoint":                provider.URL + "/authorize",
			"token_endpoint":                        provider.URL + "/token",
			"jwks_uri":                              provider.URL + "/keys",
			"userinfo_endpoint":                     provider.URL + "/userinfo",
			"end_session_endpoint":                  provider.URL + "/logout",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"keys": []any{map[string]string{
			"kty": "RSA", "kid": "1", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		provider.form = r.PostForm
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, provider.claims)
		token.Header["kid"] = "1"
		signed, _ := token.SignedString(key)
		answer(w, map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": signed})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) { answer(w, provider.userInfo) })
	provider.Server = httptest.NewServer(mux)
	t.Cleanup(provider.Close)
	return provider
}

func ssoRouter(t *testing.T, oidcOptions config.OIDCOptions, logout bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	SetOptions([]byte("secret"), []string{"cas", "oidc"}, config.LDAPOptions{}, config.CASOptions{
		Server:       "https://cas.example.test/cas",
		ServiceURL:   "https://agartha.example.test/cas",
		LoginPath:    "/login",
		LogoutPath:   "/logout",
		ValidatePath: "/serviceValidate",
	}, true)
	SetSSOOptions(oidcOptions, logout)
	router := gin.New()
	router.Use(sessions.Sessions("agarthaAuthSession", cookie.NewStore([]byte("01234567890123456789012345678901"))))
	addSSORoutes(router)
	return router
}

func get(router http.Handler, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func ssoCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == ssoCookieName {
			return cookie
		}
	}
	t.Fatal("no single sign-on cookie")
	return nil
}

func location(t *testing.T, response *httptest.ResponseRecorder) *url.URL {
	t.Helper()
	require.Equal(t, http.StatusFound, response.Code, response.Body.String())
	target, err := response.Result().Location()
	require.NoError(t, err)
	return target
}

func TestCASSignInNeedsItsOwnBrowser(t *testing.T) {
	router := ssoRouter(t, config.OIDCOptions{}, false)

	started := get(router, "/auth/cas/login")
	require.Equal(t, "https://cas.example.test/cas/login?service=https%3A%2F%2Fagartha.example.test%2Fcas", location(t, started).String())
	cookie := ssoCookie(t, started)
	require.True(t, cookie.HttpOnly)
	require.True(t, cookie.Secure)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)

	// Without the cookie, the ticket may come from someone else and must not even be checked.
	original := casHTTPClient
	t.Cleanup(func() { casHTTPClient = original })
	casHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("the ticket was checked")
		return nil, http.ErrAbortHandler
	})}
	require.Equal(t, "/login?sso_error=expired", location(t, get(router, "/cas?ticket=ST-1")).String())
	cookie.Value += "x"
	require.Equal(t, "/login?sso_error=expired", location(t, get(router, "/cas?ticket=ST-1", cookie)).String())
	// An access token is signed with the same secret, but is not a sign-in.
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"method": "cas", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwtSecret)
	require.NoError(t, err)
	cookie.Value = token
	require.Equal(t, "/login?sso_error=expired", location(t, get(router, "/cas?ticket=ST-1", cookie)).String())

	request := httptest.NewRequest(http.MethodGet, "/auth/cas/login", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, "/login", location(t, response).String())
	require.Empty(t, response.Result().Cookies())
}

func TestCASSignInLeavesLocalAccountsAlone(t *testing.T) {
	router := ssoRouter(t, config.OIDCOptions{}, false)
	original, originalDB := casHTTPClient, db.DB
	t.Cleanup(func() { casHTTPClient, db.DB = original, originalDB })
	casHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		_, _ = recorder.WriteString(`<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas"><cas:authenticationSuccess>
			<cas:user>admin</cas:user></cas:authenticationSuccess></cas:serviceResponse>`)
		return recorder.Result(), nil
	})}
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db.DB, err = gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "username", "password", "is_active", "is_superuser"}).AddRow(1, "admin", "$2a$08$x", true, true))

	finished := get(router, "/cas?ticket=ST-1", ssoCookie(t, get(router, "/auth/cas/login")))
	require.Equal(t, "/login?sso_error=local_account", location(t, finished).String())
	for _, cookie := range finished.Result().Cookies() {
		require.NotEqual(t, "agarthaAuthSession", cookie.Name)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCASAttributes(t *testing.T) {
	ssoRouter(t, config.OIDCOptions{}, false)
	original := casHTTPClient
	t.Cleanup(func() { casHTTPClient = original })
	casHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		_, _ = recorder.WriteString(`<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas"><cas:authenticationSuccess>
			<cas:user>alice</cas:user><cas:attributes><cas:givenName>Alice</cas:givenName><cas:sn>Example</cas:sn>
			<cas:mail>alice@example.test</cas:mail></cas:attributes></cas:authenticationSuccess></cas:serviceResponse>`)
		return recorder.Result(), nil
	})}
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodGet, "/cas?ticket=ST-1", nil)
	user, err := authCAS("", context)
	require.NoError(t, err)
	require.Equal(t, []string{"Alice", "Example", "alice@example.test"}, []string{user.FirstName, user.LastName, user.Email})
}

func TestAuthOIDC(t *testing.T) {
	provider := newFakeProvider(t)
	attempt := ssoAttempt{Method: "oidc", State: "state", Nonce: "nonce", Verifier: "verifier-verifier-verifier-verifier-verifier"}
	for _, test := range []struct {
		name, query, claim, domain string
		change, userInfo           map[string]any
		want, wantError            string
	}{
		{name: "signs in", want: "alice"},
		{name: "another state", query: "state=x&code=c", wantError: "another sign-in"},
		{name: "refused", query: "state=state&error=access_denied", wantError: "access_denied"},
		{name: "another nonce", change: map[string]any{"nonce": "x"}, wantError: "another sign-in"},
		{name: "another client", change: map[string]any{"aud": "x"}, wantError: "not valid"},
		{name: "another issuer", change: map[string]any{"iss": "https://x.example.test"}, wantError: "not valid"},
		{name: "expired", change: map[string]any{"exp": time.Now().Add(-time.Hour).Unix()}, wantError: "not valid"},
		{name: "user info", change: map[string]any{"preferred_username": nil}, userInfo: map[string]any{"sub": "1", "preferred_username": "alice"}, want: "alice"},
		{name: "user info of someone else", change: map[string]any{"preferred_username": nil}, userInfo: map[string]any{"sub": "2", "preferred_username": "bob"}, wantError: "someone else"},
		{name: "no username", change: map[string]any{"preferred_username": nil}, userInfo: map[string]any{"sub": "1"}, wantError: "preferred_username"},
		{name: "domain", domain: "example.test", change: map[string]any{"preferred_username": "alice@Example.test"}, want: "alice"},
		{name: "another domain", domain: "example.test", change: map[string]any{"preferred_username": "alice@x.test"}, wantError: "not in the domain"},
		{name: "two domains", domain: "example.test", change: map[string]any{"preferred_username": "alice@x.test@example.test"}, wantError: "not in the domain"},
		{name: "no domain", domain: "example.test", wantError: "not in the domain"},
		{name: "unverified email", claim: "email", change: map[string]any{"email_verified": false}, wantError: "not verified"},
	} {
		t.Run(test.name, func(t *testing.T) {
			claim := "preferred_username"
			if test.claim != "" {
				claim = test.claim
			}
			ssoRouter(t, config.OIDCOptions{
				Issuer: provider.URL, ClientID: "agartha", ClientSecret: "client-secret",
				RedirectURL: "https://agartha.example.test/auth/oidc/callback",
				Scopes:      []string{"openid"}, UsernameClaim: claim, UsernameDomain: test.domain,
			}, false)
			provider.claims = jwt.MapClaims{
				"iss": provider.URL, "aud": "agartha", "sub": "1", "nonce": "nonce",
				"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
				"preferred_username": "alice", "email": "alice@example.test",
			}
			maps.Copy(provider.claims, test.change)
			provider.userInfo = test.userInfo
			query := test.query
			if query == "" {
				query = "state=state&code=c"
			}
			context, _ := gin.CreateTestContext(httptest.NewRecorder())
			context.Request = httptest.NewRequest(http.MethodGet, "/auth/oidc/callback?"+query, nil)
			user, err := authOIDC(context, attempt)
			if test.wantError != "" {
				require.ErrorContains(t, err, test.wantError)
				require.Empty(t, user.Username)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, user.Username)
			require.Equal(t, attempt.Verifier, provider.form.Get("code_verifier"))
		})
	}
}

func TestOIDCStartAndLogout(t *testing.T) {
	provider := newFakeProvider(t)
	options := config.OIDCOptions{
		Issuer: provider.URL, ClientID: "agartha", Scopes: []string{"openid", "profile"},
		RedirectURL: "https://agartha.example.test/auth/oidc/callback",
	}
	router := ssoRouter(t, options, true)
	started := get(router, "/auth/oidc/login")
	target := location(t, started)
	require.True(t, strings.HasPrefix(target.String(), provider.URL+"/authorize?"))
	for name, want := range map[string]string{
		"client_id": "agartha", "redirect_uri": options.RedirectURL, "response_type": "code",
		"scope": "openid profile", "code_challenge_method": "S256",
	} {
		require.Equal(t, want, target.Query().Get(name))
	}
	require.NotEmpty(t, target.Query().Get("state"))
	require.NotEmpty(t, target.Query().Get("nonce"))
	// The answer to a CAS sign-in can't finish this one.
	require.Equal(t, "/login?sso_error=expired", location(t, get(router, "/cas?ticket=x", ssoCookie(t, started))).String())

	require.Equal(t, "https://cas.example.test/cas/logout", singleLogoutURL("cas"))
	require.Equal(t, provider.URL+"/logout?client_id=agartha&post_logout_redirect_uri=https%3A%2F%2Fagartha.example.test%2Flogin", singleLogoutURL("oidc"))
	require.Empty(t, singleLogoutURL("ldap"))
	SetSSOOptions(options, false)
	require.Empty(t, singleLogoutURL("cas"))

	provider.Close()
	SetSSOOptions(options, false)
	require.Equal(t, "/login?sso_error=unavailable", location(t, get(router, "/auth/oidc/login")).String())
}
