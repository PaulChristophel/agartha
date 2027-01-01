//go:build integration

package saltlogin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const testSchema = "saltlogin_test"

// fakeSalt checks sign-ins against the database, as Salt does, with a connection of its own.
type fakeSalt struct {
	database *gorm.DB
	// slow is how long a sign-in takes.
	slow time.Duration
	// during runs in the middle of each sign-in.
	during func()
}

func (f *fakeSalt) RoundTrip(request *http.Request) (*http.Response, error) {
	var login map[string]string
	if err := json.NewDecoder(request.Body).Decode(&login); err != nil {
		return nil, err
	}
	if f.during != nil {
		f.during()
	}
	select {
	case <-request.Context().Done():
		return nil, request.Context().Err()
	case <-time.After(f.slow):
	}
	var valid bool
	err := f.database.Raw(`SELECT EXISTS (SELECT 1 FROM user_settings JOIN auth_user ON auth_user.id = user_id
		WHERE username = ? AND token = crypt(?, token))`, login["username"], login["password"]).Scan(&valid).Error
	if err != nil {
		return nil, err
	}
	response := httptest.NewRecorder()
	if !valid {
		response.WriteHeader(http.StatusUnauthorized)
		return response.Result(), nil
	}
	err = json.NewEncoder(response).Encode(map[string]any{"return": []any{
		map[string]any{"token": "signed-in", "user": login["username"], "perms": []string{".*"}},
	}})
	return response.Result(), err
}

// open returns a pool of Agartha with a limit, another one for everything else, and some users.
func open(t *testing.T, limit, count int) (agartha, other *gorm.DB, users []model.AuthUser) {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path, "only a disposable database may be used")
	query := parsed.Query()
	query.Set("search_path", testSchema+",public")
	parsed.RawQuery = query.Encode()
	connect := func(limit int) *gorm.DB {
		database, err := gorm.Open(postgres.Open(parsed.String()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
		require.NoError(t, err)
		pool, err := database.DB()
		require.NoError(t, err)
		pool.SetMaxOpenConns(limit)
		t.Cleanup(func() { _ = pool.Close() })
		return database
	}
	agartha, other = connect(limit), connect(0)
	reset := func() { require.NoError(t, other.Exec("DROP SCHEMA IF EXISTS "+testSchema+" CASCADE").Error) }
	reset()
	t.Cleanup(reset)
	require.NoError(t, other.Exec("CREATE SCHEMA "+testSchema).Error)
	require.NoError(t, other.Exec("CREATE EXTENSION IF NOT EXISTS pgcrypto").Error)
	require.NoError(t, other.AutoMigrate(&model.AuthUser{}, &model.UserSettings{}))
	for i := range count {
		user := model.AuthUser{Username: "user" + string(rune('a'+i)), IsActive: true}
		require.NoError(t, other.Create(&user).Error)
		require.NoError(t, other.Omit("User").Create(&model.UserSettings{UserID: user.ID, Token: "old"}).Error)
		users = append(users, user)
	}
	return agartha, other, users
}

func requireRestored(t *testing.T, database *gorm.DB) {
	t.Helper()
	var changed int64
	require.NoError(t, database.Table("user_settings").Where("token <> 'old'").Count(&changed).Error)
	require.Zero(t, changed, "a temporary token stayed")
}

// Every sign-in holds a connection for its lock and needs another one. With a limit, they must not
// all wait for each other.
func TestSignInsShareASmallPool(t *testing.T) {
	for _, limit := range []int{2, 3, 8} {
		database, other, users := open(t, limit, 6)
		salt := saltapi.NewWithTransport("http://salt", &fakeSalt{database: other, slow: 5 * time.Millisecond})
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		errs := make(chan error, 200)
		var working sync.WaitGroup
		for range 5 {
			for _, user := range users {
				working.Go(func() {
					session, _, err := AsUser(ctx, database, salt, user)
					if err == nil && session == nil {
						err = errors.New("no session")
					}
					errs <- err
				})
				working.Go(func() {
					errs <- Shared(ctx, database, user.ID, func() error {
						// As the session store does it, without the context of the request.
						return database.Exec("SELECT pg_sleep(0.002)").Error
					})
				})
				working.Go(func() { errs <- database.WithContext(ctx).Exec("SELECT pg_sleep(0.002)").Error })
			}
		}
		done := make(chan struct{})
		go func() { working.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(40 * time.Second):
			t.Fatalf("the sign-ins wait for each other with %d connections", limit)
		}
		cancel()
		close(errs)
		for err := range errs {
			require.NoError(t, err, "limit %d", limit)
		}
		requireRestored(t, other)
	}
}

// Without the token that the sign-in replaced for a moment, the user would have to sign in again.
func TestRestoresTheTokenWhileThePoolIsBusy(t *testing.T) {
	database, other, users := open(t, 4, 1)
	pool, err := database.DB()
	require.NoError(t, err)
	fake := &fakeSalt{database: other, during: func() {
		for range 2 {
			connection, err := pool.Conn(t.Context())
			require.NoError(t, err)
			t.Cleanup(func() { _ = connection.Close() })
		}
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, _, err = AsUser(ctx, database, saltapi.NewWithTransport("http://salt", fake), users[0])
	require.NoError(t, err)
	requireRestored(t, other)
}

func TestWaitingSignInsStopWithTheirRequest(t *testing.T) {
	database, _, users := open(t, 2, 2)
	started, end := make(chan struct{}), make(chan struct{})
	var working sync.WaitGroup
	working.Go(func() {
		require.NoError(t, Shared(t.Context(), database, users[0].ID, func() error {
			close(started)
			<-end
			return nil
		}))
	})
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	err := Shared(ctx, database, users[1].ID, func() error { return errors.New("it didn't wait") })
	require.ErrorIs(t, err, context.DeadlineExceeded)
	// Something else can still use the database.
	require.NoError(t, database.WithContext(t.Context()).Exec("SELECT 1").Error)
	close(end)
	working.Wait()
}
