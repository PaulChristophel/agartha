package audit

import (
	"fmt"
	"net/http"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

// CleanupAction is the action of the entries about cleanups of the audit log itself.
const CleanupAction = "audit.cleanup"

// Cleanup is the entry that tells how many old entries Agartha deleted from the audit log.
type Cleanup struct {
	entry  model.AuditEntry
	before time.Time
}

// NewCleanup prepares the entry for a cleanup of what is older than before. Nothing is stored yet.
func NewCleanup(before time.Time) *Cleanup {
	return &Cleanup{before: before, entry: model.AuditEntry{
		// No user did this.
		CreatedAt: time.Now(), Username: "Agartha", Action: CleanupAction, Status: http.StatusOK,
	}}
}

// Save stores how many entries were deleted so far. It must run in the transaction that deletes them,
// so that nothing is ever deleted without a trace.
func (c *Cleanup) Save(tx *gorm.DB, deleted int64) error {
	c.count(deleted)
	return tx.Save(&c.entry).Error
}

// Forward sends the entry to other systems, once it is certain how many entries were deleted.
func (c *Cleanup) Forward(deleted int64) {
	if deleted > 0 {
		c.count(deleted)
		forwardEntry(c.entry)
	}
}

func (c *Cleanup) count(deleted int64) {
	c.entry.Summary = fmt.Sprintf("Deleted %d audit entries from before %s", deleted, c.before.UTC().Format(time.RFC3339))
}
