//go:build integration

package auth

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/api/v1/admin"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	storedcredentials "github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/twofactor"
	"github.com/gin-contrib/sessions"
	gormsessions "github.com/gin-contrib/sessions/gorm"
	"github.com/gin-gonic/gin"
	"github.com/go-ldap/ldap/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	factorDatabase = "agartha_migration_test"
	factorSchema   = "two_factor_test"
	factorSecret   = "0123456789abcdef0123456789abcdef"
)

// factorTest is a server with a database of its own and a clock that the test moves.
type factorTest struct {
	*testing.T
	router *gin.Engine
	now    time.Time
	policy string
}

func newFactorTest(t *testing.T) *factorTest {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/"+factorDatabase, parsed.Path, "only a disposable database may be used")
	open := func(address string) *gorm.DB {
		database, err := gorm.Open(postgres.Open(address), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
		require.NoError(t, err)
		t.Cleanup(func() {
			if sqlDB, err := database.DB(); err == nil {
				_ = sqlDB.Close()
			}
		})
		return database
	}
	plain := open(address)
	reset := func() { require.NoError(t, plain.Exec("DROP SCHEMA IF EXISTS "+factorSchema+" CASCADE").Error) }
	reset()
	t.Cleanup(reset)
	require.NoError(t, plain.Exec("CREATE SCHEMA "+factorSchema).Error)
	require.NoError(t, plain.Exec("CREATE EXTENSION IF NOT EXISTS pgcrypto").Error)
	query := parsed.Query()
	query.Set("search_path", factorSchema+",public")
	parsed.RawQuery = query.Encode()
	database := open(parsed.String())
	// With so few connections, a transaction that also uses another one hangs.
	pool, err := database.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(2)
	require.NoError(t, database.AutoMigrate(&model.AuthUser{}, &model.TwoFactor{}, &model.UserSettings{}, &model.Session{}, &model.SessionUserMap{},
		&model.AuditEntry{}, &model.CredentialType{}, &model.Credential{}, &model.Team{}, &model.TeamMember{}, &model.TeamGroup{}, &model.DirectoryGroup{}))

	test := &factorTest{T: t, now: time.Now(), policy: config.TwoFactorOff}
	oldDB, oldBox, oldClock, oldPolicy, oldLimit, oldDial := db.DB, secondFactorBox, secondFactorClock, twoFactorPolicy, signInLimit, ldapDialURL
	t.Cleanup(func() {
		db.DB, secondFactorBox, secondFactorClock, twoFactorPolicy, signInLimit, ldapDialURL = oldDB, oldBox, oldClock, oldPolicy, oldLimit, oldDial
	})
	db.DB, signInLimit = database, nil
	SetTwoFactor(storedcredentials.NewBox(bytes.Repeat([]byte("k"), 32), bytes.Repeat([]byte("d"), 32)))
	secondFactorClock = func() time.Time { return test.now }
	twoFactorPolicy = func() string { return test.policy }
	SetOptions([]byte(factorSecret), []string{"local", "ldap"}, config.LDAPOptions{Filter: "(sAMAccountName=%s)", LDAPDomainDefault: "example.com"}, config.CASOptions{}, false)

	_, err = logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	test.router = gin.New()
	store := gormsessions.NewStore(database, false, []byte(factorSecret))
	store.Options(sessions.Options{Path: "/", MaxAge: 3600, HttpOnly: true})
	test.router.Use(sessions.Sessions(authSessionCookieName, store))
	group := test.router.Group("/auth", audit.Log(database))
	AddRoutes(group, test.router)
	signedIn := []gin.HandlerFunc{middleware.AuthRequired([]byte(factorSecret)), middleware.ActiveUserRequired(database)}
	AddSessionRoutes(group.Group("", signedIn...))
	admin.AddRoutes(test.router.Group("/api/v1", append(signedIn, audit.Log(database))...), database, config.SaltOptions{}, config.SaltDBTables{})
	test.user("alice", nil)
	return test
}

func (t *factorTest) user(name string, change map[string]any) model.AuthUser {
	t.Helper()
	user := model.AuthUser{Username: name, Password: "right", IsActive: true, DateJoined: time.Now()}
	require.NoError(t, user.Create(db.DB))
	if change != nil {
		require.NoError(t, db.DB.Model(&user).Updates(change).Error)
	}
	return user
}

type answer struct {
	*httptest.ResponseRecorder
	Token         string   `json:"token"`
	TwoFactor     string   `json:"two_factor"`
	Secret        string   `json:"secret"`
	RecoveryCodes []string `json:"recovery_codes"`
	cookie        *http.Cookie
}

func (t *factorTest) send(method, path, body string, prove func(*http.Request)) answer {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if prove != nil {
		prove(request)
	}
	result := answer{ResponseRecorder: httptest.NewRecorder()}
	t.router.ServeHTTP(result, request)
	_ = json.Unmarshal(result.Body.Bytes(), &result)
	for _, cookie := range result.Result().Cookies() {
		if cookie.Name == authSessionCookieName && cookie.Path == "/" {
			result.cookie = cookie
		}
	}
	return result
}

func (t *factorTest) post(path, name, password, method, code string) answer {
	body, _ := json.Marshal(credentials{Username: name, Password: password, Method: method, Code: code})
	return t.send(http.MethodPost, path, string(body), nil)
}

func (t *factorTest) signIn(name, code string) answer {
	return t.post("/auth/token", name, "right", "local", code)
}

func (a answer) bearer(r *http.Request)  { r.Header.Set("Authorization", a.Token) }
func (a answer) browser(r *http.Request) { r.AddCookie(a.cookie) }

func (t *factorTest) works(prove func(*http.Request)) bool {
	return t.send(http.MethodGet, "/auth/session", "", prove).Code == http.StatusOK
}

// next moves to the next code and returns it.
func (t *factorTest) next(secret string) string {
	t.now = t.now.Add(30 * time.Second)
	return codeAt(t, secret, t.now)
}

func codeAt(t require.TestingT, secret string, at time.Time) string {
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	require.NoError(t, err)
	return twofactor.Code(raw, twofactor.Step(at))
}

// enable sets up the app of a user and returns its secret.
func (t *factorTest) enable(name string) (string, answer) {
	t.Helper()
	setup := t.post("/auth/two_factor/setup", name, "right", "local", "")
	require.Equal(t, http.StatusOK, setup.Code, setup.Body.String())
	enabled := t.post("/auth/two_factor/enable", name, "right", "local", t.next(setup.Secret))
	require.Equal(t, http.StatusOK, enabled.Code, enabled.Body.String())
	require.Len(t, enabled.RecoveryCodes, 10)
	return setup.Secret, enabled
}

// wrong returns a code that doesn't fit now.
func (t *factorTest) wrong(secret string) string {
	for _, code := range []string{"000000", "111111", "222222", "333333"} {
		fits := false
		for _, off := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
			fits = fits || code == codeAt(t, secret, t.now.Add(off))
		}
		if !fits {
			return code
		}
	}
	panic("unreachable")
}

func (t *factorTest) last() model.AuditEntry {
	var entry model.AuditEntry
	require.NoError(t, db.DB.Order("id DESC").First(&entry).Error)
	return entry
}

func TestNothingChangesWithoutASecondFactor(t *testing.T) {
	test := newFactorTest(t)
	signedIn := test.signIn("alice", "")
	require.Equal(t, http.StatusOK, signedIn.Code)
	require.JSONEq(t, `{"token":"`+signedIn.Token+`"}`, signedIn.Body.String())
	require.True(t, test.works(signedIn.bearer))
	require.True(t, test.works(signedIn.browser))
	require.Equal(t, http.StatusOK, test.signIn("alice", "123456").Code, "a code that nobody asked for")

	// Access tokens of older releases don't say when they began.
	old, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"username": "alice", "user_id": 1, "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(factorSecret))
	require.NoError(t, err)
	legacy := answer{Token: "Bearer " + old}
	require.True(t, test.works(legacy.bearer))
	test.enable("alice")
	require.False(t, test.works(legacy.bearer), "until the second factor changes")
}

func TestPasswordAloneOpensNothing(t *testing.T) {
	test := newFactorTest(t)
	secret, _ := test.enable("alice")
	state := func() (counts [2]int64, hash string, login time.Time) {
		require.NoError(t, db.DB.Model(&model.Session{}).Count(&counts[0]).Error)
		require.NoError(t, db.DB.Model(&model.SessionUserMap{}).Count(&counts[1]).Error)
		require.NoError(t, db.DB.Raw("SELECT token FROM user_settings").Scan(&hash).Error)
		require.NoError(t, db.DB.Raw("SELECT last_login FROM auth_user WHERE username = 'alice'").Scan(&login).Error)
		return counts, hash, login
	}
	counts, hash, login := state()
	for _, code := range []string{"", test.wrong(secret), "abcd-abcd-abcd-abcd", " ", "null", strings.Repeat("9", 5000)} {
		refused := test.signIn("alice", code)
		require.Equal(t, http.StatusUnauthorized, refused.Code)
		require.Equal(t, needsCode, refused.TwoFactor)
		require.Empty(t, refused.Token)
		require.Nil(t, refused.cookie)
	}
	nowCounts, nowHash, nowLogin := state()
	require.Equal(t, counts, nowCounts)
	require.Equal(t, hash, nowHash, "Salt must not accept the sign-in either")
	require.Equal(t, login, nowLogin)

	test.signIn("alice", "")
	require.Equal(t, "auth.password", test.last().Action)
	require.Equal(t, http.StatusUnauthorized, test.last().Status)
	require.Equal(t, "alice", test.last().Username)

	// A wrong password doesn't tell whether there is a second factor.
	refused := test.post("/auth/token", "alice", "wrong", "local", test.next(secret))
	require.Equal(t, http.StatusUnauthorized, refused.Code)
	require.Empty(t, refused.TwoFactor)

	signedIn := test.signIn("alice", codeAt(t, secret, test.now))
	require.Equal(t, http.StatusOK, signedIn.Code, "the wrong password didn't use up the code")
	require.True(t, test.works(signedIn.browser))
}

func TestACodeWorksOnce(t *testing.T) {
	test := newFactorTest(t)
	secret, _ := test.enable("alice")
	require.Equal(t, http.StatusUnauthorized, test.signIn("alice", codeAt(t, secret, test.now)).Code, "it turned the second factor on")

	attempts := func(code string) (successes int) {
		var group sync.WaitGroup
		var mutex sync.Mutex
		for range 8 {
			group.Go(func() {
				if test.signIn("alice", code).Code == http.StatusOK {
					mutex.Lock()
					successes++
					mutex.Unlock()
				}
			})
		}
		group.Wait()
		return successes
	}
	require.Equal(t, 1, attempts(test.next(secret)))
}

func TestRecoveryCodesWorkOnce(t *testing.T) {
	test := newFactorTest(t)
	secret, enabled := test.enable("alice")
	code := strings.ToUpper(strings.ReplaceAll(enabled.RecoveryCodes[3], "-", " "))
	require.Equal(t, http.StatusOK, test.signIn("alice", code).Code)
	require.Contains(t, test.last().Summary, "recovery code")
	require.Equal(t, http.StatusUnauthorized, test.signIn("alice", enabled.RecoveryCodes[3]).Code)

	var stored string
	require.NoError(t, db.DB.Raw("SELECT recovery_codes::text || encode(secret, 'escape') FROM user_two_factor").Scan(&stored).Error)
	require.NotContains(t, stored, strings.ReplaceAll(enabled.RecoveryCodes[4], "-", ""))
	require.NotContains(t, stored, secret)

	used := test.next(secret)
	signedIn := test.signIn("alice", used)
	renewed := test.send(http.MethodPost, "/auth/two_factor/recovery_codes", `{"code":"`+used+`"}`, signedIn.browser)
	require.Equal(t, http.StatusBadRequest, renewed.Code, "the code was used to sign in")
	renewed = test.send(http.MethodPost, "/auth/two_factor/recovery_codes", `{"code":"`+test.next(secret)+`"}`, signedIn.browser)
	require.Equal(t, http.StatusOK, renewed.Code, renewed.Body.String())
	require.Len(t, renewed.RecoveryCodes, 10)
	require.Equal(t, http.StatusUnauthorized, test.signIn("alice", enabled.RecoveryCodes[4]).Code)
	require.Equal(t, http.StatusOK, test.signIn("alice", renewed.RecoveryCodes[4]).Code)
}

func TestGuessingCodes(t *testing.T) {
	test := newFactorTest(t)
	secret, enabled := test.enable("alice")
	for range 5 {
		require.Equal(t, http.StatusUnauthorized, test.signIn("alice", test.wrong(secret)).Code)
	}
	blocked := test.signIn("alice", test.next(secret))
	require.Equal(t, http.StatusTooManyRequests, blocked.Code, "even the right code has to wait")
	require.Equal(t, "30", blocked.Header().Get("Retry-After"))
	require.Equal(t, needsCode, blocked.TwoFactor)

	// Neither signing in with only the password nor setting up again forgets the wrong codes.
	test.signIn("alice", "")
	require.Equal(t, http.StatusConflict, test.post("/auth/two_factor/setup", "alice", "right", "local", "").Code)
	require.Equal(t, http.StatusTooManyRequests, test.signIn("alice", codeAt(t, secret, test.now)).Code)

	test.now = test.now.Add(time.Minute)
	require.Equal(t, http.StatusUnauthorized, test.signIn("alice", test.wrong(secret)).Code)
	test.now = test.now.Add(time.Minute)
	require.Equal(t, http.StatusTooManyRequests, test.signIn("alice", codeAt(t, secret, test.now)).Code, "the wait doubles")
	require.Equal(t, http.StatusOK, test.signIn("alice", enabled.RecoveryCodes[0]).Code, "the owner still gets in")
	require.Equal(t, http.StatusOK, test.signIn("alice", test.next(secret)).Code)
}

func TestSetupProvesPasswordAndApp(t *testing.T) {
	test := newFactorTest(t)
	require.Equal(t, http.StatusUnauthorized, test.post("/auth/two_factor/setup", "alice", "wrong", "local", "").Code)
	require.Equal(t, http.StatusConflict, test.post("/auth/two_factor/enable", "alice", "right", "local", "123456").Code)
	setup := test.post("/auth/two_factor/setup", "alice", "right", "local", "")
	require.Equal(t, http.StatusOK, setup.Code)
	require.Nil(t, setup.cookie)
	require.Equal(t, http.StatusOK, test.signIn("alice", "").Code, "it doesn't count yet")
	code := test.next(setup.Secret)
	require.Equal(t, http.StatusUnauthorized, test.post("/auth/two_factor/enable", "alice", "wrong", "local", code).Code)
	refused := test.post("/auth/two_factor/enable", "alice", "right", "local", test.wrong(setup.Secret))
	require.Equal(t, http.StatusBadRequest, refused.Code)
	require.Empty(t, refused.RecoveryCodes)
	enabled := test.post("/auth/two_factor/enable", "alice", "right", "local", code)
	require.Equal(t, http.StatusOK, enabled.Code)
	require.True(t, test.works(enabled.browser))

	// Someone with the password alone can't replace the app.
	require.Equal(t, http.StatusConflict, test.post("/auth/two_factor/setup", "alice", "right", "local", "").Code)
	require.Equal(t, http.StatusConflict, test.post("/auth/two_factor/enable", "alice", "right", "local", test.next(setup.Secret)).Code)
	require.Equal(t, http.StatusOK, test.signIn("alice", codeAt(t, setup.Secret, test.now)).Code)
}

func TestChangesEndOtherSessions(t *testing.T) {
	test := newFactorTest(t)
	before := test.signIn("alice", "")
	secret, enabled := test.enable("alice")
	require.False(t, test.works(before.bearer))
	require.False(t, test.works(before.browser))
	require.True(t, test.works(enabled.bearer))
	require.True(t, test.works(enabled.browser))

	other := test.signIn("alice", test.next(secret))
	require.Equal(t, http.StatusUnauthorized, test.send(http.MethodPost, "/auth/two_factor/disable", `{"code":"123456"}`, nil).Code)
	require.Equal(t, http.StatusBadRequest, test.send(http.MethodPost, "/auth/two_factor/disable", `{}`, enabled.browser).Code)
	require.Equal(t, http.StatusBadRequest, test.send(http.MethodPost, "/auth/two_factor/disable", `{"code":"`+test.wrong(secret)+`"}`, enabled.browser).Code)
	off := test.send(http.MethodPost, "/auth/two_factor/disable", `{"code":"`+test.next(secret)+`"}`, enabled.browser)
	require.Equal(t, http.StatusOK, off.Code, off.Body.String())
	require.False(t, test.works(other.bearer))
	require.False(t, test.works(enabled.bearer))
	require.True(t, test.works(off.bearer))
	require.Equal(t, http.StatusOK, test.signIn("alice", "").Code)
}

func TestReset(t *testing.T) {
	test := newFactorTest(t)
	// The reset goes by the real clock.
	test.now = time.Now().Add(-time.Minute)
	test.user("root", map[string]any{"is_superuser": true})
	_, enabled := test.enable("alice")
	root := test.signIn("root", "")
	path := "/api/v1/admin/users/1/two_factor"
	require.Equal(t, http.StatusForbidden, test.send(http.MethodDelete, path, "", enabled.bearer).Code)
	saltAccepts := func() (ok bool) {
		require.NoError(t, db.DB.Raw("SELECT token = crypt(?, token) FROM user_settings WHERE user_id = 1", model.SaltPassword(enabled.Token)).Scan(&ok).Error)
		return ok
	}
	require.True(t, saltAccepts())
	require.True(t, test.works(enabled.bearer))
	require.Equal(t, http.StatusNoContent, test.send(http.MethodDelete, path, "", root.bearer).Code)
	entry := test.last()
	require.Equal(t, "two_factor.reset", entry.Action)
	require.Equal(t, "root", entry.Username)
	require.Contains(t, entry.Summary, "alice")
	require.False(t, saltAccepts())
	require.Equal(t, http.StatusConflict, test.send(http.MethodDelete, path, "", root.bearer).Code)
	require.Equal(t, http.StatusNotFound, test.send(http.MethodDelete, "/api/v1/admin/users/99/two_factor", "", root.bearer).Code)
	require.False(t, test.works(enabled.bearer))
	require.False(t, test.works(enabled.browser))
	test.now = time.Now()
	require.Equal(t, http.StatusOK, test.signIn("alice", "").Code)
}

func TestPolicy(t *testing.T) {
	test := newFactorTest(t)
	test.user("root", map[string]any{"is_superuser": true})
	test.user("cloudbolt", map[string]any{"two_factor_exempt": true})
	test.user("sneaky", map[string]any{"two_factor_exempt": true, "is_superuser": true})
	needs := func(name string) string { return test.signIn(name, "").TwoFactor }

	test.policy = config.TwoFactorSuperusers
	require.Empty(t, needs("alice"))
	require.Empty(t, needs("cloudbolt"))
	require.Equal(t, needsSetup, needs("root"))
	require.Equal(t, needsSetup, needs("sneaky"))

	test.policy = config.TwoFactorAll
	refused := test.signIn("alice", "123456")
	require.Equal(t, http.StatusUnauthorized, refused.Code)
	require.Equal(t, needsSetup, refused.TwoFactor)
	require.Nil(t, refused.cookie)
	service := test.signIn("cloudbolt", "")
	require.Equal(t, http.StatusOK, service.Code)
	require.JSONEq(t, `{"token":"`+service.Token+`"}`, service.Body.String())

	// Setting it up at the sign-in opens the session.
	secret, enabled := test.enable("root")
	require.True(t, test.works(enabled.browser))
	require.Equal(t, needsCode, needs("root"))

	// Who needs it can only replace it.
	off := test.send(http.MethodPost, "/auth/two_factor/disable", `{"code":"`+test.next(secret)+`"}`, enabled.browser)
	require.Equal(t, http.StatusNoContent, off.Code)
	require.False(t, test.works(enabled.browser))
	require.Equal(t, needsSetup, needs("root"))

	// The exemption never skips a second factor that is on.
	test.enable("cloudbolt")
	require.Equal(t, needsCode, needs("cloudbolt"))
	test.policy = config.TwoFactorOff
	require.Equal(t, needsCode, needs("cloudbolt"))
}

func TestLostKeyLetsNobodyIn(t *testing.T) {
	test := newFactorTest(t)
	secret, enabled := test.enable("alice")
	for i, box := range []*storedcredentials.Box{nil, storedcredentials.NewBox(bytes.Repeat([]byte("x"), 32), bytes.Repeat([]byte("d"), 32))} {
		SetTwoFactor(box)
		refused := test.signIn("alice", test.next(secret))
		require.GreaterOrEqual(t, refused.Code, 500)
		require.Nil(t, refused.cookie)
		require.Equal(t, needsCode, test.signIn("alice", "").TwoFactor)
		require.Equal(t, http.StatusOK, test.signIn("alice", enabled.RecoveryCodes[i]).Code)
	}
}

func TestChangingTheKey(t *testing.T) {
	test := newFactorTest(t)
	test.user("bob", nil)
	boxWith := func(key, old string) *storedcredentials.Box {
		box := storedcredentials.NewBox(bytes.Repeat([]byte(key), 32), bytes.Repeat([]byte("d"), 32))
		if old != "" {
			box.AcceptOld(bytes.Repeat([]byte(old), 32))
		}
		return box
	}
	alice, enabled := test.enable("alice") // With the key "k".

	both := boxWith("n", "k")
	SetTwoFactor(both)
	used := test.next(alice)
	require.Equal(t, http.StatusOK, test.signIn("alice", used).Code, "the old key still counts")
	bob, _ := test.enable("bob")
	report, err := both.Inspect(t.Context(), db.DB)
	require.NoError(t, err)
	require.False(t, report.OldKeyDone())

	// The new key alone doesn't do yet, and trying it breaks nothing.
	SetTwoFactor(boxWith("n", ""))
	require.GreaterOrEqual(t, test.signIn("alice", test.next(alice)).Code, 500)
	SetTwoFactor(both)

	report, err = both.Reencrypt(t.Context(), db.DB)
	require.NoError(t, err)
	require.Equal(t, storedcredentials.Report{Current: 1, Changed: 1, HasOld: true}, report)
	require.True(t, report.OldKeyDone())
	require.Equal(t, http.StatusUnauthorized, test.signIn("alice", used).Code, "a used code stays used")
	require.Equal(t, http.StatusOK, test.signIn("alice", test.next(alice)).Code)

	SetTwoFactor(boxWith("n", ""))
	require.Equal(t, http.StatusOK, test.signIn("alice", test.next(alice)).Code)
	require.Equal(t, http.StatusOK, test.signIn("bob", test.next(bob)).Code)
	require.Equal(t, http.StatusOK, test.signIn("alice", enabled.RecoveryCodes[0]).Code)
	require.Equal(t, needsCode, test.signIn("alice", "").TwoFactor)
}

func TestLDAPNamesLeadToTheSameSecondFactor(t *testing.T) {
	test := newFactorTest(t)
	ldapDialURL = func(string) (ldapConnection, error) {
		return &fakeLDAPConnection{searchResult: &ldap.SearchResult{Entries: []*ldap.Entry{
			ldap.NewEntry("cn=bob", map[string][]string{"sAMAccountName": {"bob"}}),
		}}}, nil
	}
	require.Equal(t, http.StatusOK, test.post("/auth/token", "bob", "x", "ldap", "").Code)
	setup := test.post("/auth/two_factor/setup", "bob", "x", "ldap", "")
	require.Equal(t, http.StatusOK, test.post("/auth/two_factor/enable", "bob", "x", "ldap", test.next(setup.Secret)).Code)
	for _, name := range []string{"bob", "BOB", " bob ", "bob@example.com", "Bob@other.example.com"} {
		require.Equal(t, needsCode, test.post("/auth/token", name, "x", "ldap", "").TwoFactor, name)
	}
	require.Equal(t, http.StatusOK, test.post("/auth/token", "Bob@example.com", "x", "ldap", test.next(setup.Secret)).Code)
	// Pretending to be a sign-in service needs a ticket.
	require.Equal(t, http.StatusUnauthorized, test.post("/auth/token", "bob", "x", "cas", "").Code)
}

func TestTokensOnly(t *testing.T) {
	test := newFactorTest(t)
	test.now = time.Now().Add(-time.Minute)
	test.user("root", map[string]any{"is_superuser": true})
	service := test.user("cloudbolt", map[string]any{"two_factor_exempt": true})
	root, before := test.signIn("root", ""), test.signIn("cloudbolt", "")
	require.True(t, test.works(before.bearer))
	change := func(body string) answer {
		return test.send(http.MethodPut, "/api/v1/admin/users/"+strconv.FormatUint(uint64(service.ID), 10), body, root.bearer)
	}
	require.Equal(t, http.StatusOK, change(`{"tokens_only":true}`).Code)
	require.Contains(t, test.last().Summary, "can only use API tokens")
	// Open sessions end, and the password no longer opens one.
	require.False(t, test.works(before.bearer))
	require.False(t, test.works(before.browser))
	test.now = time.Now().Add(time.Second)
	refused := test.signIn("cloudbolt", "")
	require.Equal(t, http.StatusForbidden, refused.Code)
	require.Empty(t, refused.Token)
	require.Nil(t, refused.cookie)
	require.Equal(t, http.StatusForbidden, test.post("/auth/two_factor/setup", "cloudbolt", "right", "local", "").Code)
	require.Equal(t, http.StatusOK, change(`{"tokens_only":false}`).Code)
	require.Equal(t, http.StatusOK, test.signIn("cloudbolt", "").Code)
}
