package saltlogin

import (
	"context"
	"fmt"
	"sync"

	"gorm.io/gorm"
)

// A sign-in holds one connection for its lock and needs a second one for its work. If sign-ins held
// all connections that db.max_open_connections allows, each would wait for the others forever. So
// only a part of the connections can hold locks, and the other sign-ins wait without a connection.

// gateShare is which part of the connections can hold locks: one of so many. It leaves enough for
// everything else while Salt is slow to answer, and for several servers behind one PgBouncer.
const gateShare = 4

var (
	gates sync.Map // of *sql.DB to chan struct{}
	turns sync.Map // of user IDs to chan struct{}
)

// enter waits until a sign-in may take a connection for its lock.
func enter(ctx context.Context, database *gorm.DB) (leave func(), err error) {
	pool, err := database.DB()
	if err != nil {
		return nil, fmt.Errorf("get the database handle: %w", err)
	}
	limit := pool.Stats().MaxOpenConnections
	if limit <= 0 {
		return func() {}, nil
	}
	gate, ok := gates.Load(pool)
	if !ok {
		gate, _ = gates.LoadOrStore(pool, make(chan struct{}, max(1, limit/gateShare)))
	}
	return wait(ctx, gate.(chan struct{}))
}

// turnOf returns what lets one sign-in by AsUser for a user through at a time.
func turnOf(userID uint) chan struct{} {
	turn, ok := turns.Load(userID)
	if !ok {
		turn, _ = turns.LoadOrStore(userID, make(chan struct{}, 1))
	}
	return turn.(chan struct{})
}

func wait(ctx context.Context, slots chan struct{}) (leave func(), err error) {
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for other sign-ins: %w", ctx.Err())
	}
}
