package runs

import (
	"context"
	"errors"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

// Start tells how a job starts. It decides whose changes the job may contain, because a job always
// runs with the rights of the user who starts it.
type Start int

const (
	// ByHand is a start in the browser, where the user can look at the job first.
	ByHand Start = iota
	// ByToken is a start with an API token. It trusts the owners of what it uses, but not their teams.
	ByToken
	// Unattended is a start by a schedule or a webhook. It trusts only its own user.
	Unattended
)

// refuse tells why a saved job or an inventory can't run, or returns an empty text. editedBy is set
// if someone other than the owner changed it last.
func (s Start) refuse(user, owner uint, editedBy *uint, name string) string {
	switch {
	case s == Unattended && owner != user:
		return name + " belongs to someone else. Save a copy of it for scheduled jobs."
	case s != ByHand && editedBy != nil:
		return "Someone other than the owner changed " + name + ". It only runs by hand until the owner saves it."
	}
	return ""
}

// CheckJob tells why a saved job can't start in this way, or returns an empty text.
func (s Start) CheckJob(user model.AuthUser, job model.JobTemplate) string {
	return s.refuse(user.ID, job.UserID, job.EditedByID, job.Name)
}

// checkPlaybook refuses the latest version of a playbook if someone who isn't trusted saved it. A
// fixed version never changes, so whoever saved the job knew it.
func (s Start) checkPlaybook(user model.AuthUser, job model.PlaybookJob, playbook playbooks.Detail) error {
	author := playbook.AuthorID
	if s == ByHand || job.Version != 0 || author == user.ID || (s == ByToken && author == playbook.OwnerID) {
		return nil
	}
	return errForeignPlaybook
}

// CheckPlaybook tells why a playbook can't start in this way, or returns an empty text.
func (s Start) CheckPlaybook(ctx context.Context, database *gorm.DB, user model.AuthUser, job model.PlaybookJob) (string, error) {
	playbook, err := playbooks.Load(ctx, database, user, job.PlaybookID, job.Version)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "", err
	}
	if err == nil {
		err = s.checkPlaybook(user, job, playbook)
	}
	if err != nil {
		return sentence(err), nil
	}
	return "", nil
}
