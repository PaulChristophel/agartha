package gitsource

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/PaulChristophel/agartha/server/credentials"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// tick is how often to look for what is due, and atOnce how many repositories to read together.
	tick   = 30 * time.Second
	atOnce = 4
	// SaveTimeout is how long storing a result may take.
	SaveTimeout = 10 * time.Second
)

// Follower knows what is needed to read the repositories of users and to follow them.
type Follower struct {
	Database *gorm.DB
	Client   *Client
	// Box is nil when the credential store is off.
	Box *credentials.Box
	// Every is how often to look at each repository, or 0 to only do so by hand.
	Every time.Duration
	Log   *zap.Logger
}

// Minutes is Every for the web pages.
func (f *Follower) Minutes() int { return int(f.Every.Minutes()) }

// Run hands what is due to update, until the context ends. T is a model with the columns automatic and
// checked_at, and id names its primary key. The filter is a condition for what else to look at, and may
// be empty. Several servers can share a database.
func Run[T any](ctx context.Context, f *Follower, column, filter string, id func(T) uint, update func(context.Context, T)) {
	if f.Every <= 0 {
		return
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		due, err := claim(ctx, f, column, filter, id)
		if err != nil && ctx.Err() == nil {
			f.Log.Error("Failed to look for repositories to read", zap.Error(err))
		}
		var updating sync.WaitGroup
		for _, source := range due {
			updating.Go(func() { update(ctx, source) })
		}
		updating.Wait()
		// With more to do, go on at once.
		if len(due) == atOnce && ctx.Err() == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// claim takes what is due, so that no other server updates it too.
func claim[T any](ctx context.Context, f *Follower, column, filter string, id func(T) uint) ([]T, error) {
	var due []T
	err := f.Database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("automatic AND checked_at <= ?", time.Now().Add(-f.Every))
		if filter != "" {
			query = query.Where(filter)
		}
		err := query.Order("checked_at").Limit(atOnce).Find(&due).Error
		if err != nil || len(due) == 0 {
			return err
		}
		ids := make([]uint, len(due))
		for i, source := range due {
			ids[i] = id(source)
		}
		return tx.Model(new(T)).Where(clause.IN{Column: clause.Column{Name: column}, Values: anys(ids)}).UpdateColumn("checked_at", time.Now()).Error
	})
	return due, err
}

func anys(ids []uint) []any {
	values := make([]any, len(ids))
	for i, id := range ids {
		values[i] = id
	}
	return values
}

// SignIn adds the token or key of a credential to a repository, if the user may use it.
func (f *Follower) SignIn(ctx context.Context, user model.AuthUser, credential *uint, source *Repository) error {
	if credential == nil {
		return nil
	}
	if f.Box == nil {
		return credentials.ErrOff
	}
	usable, err := credentials.Usable(ctx, f.Database, user, []uint{*credential})
	if errors.Is(err, credentials.ErrMissing) {
		return fmt.Errorf("the credential %w", credentials.ErrMissing)
	}
	if err != nil {
		return fmt.Errorf("load the credential: %w", err)
	}
	if usable[0].Kind != model.CredentialGitToken && usable[0].Kind != model.CredentialSSHKey {
		return errors.New("the credential is neither a Git access token nor an SSH key")
	}
	secret, err := f.Box.Secret(ctx, f.Database, usable[0])
	if err != nil {
		return fmt.Errorf("%s: %w", usable[0].Name, err)
	}
	source.Username, source.Token, source.Key = usable[0].Username, secret.Token, secret.PrivateKey
	return nil
}

// MoreTime lets a request take as long as reading a repository can.
func MoreTime(c *gin.Context) {
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(Timeout + 2*SaveTimeout))
}
