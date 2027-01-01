// Package live sends Salt's events to clients as they arrive.
package live

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// overlap is how many IDs are read again each time. Events get their IDs before they are
	// committed, so one with a lower ID can show up later.
	overlap = 200
	// maxRead limits how many events are read at once.
	maxRead = 1000
	// maxListeners limits the open streams.
	maxListeners = 200
	// waiting is how many batches a slow client can be behind.
	waiting = 16
)

var errFull = errors.New("too many live streams are open")

// Event is an event without its data.
type Event struct {
	ID        int64      `json:"id" example:"15167725"`
	Tag       string     `json:"tag" example:"salt/job/20060102150405000000/ret/web1"`
	MasterID  string     `json:"master_id" example:"salt_master"`
	AlterTime *time.Time `json:"alter_time"`
}

// Batch holds the events that arrived together, the oldest first.
type Batch struct {
	Events []Event `json:"events"`
	// Skipped tells that there were too many events to send all of them.
	Skipped bool `json:"skipped"`

	// last is the highest ID that was read, also of events that the client doesn't want.
	last int64
}

type listener struct {
	batches chan Batch
	wants   func(Event) bool
	// missed is set while the client is too slow.
	missed bool
}

// feed reads new events once for all clients, and only while there are any.
type feed struct {
	database *gorm.DB
	table    string
	every    time.Duration
	log      *zap.Logger

	mutex     sync.Mutex
	listeners map[*listener]struct{}
	last      int64
	stop      context.CancelFunc
}

func (f *feed) join(wants func(Event) bool) (*listener, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if len(f.listeners) >= maxListeners {
		return nil, errFull
	}
	joined := &listener{batches: make(chan Batch, waiting), wants: wants}
	f.listeners[joined] = struct{}{}
	if len(f.listeners) == 1 {
		ctx, cancel := context.WithCancel(context.Background())
		f.stop = cancel
		go f.run(ctx)
	}
	return joined, nil
}

func (f *feed) leave(left *listener) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	delete(f.listeners, left)
	if len(f.listeners) == 0 && f.stop != nil {
		f.stop()
		f.stop = nil
	}
}

func (f *feed) run(ctx context.Context) {
	reader := &reader{feed: f}
	ticker := time.NewTicker(f.every)
	defer ticker.Stop()
	failing := false
	for {
		batch, err := reader.next(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil && !failing {
			f.log.Error("Failed to read new Salt events", zap.Error(err))
		}
		failing = err != nil
		if err == nil {
			f.reached(batch.last)
		}
		if err == nil && (len(batch.Events) > 0 || batch.Skipped) {
			f.send(ctx, batch)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (f *feed) send(ctx context.Context, batch Batch) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	// Another run may have taken over since.
	if ctx.Err() != nil {
		return
	}
	for to := range f.listeners {
		wanted := Batch{Events: matching(batch.Events, to.wants), Skipped: batch.Skipped || to.missed, last: batch.last}
		if len(wanted.Events) == 0 && !wanted.Skipped {
			continue
		}
		select {
		case to.batches <- wanted:
			to.missed = false
		default:
			to.missed = true
		}
	}
}

func (f *feed) reached(last int64) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.last = last
}

// upTo returns the highest ID that a client knows about, or 0 if messages still wait for it.
func (f *feed) upTo(l *listener) int64 {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if len(l.batches) > 0 || l.missed {
		return 0
	}
	return f.last
}

func matching(events []Event, wants func(Event) bool) []Event {
	return slices.DeleteFunc(slices.Clone(events), func(event Event) bool { return !wants(event) })
}

// reader remembers what it read.
type reader struct {
	feed    *feed
	started bool
	last    int64
	seen    map[int64]bool
}

// next returns the events since the last time. The first time there are none.
func (r *reader) next(ctx context.Context) (Batch, error) {
	query := r.feed.database.WithContext(ctx).Table(r.feed.table)
	batch := Batch{Events: []Event{}}
	if !r.started {
		var last int64
		if err := query.Select("COALESCE(MAX(id), 0)").Scan(&last).Error; err != nil {
			return batch, err
		}
		var ids []int64
		if err := r.feed.database.WithContext(ctx).Table(r.feed.table).Where("id > ? AND id <= ?", last-overlap, last).Pluck("id", &ids).Error; err != nil {
			return batch, err
		}
		r.started, r.last, r.seen = true, last, map[int64]bool{}
		for _, id := range ids {
			r.seen[id] = true
		}
		batch.last = last
		return batch, nil
	}
	var found []Event
	err := query.Select("id, tag, master_id, alter_time").Where("id > ?", r.last-overlap).Order("id DESC").Limit(maxRead).Find(&found).Error
	if err != nil {
		return batch, err
	}
	slices.Reverse(found)
	batch.Skipped = len(found) == maxRead && found[0].ID > r.last+1
	for _, event := range found {
		if !r.seen[event.ID] {
			r.seen[event.ID] = true
			batch.Events = append(batch.Events, event)
		}
		r.last = max(r.last, event.ID)
	}
	batch.last = r.last
	for id := range r.seen {
		if id <= r.last-overlap {
			delete(r.seen, id)
		}
	}
	return batch, nil
}
