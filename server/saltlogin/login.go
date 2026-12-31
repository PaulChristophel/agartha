// Package saltlogin signs users in to Salt while they are away, so that what they scheduled runs
// with the rights that they have at that time.
package saltlogin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// lockKey sets the locks of this package apart from other advisory locks in the database.
const lockKey = 1634165857

const restoreTimeout = 10 * time.Second

// ErrRefused means that Salt doesn't let the user in any more.
var ErrRefused = errors.New("Salt refused the sign-in of the owner, whose account may be disabled") //nolint:staticcheck // Salt is a name.

// Shared runs a sign-in that uses the stored token of the user, and holds off AsUser meanwhile.
func Shared(ctx context.Context, database *gorm.DB, userID uint, signIn func() error) error {
	return locked(ctx, database, "pg_advisory_xact_lock_shared", userID, signIn)
}

func locked(ctx context.Context, database *gorm.DB, lock string, userID uint, work func() error) error {
	leave, err := enter(ctx, database)
	if err != nil {
		return err
	}
	defer leave()
	// The transaction only holds the lock. What work changes must be visible to Salt right away.
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT "+lock+"(?, ?)", lockKey, int32(userID)).Error; err != nil { //nolint:gosec // Wrapping only makes two users share a lock.
			return fmt.Errorf("lock the sign-in: %w", err)
		}
		return work()
	})
}

// AsUser signs the user in to Salt and returns the session with the user's permissions.
//
// Salt checks sign-ins against the hash in user_settings.token. This replaces it for a moment with
// the hash of a random secret that nobody else knows, so no password has to be stored anywhere.
// Salt still decides whether the user may sign in, and what the user is allowed to do.
func AsUser(ctx context.Context, database *gorm.DB, salt *saltapi.Client, user model.AuthUser) (*saltapi.Session, any, error) {
	var session *saltapi.Session
	var permissions any
	// Many jobs of one user can start at once. They wait here, where they hold nothing that the
	// sign-ins of others need.
	leave, err := wait(ctx, turnOf(user.ID))
	if err != nil {
		return nil, nil, err
	}
	defer leave()
	err = locked(ctx, database, "pg_advisory_xact_lock", user.ID, func() error {
		// One connection for all of it, so that putting the token back never waits for a free one.
		return database.WithContext(ctx).Connection(func(own *gorm.DB) error {
			for range 2 {
				replaced, err := false, error(nil)
				session, permissions, replaced, err = attempt(ctx, own, salt, user)
				if !errors.Is(err, saltapi.ErrDenied) {
					return err
				}
				if !replaced {
					return ErrRefused
				}
				// The user signed in to Agartha at the same moment, so try again.
			}
			return ErrRefused
		})
	})
	return session, permissions, err
}

func attempt(ctx context.Context, database *gorm.DB, salt *saltapi.Client, user model.AuthUser) (session *saltapi.Session, permissions any, replaced bool, err error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, nil, false, fmt.Errorf("create a secret: %w", err)
	}
	secret := hex.EncodeToString(random)
	var tokens struct{ Previous, Temporary string }
	result := database.WithContext(ctx).Raw(`
		WITH old AS (SELECT user_id, token FROM user_settings WHERE user_id = ? FOR UPDATE)
		UPDATE user_settings SET token = crypt(?, gen_salt('bf', 8))
		FROM old WHERE user_settings.user_id = old.user_id
		RETURNING old.token AS previous, user_settings.token AS temporary`, user.ID, secret).Scan(&tokens)
	if result.Error != nil {
		return nil, nil, false, fmt.Errorf("prepare the sign-in to Salt: %w", result.Error)
	}
	if tokens.Temporary == "" {
		return nil, nil, false, errors.New("the owner has never signed in to Agartha")
	}
	defer func() {
		restoring, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
		defer cancel()
		// A newer sign-in of the user stays.
		restored := database.WithContext(restoring).Exec(
			`UPDATE user_settings SET token = ? WHERE user_id = ? AND token = ?`, tokens.Previous, user.ID, tokens.Temporary)
		if restored.Error != nil {
			logger.GetLogger().Error("Failed to restore a token. The user must sign in again to use Salt.",
				zap.String("username", user.Username), zap.Error(restored.Error))
			return
		}
		replaced = restored.RowsAffected == 0
	}()
	session, permissions, err = salt.Login(ctx, user.Username, secret, "agartha")
	return session, permissions, replaced, err
}
