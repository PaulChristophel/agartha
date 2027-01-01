package transfer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"gorm.io/gorm"
)

// problem is what is wrong with an export or import. Its text is for the user.
type problem string

func (p problem) Error() string { return string(p) }

func problemf(format string, arguments ...any) error {
	return problem(fmt.Sprintf(format, arguments...))
}

// exporter collects things and whatever they need.
type exporter struct {
	ctx      context.Context
	database *gorm.DB
	user     model.AuthUser
	file     File
	// These hold what is in the file already, by ID.
	inventories map[uint]string
	jobs        map[uint]string
	playbooks   map[uint]model.Playbook
}

func newExporter(ctx context.Context, database *gorm.DB, user model.AuthUser) *exporter {
	return &exporter{
		ctx: ctx, database: database, user: user, file: File{Agartha: format},
		inventories: map[uint]string{}, jobs: map[uint]string{}, playbooks: map[uint]model.Playbook{},
	}
}

// find loads something that the user can see.
func find[T any](ctx context.Context, database *gorm.DB, user model.AuthUser, kind string, id uint, what string) (T, error) {
	var found T
	err := database.WithContext(ctx).Where(teams.Visible(kind, user.ID)).First(&found, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return found, problemf("%s was deleted or isn't shared with you.", what)
	}
	return found, err
}

func (e *exporter) inventory(id uint) (string, error) {
	if name, ok := e.inventories[id]; ok {
		return name, nil
	}
	stored, err := find[model.Inventory](e.ctx, e.database, e.user, model.SharedInventory, id, "An inventory")
	if err != nil {
		return "", err
	}
	for _, name := range e.inventories {
		if name == stored.Name {
			return "", twice("inventories", name)
		}
	}
	e.inventories[id] = stored.Name
	item := inventoryOf(stored)
	if stored.Smart != nil {
		// The lists it looks in come first, so that an import finds them.
		filter := stored.Smart
		item.Smart = &SmartFilter{Names: filter.Names, Groups: filter.Groups, Variables: filter.Variables, Facts: filter.Facts}
		for _, source := range filter.Sources {
			name, err := e.inventory(source)
			if err != nil {
				return "", err
			}
			item.Smart.Sources = append(item.Smart.Sources, name)
		}
	}
	e.file.Inventories = append(e.file.Inventories, item)
	return stored.Name, nil
}

func twice(kind, name string) error {
	return problemf("Two %s are called %s, and the file tells them apart by name. Rename one, or export them one at a time.", kind, name)
}

func inventoryOf(stored model.Inventory) Inventory {
	return Inventory{Name: stored.Name, Description: stored.Description, Tgt: stored.Tgt, TgtType: stored.TgtType, Devices: stored.Devices, Ansible: stored.Ansible, MaxRuns: stored.MaxRuns}
}

// playbook adds a version of a playbook, or the latest one for version 0.
func (e *exporter) playbook(id uint, version int) (string, int, error) {
	stored, known := e.playbooks[id]
	if !known {
		var err error
		if stored, err = find[model.Playbook](e.ctx, e.database, e.user, model.SharedPlaybook, id, "A playbook"); err != nil {
			return "", 0, err
		}
		for _, other := range e.playbooks {
			if other.Name == stored.Name {
				return "", 0, twice("playbooks", stored.Name)
			}
		}
		e.playbooks[id] = stored
	}
	number := cmp.Or(version, stored.Version)
	if slices.ContainsFunc(e.file.Playbooks, func(item Playbook) bool { return item.Name == stored.Name && item.Version == number }) {
		return stored.Name, version, nil
	}
	contents, err := versionOf(e.ctx, e.database, id, number)
	if err != nil {
		return "", 0, err
	}
	shown, err := playbookOf(stored, contents)
	if err != nil {
		return "", 0, err
	}
	e.file.Playbooks = append(e.file.Playbooks, shown)
	return stored.Name, version, nil
}

func versionOf(ctx context.Context, database *gorm.DB, id uint, version int) (model.PlaybookVersion, error) {
	var stored model.PlaybookVersion
	err := database.WithContext(ctx).Where("playbook_id = ? AND version = ?", id, version).First(&stored).Error
	return stored, err
}

func playbookOf(stored model.Playbook, version model.PlaybookVersion) (Playbook, error) {
	shown := Playbook{Name: stored.Name, Version: version.Version, Description: stored.Description, Content: version.Content}
	if len(version.Archive) == 0 {
		return shown, nil
	}
	files, err := playbooks.Unpack(version.Archive)
	if err != nil {
		return shown, fmt.Errorf("read the project %s: %w", stored.Name, err)
	}
	shown.Content, shown.Entry, shown.Files = "", version.Entry, files
	return shown, nil
}

// job adds a saved job after everything that it needs.
func (e *exporter) job(id uint) (string, error) {
	if name, ok := e.jobs[id]; ok {
		return name, nil
	}
	stored, err := find[model.JobTemplate](e.ctx, e.database, e.user, model.SharedJob, id, "A saved job")
	if err != nil {
		return "", err
	}
	for _, name := range e.jobs {
		if name == stored.Name {
			return "", twice("saved jobs", name)
		}
	}
	shown, err := jobOf(stored, e)
	if err != nil {
		if found, ok := errors.AsType[problem](err); ok {
			return "", problemf("%s: %s", stored.Name, found)
		}
		return "", err
	}
	e.jobs[id] = stored.Name
	e.file.Jobs = append(e.file.Jobs, shown)
	return stored.Name, nil
}

func (e *exporter) credential(id uint) (string, error) {
	stored, err := find[model.Credential](e.ctx, e.database, e.user, model.SharedCredential, id, "A credential")
	return stored.Name, err
}

// names finds the names of what a job uses.
type names interface {
	job(id uint) (string, error)
	inventory(id uint) (string, error)
	// playbook also returns the number that the version has in the file.
	playbook(id uint, version int) (string, int, error)
	credential(id uint) (string, error)
}

// jobOf returns a stored job as a file holds it.
func jobOf(stored model.JobTemplate, names names) (Job, error) {
	shown := Job{Name: stored.Name, Description: stored.Description}
	if stored.Notify != model.NotifyNever {
		shown.Notify, shown.Channels = stored.Notify, stored.Channels
	}
	if stored.Overlap != model.OverlapAllow {
		shown.Overlap = stored.Overlap
	}
	for _, question := range stored.Survey {
		shown.Survey = append(shown.Survey, Question(question))
	}
	switch {
	case len(stored.Steps) > 0:
		for _, step := range stored.Steps {
			name, err := names.job(step.JobID)
			if err != nil {
				return shown, err
			}
			tgt, err := targetOf(names, step.Tgt, step.TgtType)
			if err != nil {
				return shown, err
			}
			tgtType := step.TgtType
			if tgt == "" {
				tgtType = ""
			}
			var after *[]model.StepAfter
			if step.After != nil {
				after = &step.After
			}
			shown.Steps = append(shown.Steps, Step{
				Job: name, Answers: step.Answers, Tgt: tgt, TgtType: tgtType, After: after, Any: step.Any, Wait: step.Wait, Approval: step.Approval, TimeLimit: step.TimeLimit,
				ApprovalTimeout: step.ApprovalTimeout, ApprovalByOther: step.ApprovalByOther,
			})
		}
	case stored.Playbook != nil:
		job := *stored.Playbook
		name, version, err := names.playbook(job.PlaybookID, job.Version)
		if err != nil {
			return shown, err
		}
		tgt, err := targetOf(names, job.Tgt, job.TgtType)
		if err != nil {
			return shown, err
		}
		shown.Playbook = &Run{
			Playbook: name, Version: version, Place: job.Place, Tgt: tgt, TgtType: job.TgtType,
			Groups: job.Groups, Variables: job.Variables, Tags: job.Tags, SkipTags: job.SkipTags, Limit: job.Limit,
			Check: job.Check, Diff: job.Diff, Forks: job.Forks, Verbosity: job.Verbosity, Environment: job.Environment,
			RestartSilent: job.RestartSilent, SSHFallback: job.SSHFallback,
		}
		for _, id := range job.Credentials {
			name, err := names.credential(id)
			if err != nil {
				return shown, err
			}
			shown.Playbook.Credentials = append(shown.Playbook.Credentials, name)
		}
	default:
		command := Command(stored.Job)
		tgt, err := targetOf(names, command.Tgt, command.TgtType)
		if err != nil {
			return shown, err
		}
		command.Tgt = tgt
		shown.Command = &command
	}
	return shown, nil
}

// targetOf replaces the ID of an inventory with its name.
func targetOf(names names, tgt, tgtType string) (string, error) {
	if tgtType != model.TargetInventory || tgt == "" {
		return tgt, nil
	}
	id, err := strconv.ParseUint(tgt, 10, 63)
	if err != nil {
		return "", problem("The inventory isn't valid.")
	}
	return names.inventory(uint(id))
}
