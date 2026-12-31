package saltlogin

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// refreshTimeout is for one request, with its wait for others of the same user.
const refreshTimeout = 20 * time.Second

var refreshes sync.Map // of user IDs to chan struct{}

// RefreshPermissions asks Salt for the permissions of a user who may never sign in, unless the
// stored ones are younger than maxAge. The stored ones are out of date if this fails.
func RefreshPermissions(ctx context.Context, database *gorm.DB, salt *saltapi.Client, user model.AuthUser, maxAge time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	if fresh, err := permissionsAreFresh(ctx, database, user.ID, maxAge); err != nil || fresh {
		return err
	}
	// One sign-in is enough for all requests that come at the same time.
	turn, _ := refreshes.LoadOrStore(user.ID, make(chan struct{}, 1))
	leave, err := wait(ctx, turn.(chan struct{}))
	if err != nil {
		return err
	}
	defer leave()
	if fresh, err := permissionsAreFresh(ctx, database, user.ID, maxAge); err != nil || fresh {
		return err
	}
	session, permissions, err := AsUser(ctx, database, salt, user)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
		defer cancel()
		if err := session.Logout(ctx); err != nil {
			logger.GetLogger().Warn("Failed to sign out of Salt", zap.String("username", user.Username), zap.Error(err))
		}
	}()
	if permissions == nil {
		permissions = []any{}
	}
	stored, err := json.Marshal(permissions)
	if err != nil {
		return fmt.Errorf("encode the Salt permissions: %w", err)
	}
	err = database.WithContext(ctx).Model(&model.UserSettings{}).Where("user_id = ?", user.ID).
		Updates(map[string]any{"salt_permissions": string(stored), "salt_permissions_at": gorm.Expr("now()")}).Error
	if err != nil {
		return fmt.Errorf("store the Salt permissions: %w", err)
	}
	return nil
}

func permissionsAreFresh(ctx context.Context, database *gorm.DB, userID uint, maxAge time.Duration) (bool, error) {
	var fresh int64
	err := database.WithContext(ctx).Model(&model.UserSettings{}).
		Where("user_id = ? AND salt_permissions_at > now() - make_interval(secs => ?)", userID, maxAge.Seconds()).Count(&fresh).Error
	if err != nil {
		return false, fmt.Errorf("check the age of the Salt permissions: %w", err)
	}
	return fresh > 0, nil
}
