package transfer

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/PaulChristophel/agartha/server/api/v1/inventories"
	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/api/v1/saltTrees"
	"github.com/PaulChristophel/agartha/server/api/v1/savedJobs"
	"github.com/PaulChristophel/agartha/server/devices"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/teams"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// What an import does with something in the file.
const (
	created = "create"
	updated = "update"
	// unchanged things are the same already.
	unchanged = "same"
	// kept things differ, but the user doesn't want to change what exists.
	kept = "keep"
)

const defaultTimeLimit = 60

// errUnusable tells that something needs a thing whose problem is known already.
var errUnusable = errors.New("something that it needs has a problem")

// Item is what an import does with one thing in the file.
type Item struct {
	Kind   string `json:"kind" enums:"inventory,playbook,saved_job"`
	Name   string `json:"name"`
	Action string `json:"action" enums:"create,update,same,keep"`
}

// importer stores what a file holds as things of the user. All of it happens in one transaction,
// so that the things can use each other, and nothing is stored if something is wrong.
type importer struct {
	ctx      context.Context
	tx       *gorm.DB
	user     model.AuthUser
	notifier *notify.Notifier
	// scope tells for which minions states and pillar follow a changed inventory.
	scope    saltaccess.Scope
	update   bool
	items    []Item
	problems []string
	// tower is set for an export of Tower. What is wrong with a thing then only leaves that one out.
	tower *tower
	// These hold the IDs of what is in the file, by name.
	inventories, playbooks, jobs map[string]uint
	// versions holds the numbers that the versions of each playbook in the file have here.
	versions map[uint]map[int]int
}

func newImporter(ctx context.Context, tx *gorm.DB, user model.AuthUser, notifier *notify.Notifier, scope saltaccess.Scope, update bool) *importer {
	return &importer{
		ctx: ctx, tx: tx.WithContext(ctx), user: user, notifier: notifier, scope: scope, update: update, items: []Item{}, problems: []string{},
		inventories: map[string]uint{}, playbooks: map[string]uint{}, jobs: map[string]uint{}, versions: map[uint]map[int]int{},
	}
}

// run imports a file. It collects what is wrong, and only returns an error if it can't go on.
func (i *importer) run(file File) error {
	// Smart lists need the lists that they look in.
	listed := slices.Clone(file.Inventories)
	slices.SortStableFunc(listed, func(a, b Inventory) int { return cmp.Compare(boolRank(a.Smart != nil), boolRank(b.Smart != nil)) })
	for _, item := range listed {
		if err := each(i, model.SharedInventory, "Inventory", item.Name, i.inventories, func() (uint, string, error) { return i.storeInventory(item) }); err != nil {
			return err
		}
	}
	for _, versions := range group(file.Playbooks) {
		if err := each(i, model.SharedPlaybook, "Playbook", versions[0].Name, i.playbooks, func() (uint, string, error) { return i.storePlaybook(versions) }); err != nil {
			return err
		}
	}
	// Rollouts need the other jobs.
	jobs := slices.Clone(file.Jobs)
	slices.SortStableFunc(jobs, func(a, b Job) int { return cmp.Compare(min(len(a.Steps), 1), min(len(b.Steps), 1)) })
	for _, item := range jobs {
		if err := each(i, model.SharedJob, "Saved job", item.Name, i.jobs, func() (uint, string, error) { return i.storeJob(item) }); err != nil {
			return err
		}
	}
	return nil
}

func each(i *importer, kind, label, name string, known map[string]uint, store func() (uint, string, error)) error {
	complain := func(text string) {
		if i.tower != nil {
			i.tower.left.add(label+" "+name, text)
			return
		}
		i.problems = append(i.problems, label+" "+name+": "+text)
	}
	if _, found := known[name]; found {
		complain("The file has two of this name.")
		return nil
	}
	id, action, err := store()
	// It is known even if something is wrong with it, so that what uses it doesn't complain too.
	known[name] = id
	if errors.Is(err, errUnusable) {
		if i.tower != nil {
			complain("Its inventory can't be imported.")
		}
		return nil
	}
	if found, ok := errors.AsType[problem](err); ok {
		complain(string(found))
		return nil
	}
	i.items = append(i.items, Item{Kind: kind, Name: name, Action: action})
	return err
}

// existing finds the user's own thing of a name. It returns false if there is none.
func existing[T any](i *importer, name string) (T, bool, error) {
	var found []T
	var none T
	err := i.tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND name = ?", i.user.ID, name).Limit(2).Find(&found).Error
	switch {
	case err != nil || len(found) == 0:
		return none, false, err
	case len(found) > 1:
		return none, false, problem("You have more than one of this name, so it isn't clear which one is meant.")
	}
	return found[0], true, nil
}

// action tells what to do with a thing that exists.
func (i *importer) action(equal bool) string {
	switch {
	case equal:
		return unchanged
	case i.update:
		return updated
	}
	return kept
}

func boolRank(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (i *importer) storeInventory(item Inventory) (uint, string, error) {
	input := inventories.Input{Name: item.Name, Description: item.Description, Tgt: item.Tgt, TgtType: cmp.Or(item.TgtType, "glob"), Devices: item.Devices, Ansible: item.Ansible, MaxRuns: &item.MaxRuns}
	if item.Smart != nil {
		filter := &model.SmartFilter{Sources: []uint{}, Names: item.Smart.Names, Groups: item.Smart.Groups, Variables: item.Smart.Variables, Facts: item.Smart.Facts}
		for _, name := range item.Smart.Sources {
			id, err := lookUp[model.Inventory](i, i.inventories, model.SharedInventory, "inventory", name)
			if err != nil {
				return 0, "", err
			}
			filter.Sources = append(filter.Sources, id)
		}
		input.Smart = filter
	}
	if message := input.Validate(); message != "" {
		return 0, "", problem(message)
	}
	stored, found, err := existing[model.Inventory](i, input.Name)
	if err != nil {
		return 0, "", err
	}
	if i.tower != nil && found && stored.TgtType == model.TargetDevices && input.Devices != nil {
		// Tower knows neither the runner of the list and its limit nor the keys that someone trusted here.
		input.Tgt, input.MaxRuns = stored.Tgt, &stored.MaxRuns
		devices.KeepTrust(input.Devices, stored.Devices)
	}
	next := stored
	next.Name, next.Description, next.Tgt, next.TgtType = input.Name, input.Description, input.Tgt, input.TgtType
	next.Devices, next.Ansible, next.Smart = input.Devices, input.Ansible, input.Smart
	input.ApplyLimit(&next)
	next.EditedByID = nil
	if !found {
		next.UserID = i.user.ID
		err := i.tx.Omit(clause.Associations).Create(&next).Error
		return next.ID, created, err
	}
	action := i.action(same(inventoryOf(stored), inventoryOf(next)) && same(stored.Smart, next.Smart))
	if action == updated {
		if err := inventories.CheckFollowed(i.tx, next); errors.Is(err, inventories.ErrFollows) {
			return 0, "", problem("Yours follows a Git repository or a plugin, so change the devices there or stop following it first.")
		} else if err != nil {
			return 0, "", err
		}
		err = i.tx.Select("Description", "Tgt", "TgtType", "Devices", "Ansible", "Smart", "MaxRuns", "EditedByID", "UpdatedAt").Updates(&next).Error
		if err == nil {
			err = saltTrees.FollowInventory(i.tx, next, i.scope)
		}
	}
	return stored.ID, action, err
}

// group returns the playbooks of a file by name, with their versions in order.
func group(items []Playbook) [][]Playbook {
	groups := [][]Playbook{}
	for _, item := range items {
		n := slices.IndexFunc(groups, func(group []Playbook) bool { return group[0].Name == item.Name })
		if n < 0 {
			groups = append(groups, []Playbook{item})
		} else {
			groups[n] = append(groups[n], item)
		}
	}
	for _, versions := range groups {
		slices.SortStableFunc(versions, func(a, b Playbook) int { return cmp.Compare(a.Version, b.Version) })
	}
	return groups
}

func contentsOf(item Playbook) (playbooks.Input, error) {
	input := playbooks.Input{Name: item.Name, Description: item.Description, Content: item.Content, Entry: item.Entry}
	if len(item.Files) > 0 {
		if item.Content != "" {
			return input, problem("It has both content and files. A project names its playbook as the entry.")
		}
		archive, err := playbooks.Pack(item.Files)
		if err != nil {
			return input, problem(sentence(err))
		}
		input.Archive = archive
	}
	if message := input.Validate(); message != "" {
		return input, problem(message)
	}
	return input, nil
}

// storePlaybook stores the versions of a playbook. Those that exist already keep their numbers, so
// the numbers here can differ from those in the file.
func (i *importer) storePlaybook(versions []Playbook) (uint, string, error) {
	inputs := make([]playbooks.Input, len(versions))
	for n, item := range versions {
		if n > 0 && item.Version == versions[n-1].Version {
			return 0, "", problem("The file has two of this name with the same version.")
		}
		var err error
		if inputs[n], err = contentsOf(item); err != nil {
			return 0, "", err
		}
	}
	last := inputs[len(inputs)-1]
	stored, found, err := existing[model.Playbook](i, last.Name)
	if err != nil {
		return 0, "", err
	}
	if !found {
		stored = model.Playbook{Name: last.Name, Description: last.Description, UserID: i.user.ID}
		if err := i.tx.Omit(clause.Associations).Create(&stored).Error; err != nil {
			return 0, "", err
		}
	}
	follows := false
	if found {
		var sources int64
		if err := i.tx.Model(&model.PlaybookSource{}).Where("playbook_id = ?", stored.ID).Count(&sources).Error; err != nil {
			return 0, "", err
		}
		follows = sources > 0
	}
	numbers := map[int]int{}
	equal := stored.Description == last.Description
	for n, input := range inputs {
		// This finds the latest version if several are the same.
		var same []int
		err := i.tx.Model(&model.PlaybookVersion{}).
			Where("playbook_id = ? AND content = ? AND entry = ? AND archive IS NOT DISTINCT FROM ?", stored.ID, input.Content, input.Entry, input.Archive).
			Order("version DESC").Limit(1).Pluck("version", &same).Error
		if err != nil {
			return 0, "", err
		}
		if len(same) > 0 {
			numbers[versions[n].Version] = same[0]
			// The latest one in the file must also be the latest one here.
			if n < len(inputs)-1 || same[0] == stored.Version {
				continue
			}
		}
		equal = false
		if found && !i.update {
			continue
		}
		if follows {
			return 0, "", problem("Yours follows a Git repository, so change it there or stop following it first.")
		}
		stored.Version++
		numbers[versions[n].Version] = stored.Version
		version := model.PlaybookVersion{
			PlaybookID: stored.ID, Version: stored.Version, Content: input.Content, Archive: input.Archive, Entry: input.Entry, UserID: i.user.ID,
		}
		if err := i.tx.Omit(clause.Associations).Create(&version).Error; err != nil {
			return 0, "", err
		}
	}
	i.versions[stored.ID] = numbers
	action := created
	if found {
		action = i.action(equal)
	}
	if action == updated || action == created {
		stored.Description = last.Description
		err = i.tx.Select("Description", "Version", "UpdatedAt").Updates(&stored).Error
	}
	return stored.ID, action, err
}

func (i *importer) storeJob(item Job) (uint, string, error) {
	item.Name, item.Description = strings.TrimSpace(item.Name), strings.TrimSpace(item.Description)
	item.complete()
	input, err := i.input(item)
	if err != nil {
		return 0, "", err
	}
	if message := input.Validate(); message != "" {
		return 0, "", problem(message)
	}
	if len(input.Steps) > 0 {
		message, err := runs.CheckSteps(i.ctx, i.tx, i.user, input.Steps, nil)
		if err != nil {
			return 0, "", err
		}
		if message != "" {
			return 0, "", problem(message)
		}
	}
	stored, found, err := existing[model.JobTemplate](i, item.Name)
	if err != nil {
		return 0, "", err
	}
	if err := i.checkChannels(input, stored); err != nil {
		return 0, "", err
	}
	if i.tower != nil && found {
		// The import doesn't take these over from Tower, so what someone chose here stays.
		input.Notify, input.Channels, input.Overlap = stored.Notify, stored.Channels, stored.Overlap
		if run := stored.Playbook; run != nil && run.Place == model.OnRunner && input.Playbook != nil && item.Playbook != nil {
			input.Playbook.Environment, item.Playbook.Environment = run.Environment, run.Environment
		}
	}
	next := stored
	// The file doesn't tell with whom the job is shared, so that stays as it is.
	input.Shared = stored.Shared
	input.Apply(&next)
	next.EditedByID = nil
	if !found {
		next.UserID = i.user.ID
		err := i.tx.Omit(clause.Associations).Create(&next).Error
		return next.ID, created, err
	}
	before, err := jobOf(stored, i)
	if err != nil {
		return 0, "", err
	}
	if i.tower != nil {
		item.Notify, item.Channels, item.Overlap = before.Notify, before.Channels, before.Overlap
	}
	action := i.action(same(before, item))
	if action == updated {
		err = i.tx.Select("Description", "Job", "Playbook", "Steps", "Survey", "Notify", "Channels", "Overlap", "EditedByID", "UpdatedAt").Updates(&next).Error
	}
	return stored.ID, action, err
}

// checkChannels refuses channels that this installation doesn't have.
func (i *importer) checkChannels(input savedJobs.Input, stored model.JobTemplate) error {
	for _, name := range input.Channels {
		if !slices.Contains(stored.Channels, name) && !i.notifier.Offers(i.user.Email, name) {
			return problemf("There is no notification channel called %s here. Add it to the configuration, or take it out of the file.", name)
		}
	}
	if message := i.notifier.Check(i.user.Email, input.Notify, input.Channels, input.Channels); message != "" {
		return problem(message)
	}
	return nil
}

// complete fills in what someone who writes a file by hand may leave out.
func (j *Job) complete() {
	if j.Notify == model.NotifyNever {
		j.Notify, j.Channels = "", nil
	}
	if j.Overlap == model.OverlapAllow {
		j.Overlap = ""
	}
	if j.Command != nil {
		command := *j.Command
		command.Client = cmp.Or(command.Client, "local")
		if command.Tgt != "" {
			command.TgtType = cmp.Or(command.TgtType, "glob")
		}
		j.Command = &command
	}
	if j.Playbook != nil {
		run := *j.Playbook
		run.Place, run.TgtType = cmp.Or(run.Place, model.OnMinions), cmp.Or(run.TgtType, "glob")
		j.Playbook = &run
	}
	j.Steps = slices.Clone(j.Steps)
	for n := range j.Steps {
		step := &j.Steps[n]
		step.TimeLimit = cmp.Or(step.TimeLimit, defaultTimeLimit)
		if step.Tgt != "" {
			step.TgtType = cmp.Or(step.TgtType, "glob")
		}
	}
}

// input replaces the names in a job with IDs.
func (i *importer) input(item Job) (savedJobs.Input, error) {
	input := savedJobs.Input{
		Name: item.Name, Description: item.Description, Notify: cmp.Or(item.Notify, model.NotifyNever), Channels: item.Channels,
		Overlap: cmp.Or(item.Overlap, model.OverlapAllow),
	}
	kinds := 0
	for _, set := range []bool{item.Command != nil, item.Playbook != nil, len(item.Steps) > 0} {
		if set {
			kinds++
		}
	}
	if kinds != 1 {
		return input, problem("It needs either a command, a playbook or steps.")
	}
	for _, question := range item.Survey {
		input.Survey = append(input.Survey, model.SurveyQuestion(question))
	}
	if item.Command != nil {
		input.Command = model.JobCommand(*item.Command)
		tgt, err := i.target(input.Command.Tgt, input.Command.TgtType)
		input.Command.Tgt = tgt
		return input, err
	}
	for _, step := range item.Steps {
		id, err := lookUp[model.JobTemplate](i, i.jobs, model.SharedJob, "saved job", step.Job)
		if err != nil {
			return input, err
		}
		tgt, err := i.target(step.Tgt, step.TgtType)
		if err != nil {
			return input, err
		}
		var after []model.StepAfter
		if step.After != nil {
			after = append([]model.StepAfter{}, *step.After...)
		}
		input.Steps = append(input.Steps, model.RolloutStep{
			JobID: id, Answers: step.Answers, Tgt: tgt, TgtType: step.TgtType, After: after, Any: step.Any, Wait: step.Wait, Approval: step.Approval, TimeLimit: step.TimeLimit,
			ApprovalTimeout: step.ApprovalTimeout, ApprovalByOther: step.ApprovalByOther,
		})
	}
	if item.Playbook == nil {
		return input, nil
	}
	run := *item.Playbook
	id, err := lookUp[model.Playbook](i, i.playbooks, model.SharedPlaybook, "playbook", run.Playbook)
	if err != nil {
		return input, err
	}
	job := model.PlaybookJob{
		PlaybookID: id, Place: run.Place, TgtType: run.TgtType, Groups: run.Groups, Variables: run.Variables,
		Tags: run.Tags, SkipTags: run.SkipTags, Limit: run.Limit, Check: run.Check, Diff: run.Diff, Forks: run.Forks, Verbosity: run.Verbosity, Environment: run.Environment,
		RestartSilent: run.RestartSilent, SSHFallback: run.SSHFallback,
	}
	if run.Version > 0 {
		if job.Version, err = i.version(id, run); err != nil {
			return input, err
		}
	}
	if job.Tgt, err = i.target(run.Tgt, run.TgtType); err != nil {
		return input, err
	}
	for _, name := range run.Credentials {
		id, err := lookUp[model.Credential](i, nil, model.SharedCredential, "credential", name)
		if err != nil {
			return input, err
		}
		job.Credentials = append(job.Credentials, id)
	}
	// The pages expect a list and a dictionary.
	if job.Groups == nil {
		job.Groups = []string{}
	}
	if job.Variables == nil {
		job.Variables = map[string]any{}
	}
	input.Playbook = &job
	return input, nil
}

// version finds the number that a version in the file has here.
func (i *importer) version(id uint, run Run) (int, error) {
	if numbers, ok := i.versions[id]; ok {
		if number, ok := numbers[run.Version]; ok {
			return number, nil
		}
		if i.update {
			return 0, problemf("The file has no version %d of the playbook %s.", run.Version, run.Playbook)
		}
		return 0, problemf("It needs version %d of the playbook %s from the file, but yours has the same name and other contents. Allow changes to add the version.", run.Version, run.Playbook)
	}
	var count int64
	err := i.tx.Model(&model.PlaybookVersion{}).Where("playbook_id = ? AND version = ?", id, run.Version).Count(&count).Error
	if err == nil && count == 0 {
		err = problemf("The playbook %s has no version %d here, and it isn't in the file.", run.Playbook, run.Version)
	}
	return run.Version, err
}

func (i *importer) target(tgt, tgtType string) (string, error) {
	if tgtType != model.TargetInventory || tgt == "" {
		return tgt, nil
	}
	id, err := lookUp[model.Inventory](i, i.inventories, model.SharedInventory, "inventory", tgt)
	return strconv.FormatUint(uint64(id), 10), err
}

// lookUp finds what a name means: something in the file, else something of the user, else something
// that is shared with the user.
func lookUp[T any](i *importer, known map[string]uint, kind, what, name string) (uint, error) {
	if id, found := known[name]; found {
		if id == 0 {
			return 0, errUnusable
		}
		return id, nil
	}
	for _, own := range []bool{true, false} {
		var ids []uint
		query := i.tx.Model(new(T)).Where("name = ?", name)
		if own {
			query = query.Where("user_id = ?", i.user.ID)
		} else {
			query = query.Where(teams.Visible(kind, i.user.ID))
		}
		if err := query.Limit(2).Pluck("id", &ids).Error; err != nil {
			return 0, err
		}
		switch len(ids) {
		case 1:
			return ids[0], nil
		case 2:
			return 0, problemf("There is more than one %s called %s.", what, name)
		}
	}
	if kind == model.SharedCredential {
		return 0, problemf("There is no credential called %s. Files don't hold credentials, so add it first.", name)
	}
	return 0, problemf("There is no %s called %s, neither in the file nor here.", what, name)
}

// These give the names of what a stored job uses, to compare it with the one in the file. Whatever
// is gone gets no name, so that the job counts as changed.

func (i *importer) job(id uint) (string, error) { return nameOf[model.JobTemplate](i, id) }

func (i *importer) inventory(id uint) (string, error) { return nameOf[model.Inventory](i, id) }

func (i *importer) credential(id uint) (string, error) { return nameOf[model.Credential](i, id) }

func (i *importer) playbook(id uint, version int) (string, int, error) {
	name, err := nameOf[model.Playbook](i, id)
	numbers, known := i.versions[id]
	if version == 0 || !known {
		return name, version, err
	}
	// Two versions in the file can be the same one here.
	for _, number := range slices.Sorted(maps.Keys(numbers)) {
		if numbers[number] == version {
			return name, number, err
		}
	}
	return "", 0, err
}

func nameOf[T any](i *importer, id uint) (string, error) {
	var found []string
	if err := i.tx.Model(new(T)).Where("id = ?", id).Pluck("name", &found).Error; err != nil || len(found) == 0 {
		return "", err
	}
	return found[0], nil
}
