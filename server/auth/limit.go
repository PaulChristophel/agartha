package auth

import (
	"crypto/sha256"
	"errors"
	"math"
	"strings"
	"sync"
	"time"
)

// errWrongPassword is the only failure that counts as a guess. Others, such as a directory that is
// down, must not keep people out.
var errWrongPassword = errors.New("wrong username or password")

const (
	// regain is after how long one more failure is allowed.
	regain = time.Minute
	// Others may fail to sign in with the same name from elsewhere, and many people can share an
	// address, so these get this many times as much.
	forName    = 6
	forAddress = 10
	// maxRemembered limits the memory that made-up names can take.
	maxRemembered = 50_000
)

// failures counts those of one name or address. They fade with time.
type failures struct {
	count float64
	at    time.Time
}

func (f failures) left(now time.Time, regain time.Duration) float64 {
	return max(0, f.count-float64(now.Sub(f.at))/float64(regain))
}

// limited is something whose failures are counted, with how many are allowed at once.
type limited struct {
	key    [sha256.Size]byte
	most   float64
	regain time.Duration
}

// limiter slows down guessing passwords. Each server counts on its own, and forgets at a restart.
type limiter struct {
	mutex sync.Mutex
	most  int
	// addresses tells whether the addresses are those of the users. Behind a proxy that isn't
	// trusted, all have that of the proxy, and one attacker would keep everyone out.
	addresses bool
	seen      map[[sha256.Size]byte]failures
	now       func() time.Time
}

func newLimiter(most int, addresses bool) *limiter {
	return &limiter{most: most, addresses: addresses, seen: map[[sha256.Size]byte]failures{}, now: time.Now}
}

func (l *limiter) setMost(most int) {
	if l == nil {
		return
	}
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.most = most
}

// signInName is the same for all ways to write a name that lead to the same account.
func signInName(username, method string) string {
	username = strings.TrimSpace(username)
	if method == "ldap" {
		username, _, _ = strings.Cut(username, "@")
		username = strings.TrimSpace(username)
	}
	return method + "\x00" + strings.ToLower(username)
}

func (l *limiter) keys(username, method, address string) []limited {
	name := signInName(username, method)
	key := func(kind string, most int) limited {
		return limited{sha256.Sum256([]byte(kind)), float64(l.most * most), regain / time.Duration(most)}
	}
	if !l.addresses {
		return []limited{key("name\x00"+name, 1)}
	}
	return []limited{
		key("both\x00"+address+"\x00"+name, 1), key("name\x00"+name, forName), key("address\x00"+address, forAddress),
	}
}

// begin counts an attempt as failed until it is known to be none, so that many at once don't get
// through. It returns how long to wait if there were too many.
func (l *limiter) begin(username, method, address string) (attempt, time.Duration) {
	if l == nil || (method != "local" && method != "ldap") {
		return attempt{}, 0
	}
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.most <= 0 {
		return attempt{}, 0
	}
	now, keys := l.now(), l.keys(username, method, address)
	var wait time.Duration
	for _, key := range keys {
		if over := l.seen[key.key].left(now, key.regain) + 1 - key.most; over > 0 {
			wait = max(wait, time.Duration(over*float64(key.regain)))
		}
	}
	if wait > 0 {
		return attempt{}, wait
	}
	if len(l.seen) >= maxRemembered {
		l.forget(now)
	}
	for _, key := range keys {
		l.seen[key.key] = failures{l.seen[key.key].left(now, key.regain) + 1, now}
	}
	return attempt{l, keys}, 0
}

// forget makes room: first what has faded, then whatever comes up.
func (l *limiter) forget(now time.Time) {
	for key, failed := range l.seen {
		if failed.left(now, regain) == 0 {
			delete(l.seen, key)
		}
	}
	for key := range l.seen {
		if len(l.seen) < maxRemembered/2 {
			return
		}
		delete(l.seen, key)
	}
}

// attempt is one that was let through.
type attempt struct {
	limiter *limiter
	keys    []limited
}

// end takes an attempt back that was no wrong guess. A success also forgets the earlier failures of
// that name, from that address if addresses are known.
func (a attempt) end(err error) {
	if a.limiter == nil || errors.Is(err, errWrongPassword) {
		return
	}
	a.limiter.mutex.Lock()
	defer a.limiter.mutex.Unlock()
	now := a.limiter.now()
	for i, key := range a.keys {
		left := a.limiter.seen[key.key].left(now, key.regain) - 1
		if left <= 0 || (i == 0 && err == nil) {
			delete(a.limiter.seen, key.key)
			continue
		}
		a.limiter.seen[key.key] = failures{left, now}
	}
}

// inSeconds rounds up for the Retry-After header.
func inSeconds(wait time.Duration) int {
	return int(math.Ceil(wait.Seconds()))
}
