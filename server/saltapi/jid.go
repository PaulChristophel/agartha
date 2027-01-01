package saltapi

import (
	"fmt"
	"sync"
	"time"
)

var lastJID struct {
	sync.Mutex
	at time.Time
}

// NextJID returns an ID as Salt makes them: the time in UTC, to the microsecond. No two are the same.
func NextJID(now time.Time) string {
	lastJID.Lock()
	defer lastJID.Unlock()
	now = now.UTC().Truncate(time.Microsecond)
	if !now.After(lastJID.at) {
		now = lastJID.at.Add(time.Microsecond)
	}
	lastJID.at = now
	return now.Format("20060102150405") + fmt.Sprintf("%06d", now.Nanosecond()/1000)
}
