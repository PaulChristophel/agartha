package auth

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-gonic/gin"
	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/require"
)

func TestLimitOfFailedSignIns(t *testing.T) {
	now := time.Now()
	start := func(most int, addresses bool) *limiter {
		l := newLimiter(most, addresses)
		l.now = func() time.Time { return now }
		return l
	}
	try := func(l *limiter, name, method, address string, result error) time.Duration {
		attempt, wait := l.begin(name, method, address)
		if wait == 0 {
			attempt.end(result)
		}
		return wait
	}
	fail := func(l *limiter, times int, name, address string) {
		t.Helper()
		for range times {
			require.Zero(t, try(l, name, "ldap", address, fmt.Errorf("bind: %w", errWrongPassword)))
		}
	}

	t.Run("changed while running", func(t *testing.T) {
		l := start(2, false)
		fail(l, 2, "carol", "1")
		require.NotZero(t, try(l, "carol", "ldap", "1", nil))
		l.setMost(4)
		require.Zero(t, try(l, "carol", "ldap", "1", nil), "the earlier failures count against the new limit")
		l.setMost(0)
		require.Zero(t, try(l, "carol", "ldap", "1", fmt.Errorf("bind: %w", errWrongPassword)), "0 turns the limit off")
	})

	t.Run("one name", func(t *testing.T) {
		l := start(3, false)
		fail(l, 3, "alice", "1")
		require.Equal(t, time.Minute, try(l, "alice", "ldap", "1", nil))
		for _, same := range []string{"ALICE", " alice ", "alice@example.com"} {
			require.NotZero(t, try(l, same, "ldap", "2", nil), same)
		}
		require.Zero(t, try(l, "alice", "local", "1", nil))
		require.Zero(t, try(l, "bob", "ldap", "1", nil))
		now = now.Add(61 * time.Second)
		fail(l, 1, "alice", "1")
		require.NotZero(t, try(l, "alice", "ldap", "1", nil))
	})
	t.Run("a success or an outage", func(t *testing.T) {
		l := start(3, false)
		for range 20 {
			require.Zero(t, try(l, "alice", "ldap", "1", errors.New("directory is down")))
		}
		fail(l, 2, "alice", "1")
		require.Zero(t, try(l, "alice", "ldap", "1", nil))
		require.Empty(t, l.seen)
		fail(l, 3, "alice", "1")
	})
	t.Run("many at once", func(t *testing.T) {
		l := start(3, false)
		for range 3 {
			_, wait := l.begin("alice", "local", "1")
			require.Zero(t, wait)
		}
		_, wait := l.begin("alice", "local", "1")
		require.NotZero(t, wait)
	})
	t.Run("known addresses", func(t *testing.T) {
		l := start(3, true)
		fail(l, 3, "alice", "attacker")
		require.NotZero(t, try(l, "alice", "ldap", "attacker", nil))
		require.Zero(t, try(l, "alice", "ldap", "home", nil), "alice must still get in")
		for i := range 26 {
			fail(l, 1, fmt.Sprint("user", i), "attacker")
		}
		require.Zero(t, try(l, "user99", "ldap", "attacker", errors.New("down")))
		fail(l, 1, "user98", "attacker")
		require.NotZero(t, try(l, "user99", "ldap", "attacker", nil), "one password for many names")
		for i := range 15 {
			fail(l, 1, "carol", fmt.Sprint("address", i))
		}
		fail(l, 3, "carol", "address15")
		require.NotZero(t, try(l, "carol", "ldap", "address16", nil), "one name from many addresses")
	})
	t.Run("off, and services", func(t *testing.T) {
		fail(start(0, true), 100, "alice", "1")
		l := start(1, true)
		for range 10 {
			require.Zero(t, try(l, "alice", "cas", "1", errWrongPassword))
		}
	})
	t.Run("memory", func(t *testing.T) {
		l := start(3, false)
		for i := range maxRemembered + 10 {
			fail(l, 1, fmt.Sprint(i), "1")
		}
		require.LessOrEqual(t, len(l.seen), maxRemembered)
	})
}

type refusingLDAP struct {
	ldapConnection
	code  uint16
	binds *int
}

func (r refusingLDAP) Bind(string, string) error {
	*r.binds++
	return ldap.NewError(r.code, errors.New("refused"))
}
func (refusingLDAP) Close() error { return nil }

func TestTooManyFailuresAreAnsweredWithoutAskingTheDirectory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)
	options, dial, methods, limit := ldapOptions, ldapDialURL, enabledMethods, signInLimit
	t.Cleanup(func() { ldapOptions, ldapDialURL, enabledMethods, signInLimit = options, dial, methods, limit })
	ldapOptions = config.LDAPOptions{LDAPDomainDefault: "example.com"}
	enabledMethods = map[string]struct{}{"ldap": {}}
	engine := gin.New()
	engine.POST("/", RetrieveToken)
	for code, expected := range map[uint16]int{
		ldap.LDAPResultInvalidCredentials: http.StatusTooManyRequests, ldap.LDAPResultBusy: http.StatusUnauthorized,
	} {
		binds := 0
		ldapDialURL = func(string) (ldapConnection, error) { return refusingLDAP{code: code, binds: &binds}, nil }
		signInLimit = newLimiter(2, false)
		var response *httptest.ResponseRecorder
		for range 3 {
			response = httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/",
				strings.NewReader(`{"username":"alice","password":"x","method":"ldap"}`)))
		}
		require.Equal(t, expected, response.Code)
		if expected == http.StatusTooManyRequests {
			require.Equal(t, 2, binds)
			require.Equal(t, "60", response.Header().Get("Retry-After"))
		}
	}
}
