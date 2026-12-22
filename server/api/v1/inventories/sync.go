package inventories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/devices"
	"github.com/PaulChristophel/agartha/server/gitsource"
	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// What an inventory and the variables next to it may need.
	maxFiles     = 5000
	maxFilesSize = 4 << 20
	// maxListed is how many files the page offers, and maxTried how many the server tries to read.
	maxListed = 200
	maxTried  = 20
	// maxSource leaves room for the devices that a plugin found.
	maxSource = 4 << 20
)

// SourceInput chooses an Ansible inventory in a Git repository, or an inventory plugin of Ansible.
type SourceInput struct {
	PluginInput
	// URL starts with https:// or ssh://, or looks like git@host:path.
	URL string `json:"url" example:"https://github.com/owner/repository"`
	// Ref is a branch or a tag. Empty means the default branch.
	Ref string `json:"ref" example:"main"`
	// File is the path of the inventory. The folders group_vars and host_vars next to it are read too.
	File string `json:"file" example:"inventory/hosts"`
	// HostKey is what an SSH server must identify itself with, as looking it up returned it.
	HostKey string `json:"host_key"`
	// CredentialID is a Git access token of the credential store or, for SSH, an SSH private key.
	CredentialID *uint `json:"credential_id"`
	// KeepKeyFiles keeps the paths of SSH keys on the runner. Otherwise runs use keys from credentials.
	KeepKeyFiles bool `json:"keep_key_files"`
	// Automatic makes the server look for changes on its own.
	Automatic bool `json:"automatic"`
}

// Source is what a list of devices follows. Plugin is empty for a Git repository.
type Source struct {
	SourceInput
	Plugin string `json:"plugin"`
	Commit string `json:"commit"`
	// Error is why the last look failed, or empty.
	Error     string    `json:"error"`
	CheckedAt time.Time `json:"checked_at"`
	// User is who chose the source.
	User string `json:"user"`
}

// Repository is what a Git repository holds.
type Repository struct {
	URL string `json:"url"`
	Ref string `json:"ref"`
	// File is the inventory that was read, or empty if none was named and none looks like one.
	File string `json:"file"`
	// Files are those that may be inventories, the likely ones first.
	Files    []string          `json:"files"`
	Devices  *model.DeviceList `json:"devices"`
	Warnings []string          `json:"warnings"`
	// KeyFiles are the paths of SSH keys that the inventory names.
	KeyFiles []string `json:"key_files"`
	Commit   string   `json:"commit"`
	// Every is how many minutes pass between two looks for new commits, or 0 if that is turned off.
	Every int `json:"every"`
	// HostKey is what the server identified itself with, for SSH. Whoever chooses the repository must
	// check it, because it is trusted from then on.
	HostKey     string `json:"host_key"`
	Fingerprint string `json:"fingerprint"`
}

func toSource(source *model.InventorySource) *Source {
	if source == nil {
		return nil
	}
	return &Source{
		URL: source.URL, Ref: source.Ref, File: source.File, HostKey: source.HostKey,
		CredentialID: source.CredentialID, KeepKeyFiles: source.KeepKeyFiles, Automatic: source.Automatic,
		Config: source.Config, Runner: source.Runner, Credentials: source.Credentials, Keep: source.Keep, Minutes: source.Minutes,
		Plugin: source.Plugin, Commit: source.Commit, Error: source.Error, CheckedAt: source.CheckedAt, User: source.User.Username,
	}
}

// Syncer keeps lists of devices up to date with what they follow.
type Syncer struct {
	*gitsource.Follower
	Runs *runs.Service
}

// Run updates the lists that follow something automatically, until the context ends.
func (s *Syncer) Run(ctx context.Context) {
	id := func(source model.InventorySource) uint { return source.InventoryID }
	var following sync.WaitGroup
	if len(s.Client.Hosts) > 0 {
		following.Go(func() { gitsource.Run(ctx, s.Follower, "inventory_id", "plugin = ''", id, s.follow) })
	}
	// Plugins can take minutes, which must not hold up the repositories.
	following.Go(func() {
		gitsource.Run(ctx, s.Follower, "inventory_id", "plugin <> '' AND checked_at <= now() - minutes * interval '1 minute'", id, s.follow)
	})
	following.Wait()
}

func sentence(err error) string {
	text := err.Error()
	return strings.TrimSuffix(strings.ToUpper(text[:1])+text[1:], ".") + "."
}

// follow updates a list. The audit log only shows changes and new problems.
func (s *Syncer) follow(ctx context.Context, source model.InventorySource) {
	changed, err := s.update(ctx, source)
	s.record(ctx, source, changed, err)
}

// record writes the result of a sync to the audit log.
func (s *Syncer) record(ctx context.Context, source model.InventorySource, changed *contents, err error) {
	if ctx.Err() != nil || (err == nil && changed == nil) || (err != nil && sentence(err) == source.Error) {
		return
	}
	var inventory model.Inventory
	var user model.AuthUser
	database := s.Database.WithContext(ctx)
	if database.First(&inventory, source.InventoryID).Error != nil || database.First(&user, source.UserID).Error != nil {
		return
	}
	summary, status, reason := inventory.Name+" from "+origin(source), http.StatusOK, ""
	if err != nil {
		status, reason = http.StatusBadGateway, sentence(err)
	} else {
		summary = describe(inventory.Name, origin(source), *changed)
	}
	entry := audit.StartJob(ctx, s.Database, user, "inventory.sync", summary, nil)
	audit.FinishJob(context.WithoutCancel(ctx), s.Database, entry, status, reason, "")
}

// contents is what a commit of a repository holds.
type contents struct {
	list   model.DeviceList
	commit string
}

// origin names what a list follows.
func origin(source model.InventorySource) string {
	if source.Plugin != "" {
		return source.Plugin + " on " + source.Runner
	}
	return source.URL
}

func describe(name, address string, found contents) string {
	if found.commit == "" {
		return fmt.Sprintf("%s: %d devices from %s", name, len(found.list.Devices), address)
	}
	return fmt.Sprintf("%s: %d devices from %s, commit %.12s", name, len(found.list.Devices), address, found.commit)
}

// readList reads an inventory of a repository.
func readList(snapshot gitsource.Snapshot, file string, keepKeyFiles bool) (model.DeviceList, []string, error) {
	found, err := snapshot.Read("", func(name string) bool { return devices.Belongs(file, name) }, maxFiles, maxFilesSize)
	if err != nil {
		return model.DeviceList{}, nil, err
	}
	files := make(map[string][]byte, len(found.Files))
	for name, item := range found.Files {
		files[name] = item.Data
	}
	list, warnings, err := devices.ParseFiles(file, files)
	if err != nil {
		return list, warnings, err
	}
	if !keepKeyFiles {
		devices.RemoveKeyFiles(&list)
	}
	if problem := devices.Validate(&list); problem != "" {
		return list, warnings, errors.New(problem)
	}
	return list, warnings, nil
}

// load reads the repository with the rights of the user who chose it. It returns nothing if there is
// no new commit.
func (s *Syncer) load(ctx context.Context, source model.InventorySource) (*contents, error) {
	var user model.AuthUser
	if err := s.Database.WithContext(ctx).First(&user, source.UserID).Error; err != nil {
		return nil, fmt.Errorf("load the user: %w", err)
	}
	var inventory model.Inventory
	if err := s.Database.WithContext(ctx).First(&inventory, source.InventoryID).Error; err != nil {
		return nil, fmt.Errorf("load the inventory: %w", err)
	}
	access, err := teams.Load(ctx, s.Database, user, model.SharedInventory, inventory.ID)
	if err != nil {
		return nil, fmt.Errorf("load the inventory: %w", err)
	}
	if !user.IsActive || !access.CanEdit(inventory.ID, inventory.UserID) {
		return nil, fmt.Errorf("%s, who chose what the list follows, may not change this inventory any more", user.Username)
	}
	if source.Plugin != "" {
		return s.lookUp(ctx, user, source)
	}
	where := gitsource.Repository{URL: source.URL, Ref: source.Ref, HostKey: source.HostKey}
	if err := s.SignIn(ctx, user, source.CredentialID, &where); err != nil {
		return nil, err
	}
	if source.Commit != "" {
		if commit, err := s.Client.Head(ctx, where); err != nil || commit == source.Commit {
			return nil, err
		}
	}
	snapshot, err := s.Client.Fetch(ctx, where)
	if err != nil {
		return nil, err
	}
	list, _, err := readList(snapshot, source.File, source.KeepKeyFiles)
	if err != nil {
		return nil, err
	}
	return &contents{list: list, commit: snapshot.Commit}, nil
}

var errSourceChanged = errors.New("someone changed what the inventory follows in the meantime")

// update stores the devices of a new commit if they differ, and returns them then. The source
// remembers the result.
func (s *Syncer) update(ctx context.Context, source model.InventorySource) (*contents, error) {
	found, err := s.load(ctx, source)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	saving, cancel := context.WithTimeout(context.WithoutCancel(ctx), gitsource.SaveTimeout)
	defer cancel()
	if err != nil || found == nil {
		message := ""
		if err != nil {
			message = sentence(err)
		}
		columns := map[string]any{"error": message, "checked_at": time.Now()}
		if failed := sameSource(s.Database.WithContext(saving), source).UpdateColumns(columns).Error; failed != nil {
			s.Log.Error("Failed to store the result of a sync", zap.Uint("inventory", source.InventoryID), zap.Error(failed))
		}
		return nil, err
	}
	changed, err := s.store(saving, source, *found)
	if err != nil || !changed {
		return nil, err
	}
	return found, nil
}

// sameSource finds the source only if it is still the same.
func sameSource(tx *gorm.DB, source model.InventorySource) *gorm.DB {
	return tx.Model(&model.InventorySource{}).Where(
		"host_key = ? AND credential_id IS NOT DISTINCT FROM ? AND "+sameList("credentials")+" AND "+sameList("keep"),
		source.HostKey, source.CredentialID, listOf(source.Credentials), listOf(source.Keep),
	).Where(
		"inventory_id = ? AND url = ? AND ref = ? AND file = ? AND keep_key_files = ? AND config = ? AND runner = ? AND user_id = ?",
		source.InventoryID, source.URL, source.Ref, source.File, source.KeepKeyFiles, source.Config, source.Runner, source.UserID,
	)
}

// sameList compares a column with a list. Nothing is the same as an empty list.
func sameList(column string) string {
	return "COALESCE(NULLIF(" + column + ", 'null'), '[]') = CAST(? AS jsonb)"
}

func listOf[T any](values []T) string {
	encoded, err := json.Marshal(values)
	if err != nil || len(values) == 0 {
		return "[]"
	}
	return string(encoded)
}

// store keeps the trusted SSH keys of the devices, and reports whether anything else changed.
func (s *Syncer) store(ctx context.Context, source model.InventorySource, found contents) (bool, error) {
	changed := false
	err := s.Database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inventory model.Inventory
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&inventory, source.InventoryID).Error; err != nil {
			return err
		}
		result := sameSource(tx, source).UpdateColumns(map[string]any{"commit": found.commit, "error": "", "checked_at": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 || inventory.TgtType != model.TargetDevices {
			return errSourceChanged
		}
		if same(devices.WithoutTrust(&found.list), devices.WithoutTrust(inventory.Devices)) {
			return nil
		}
		changed = true
		devices.KeepTrust(&found.list, inventory.Devices)
		inventory.Devices, inventory.EditedByID = &found.list, nil
		if source.UserID != inventory.UserID {
			inventory.EditedByID = &source.UserID
		}
		return tx.Omit(clause.Associations).Select("Devices", "EditedByID", "UpdatedAt").Updates(&inventory).Error
	})
	return changed, err
}

func bindSource(c *gin.Context) (SourceInput, bool) {
	var input SourceInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSource)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The request is not valid JSON.")
		return input, false
	}
	if input.Config != "" {
		return input, true
	}
	address, ref, _, err := gitsource.SplitAddress(input.URL, input.Ref)
	input.URL, input.Ref, input.File = address, ref, strings.Trim(strings.TrimSpace(input.File), "/")
	if err == nil && input.File != "" && !gitsource.SafePath(input.File) {
		err = errors.New("the path of the file is not valid")
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return input, false
	}
	return input, true
}

// look reads the inventories of a repository.
//
//	@Summary		Read device lists of a Git repository.
//	@Description	Reads an Ansible inventory with the folders group_vars and host_vars next to it from an allowed host, without storing anything. If no file is named, it picks the first one that is an inventory. Passwords are left out. The caller must check the fingerprint of an SSH server.
//	@Tags			Inventories
//	@Accept			json
//	@Produce		json
//	@Param			source	body		SourceInput	true	"Repository; automatic has no effect here"
//	@Success		200		{object}	Repository
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Router			/api/v1/inventories/git [post]
//	@Security		Bearer
func (h handler) look(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	input, ok := bindSource(c)
	if !ok {
		return
	}
	audit.From(c).Describe("%s", input.URL)
	gitsource.MoreTime(c)
	where := gitsource.Repository{URL: input.URL, Ref: input.Ref, HostKey: input.HostKey, NewHost: true}
	err := h.syncer.SignIn(c.Request.Context(), user, input.CredentialID, &where)
	var snapshot gitsource.Snapshot
	if err == nil {
		snapshot, err = h.syncer.Client.Fetch(c.Request.Context(), where)
	}
	found := Repository{URL: input.URL, Ref: input.Ref, File: input.File, Warnings: []string{}, KeyFiles: []string{}}
	if err == nil {
		err = found.read(snapshot)
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	found.Commit, found.Every = snapshot.Commit, h.syncer.Minutes()
	found.HostKey, found.Fingerprint = snapshot.HostKey, gitsource.Fingerprint(snapshot.HostKey)
	c.JSON(http.StatusOK, found)
}

func (r *Repository) read(snapshot gitsource.Snapshot) error {
	names, err := snapshot.Names(devices.MayBeInventory)
	if err != nil {
		return err
	}
	slices.SortStableFunc(names, func(a, b string) int {
		rank := func(name string) int {
			if devices.Likely(name) {
				return 0
			}
			return 1
		}
		return rank(a) - rank(b)
	})
	r.Files = names[:min(len(names), maxListed)]
	tried := []string{r.File}
	if r.File == "" {
		tried = slices.DeleteFunc(slices.Clone(r.Files), func(name string) bool { return !devices.Likely(name) })
		tried = tried[:min(len(tried), maxTried)]
	}
	for _, name := range tried {
		list, warnings, err := readList(snapshot, name, true)
		if err != nil {
			if r.File != "" {
				return err
			}
			continue
		}
		r.File, r.Devices, r.Warnings, r.KeyFiles = name, &list, warnings, devices.KeyFiles(list)
		return nil
	}
	return nil
}

// setSource makes a list follow a repository.
//
//	@Summary		Follow a Git repository or an inventory plugin.
//	@Description	Reads the devices from the repository right away, and keeps following it. With config, the list follows an inventory plugin of Ansible instead, and takes the devices that a lookup found before from the request. While a list follows something, only its runner, its name, with whom it is shared and the trusted SSH keys can be changed here. Changes from the repository count as those of the caller, and the credential must stay usable for the caller.
//	@Tags			Inventories
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int			true	"Inventory ID"
//	@Param			source	body		SourceInput	true	"What to follow"
//	@Success		200		{object}	Inventory
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/{id}/source [put]
//	@Security		Bearer
func (h handler) setSource(c *gin.Context) {
	user, inventory, _, ok := h.findEditable(c)
	if !ok {
		return
	}
	input, ok := bindSource(c)
	if !ok {
		return
	}
	if input.Config != "" {
		h.setPlugin(c, user, inventory, input)
		return
	}
	audit.From(c).Describe("%s follows %s", inventory.Name, input.URL)
	hostKey, err := gitsource.CheckHostKey(input.URL, input.HostKey)
	switch {
	case err != nil:
	case inventory.TgtType != model.TargetDevices:
		err = errors.New("only lists of devices can follow a repository")
	case inventory.Smart != nil:
		err = errors.New("a smart list chooses its devices with its filter, so it can't follow anything")
	case input.File == "":
		err = errors.New("the path of the inventory is required")
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	gitsource.MoreTime(c)
	source := model.InventorySource{
		InventoryID: inventory.ID, URL: input.URL, Ref: input.Ref, File: input.File, HostKey: hostKey, CredentialID: input.CredentialID,
		KeepKeyFiles: input.KeepKeyFiles, Automatic: input.Automatic, UserID: user.ID, CheckedAt: time.Now(),
	}
	// A repository that can't be read isn't stored.
	found, err := h.syncer.load(c.Request.Context(), source)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	err = h.database.WithContext(c.Request.Context()).Omit("User").Clauses(clause.OnConflict{UpdateAll: true}).Create(&source).Error
	if err == nil {
		_, err = h.syncer.store(c.Request.Context(), source, *found)
	}
	if err != nil {
		fail(c, "update", err)
		return
	}
	h.get(c)
	audit.From(c).Describe("%s", describe(inventory.Name, input.URL, *found))
}

// syncSource looks for changes.
//
//	@Summary		Update a device list from what it follows.
//	@Description	Reads the devices again if there is a new commit, or runs the inventory plugin again. If the plugin takes long, the answer has the status 202, and the result arrives later. Devices with the same address keep their trusted SSH keys.
//	@Tags			Inventories
//	@Produce		json
//	@Param			id	path		int	true	"Inventory ID"
//	@Success		200	{object}	Inventory
//	@Success		202	{object}	Inventory
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/{id}/sync [post]
//	@Security		Bearer
func (h handler) syncSource(c *gin.Context) {
	_, inventory, _, ok := h.findEditable(c)
	if !ok {
		return
	}
	if inventory.Source == nil {
		httputil.NewError(c, http.StatusBadRequest, "The inventory follows nothing.")
		return
	}
	if inventory.Source.Plugin != "" {
		h.syncPlugin(c, inventory)
		return
	}
	gitsource.MoreTime(c)
	found, err := h.syncer.update(c.Request.Context(), *inventory.Source)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	h.get(c)
	if found != nil {
		audit.From(c).Describe("%s", describe(inventory.Name, inventory.Source.URL, *found))
	}
}

// removeSource stops following anything.
//
//	@Summary		Stop following a Git repository or an inventory plugin.
//	@Description	The list keeps its devices, and can be edited again.
//	@Tags			Inventories
//	@Produce		json
//	@Param			id	path		int	true	"Inventory ID"
//	@Success		200	{object}	Inventory
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/{id}/source [delete]
//	@Security		Bearer
func (h handler) removeSource(c *gin.Context) {
	_, inventory, _, ok := h.findEditable(c)
	if !ok {
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Delete(&model.InventorySource{}, inventory.ID).Error; err != nil {
		fail(c, "update", err)
		return
	}
	h.get(c)
}

// ErrFollows tells that the devices of an inventory can only be changed where they come from.
var ErrFollows = errors.New("the inventory follows a repository or a plugin")

// CheckFollowed refuses other devices for a list that follows something. It locks the list, so that
// a sync can't store new devices at the same time.
func CheckFollowed(tx *gorm.DB, next model.Inventory) error {
	var stored model.Inventory
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&stored, next.ID).Error; err != nil {
		return err
	}
	var sources int64
	if err := tx.Model(&model.InventorySource{}).Where("inventory_id = ?", next.ID).Count(&sources).Error; err != nil || sources == 0 {
		return err
	}
	if next.TgtType != stored.TgtType || !same(devices.WithoutTrust(next.Devices), devices.WithoutTrust(stored.Devices)) {
		return ErrFollows
	}
	return nil
}
