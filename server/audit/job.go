package audit

import (
	"context"
	"net/http"
	"time"

	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ID returns the ID of the saved entry, or 0.
func (r *Record) ID() uint64 {
	if r == nil {
		return 0
	}
	return r.entry.ID
}

// StartJob records a job that Agartha starts on its own for a user. The payload is the command as
// salt-api gets it, if there is one. It returns the ID of the entry for FinishJob.
func StartJob(ctx context.Context, database *gorm.DB, user model.AuthUser, action, summary string, payload map[string]any) uint64 {
	record := Record{context: context.WithoutCancel(ctx), database: database, entry: model.AuditEntry{
		CreatedAt: time.Now(), Action: action, Summary: summary, UserID: &user.ID, Username: user.Username,
	}}
	if payload != nil {
		command := describeCommand(payload)
		record.entry.Details.Commands = []model.AuditCommand{command}
		record.Describe("%s: %s", summary, summarize(command))
	}
	record.Save()
	return record.ID()
}

// FinishJob adds how the start of a job ended. A failure replaces the status that the answer to the
// request had, because the job starts after it.
func FinishJob(ctx context.Context, database *gorm.DB, id uint64, status int, reason, jid string) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	var entry model.AuditEntry
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&entry, id).Error; err != nil {
			return err
		}
		if status >= http.StatusBadRequest {
			entry.Details.Reason = clean(reason, 1000)
		}
		if jid != "" {
			entry.Details.JIDs = []string{clean(jid, 64)}
		}
		entry.Status = status
		return tx.Save(&entry).Error
	})
	if err == nil {
		forwardEntry(entry)
	}
	if err != nil {
		logger.GetLogger().Error("Failed to complete an audit entry", zap.Uint64("entry", id), zap.Error(err))
	}
}
