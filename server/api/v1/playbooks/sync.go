package playbooks

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/gitsource"
	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Source is the Git repository that a playbook follows.
type Source struct {
	SourceInput
	// Commit is what the latest version comes from.
	Commit string `json:"commit"`
	// Error is why the last look at the repository failed, or empty.
	Error     string    `json:"error"`
	CheckedAt time.Time `json:"checked_at"`
	// User is who chose the repository. That user is the author of the versions from it.
	User string `json:"user"`
}

// SourceInput chooses a Git repository.
type SourceInput struct {
	// URL starts with https:// or ssh://, or looks like git@host:path.
	URL string `json:"url" example:"https://github.com/owner/repository"`
	// Ref is a branch or a tag. Empty means the default branch.
	Ref string `json:"ref" example:"main"`
	// Folder limits the project to a part of the repository.
	Folder string `json:"folder"`
	// Entry is the path of the playbook in the folder.
	Entry string `json:"entry" example:"site.yml"`
	// HostKey is what an SSH server must identify itself with, as looking it up returned it.
	HostKey string `json:"host_key"`
	// CredentialID is a Git access token of the credential store or, for SSH, an SSH private key.
	CredentialID *uint `json:"credential_id"`
	// Automatic makes the server look for new commits on its own.
	Automatic bool `json:"automatic"`
}

func toSource(source *model.PlaybookSource) *Source {
	if source == nil {
		return nil
	}
	return &Source{
		URL: source.URL, Ref: source.Ref, Folder: source.Folder, Entry: source.Entry,
		HostKey: source.HostKey, CredentialID: source.CredentialID, Automatic: source.Automatic,
		Commit: source.Commit, Error: source.Error, CheckedAt: source.CheckedAt, User: source.User.Username,
	}
}

// Syncer keeps playbooks up to date with their Git repositories.
type Syncer struct {
	*gitsource.Follower
	importer importer
}

// NewSyncer creates the service. Only Run looks at repositories on its own.
func NewSyncer(follower *gitsource.Follower) *Syncer {
	return &Syncer{Follower: follower, importer: newImporter(follower.Client.Hosts)}
}

// Run updates the playbooks that follow their repository automatically, until the context ends.
func (s *Syncer) Run(ctx context.Context) {
	if len(s.Client.Hosts) == 0 {
		return
	}
	gitsource.Run(ctx, s.Follower, "playbook_id", "", func(source model.PlaybookSource) uint { return source.PlaybookID }, s.follow)
}

// follow updates a playbook. The audit log only shows new versions and new problems.
func (s *Syncer) follow(ctx context.Context, source model.PlaybookSource) {
	changed, err := s.update(ctx, source)
	if ctx.Err() != nil || (err == nil && changed == nil) || (err != nil && sentence(err) == source.Error) {
		return
	}
	var playbook model.Playbook
	var user model.AuthUser
	if s.Database.WithContext(ctx).First(&playbook, source.PlaybookID).Error != nil || s.Database.WithContext(ctx).First(&user, source.UserID).Error != nil {
		return
	}
	summary, status, reason := playbook.Name+" from "+source.URL, http.StatusOK, ""
	if err != nil {
		status, reason = http.StatusBadGateway, sentence(err)
	} else {
		summary = fmt.Sprintf("%s, version %d from %s, commit %.12s", playbook.Name, changed.Version, source.URL, changed.Commit)
	}
	entry := audit.StartJob(ctx, s.Database, user, "playbook.sync", summary, nil)
	audit.FinishJob(context.WithoutCancel(ctx), s.Database, entry, status, reason, "")
}

// filesOf keeps the files that a playbook can use.
func filesOf(snapshot gitsource.Snapshot, folder string) (*project, error) {
	found, err := snapshot.Read(folder, func(name string) bool { return !ignored(name) }, maxProjectFiles, maxProjectSize)
	if err != nil {
		return nil, err
	}
	if len(found.Files) == 0 {
		return nil, errors.New("the repository holds no files in that folder")
	}
	result := &project{files: map[string]projectFile{}}
	for name, file := range found.Files {
		result.files[name] = projectFile{data: file.Data, executable: file.Executable}
	}
	if found.Links > 0 {
		result.warnings = append(result.warnings, fmt.Sprintf("Left out %d symbolic links, which projects can't hold.", found.Links))
	}
	if found.Modules > 0 {
		result.warnings = append(result.warnings, fmt.Sprintf("Left out %d Git submodules.", found.Modules))
	}
	return result, nil
}

var errSourceChanged = errors.New("someone changed the repository of the playbook in the meantime")

// update stores the current files of a repository as a new version, if they differ. It returns that
// version, or nil. The source remembers the result.
func (s *Syncer) update(ctx context.Context, source model.PlaybookSource) (*model.PlaybookVersion, error) {
	version, err := s.load(ctx, source)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	saving, cancel := context.WithTimeout(context.WithoutCancel(ctx), gitsource.SaveTimeout)
	defer cancel()
	if err != nil {
		s.remember(saving, source, map[string]any{"error": sentence(err), "checked_at": time.Now()})
		return nil, err
	}
	if version == nil {
		s.remember(saving, source, map[string]any{"error": "", "checked_at": time.Now()})
		return nil, nil
	}
	return s.store(saving, source, version)
}

func (s *Syncer) store(ctx context.Context, source model.PlaybookSource, version *model.PlaybookVersion) (*model.PlaybookVersion, error) {
	err := s.Database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var playbook model.Playbook
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&playbook, source.PlaybookID).Error; err != nil {
			return err
		}
		result := same(tx, source).UpdateColumns(map[string]any{"commit": version.Commit, "error": "", "checked_at": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errSourceChanged
		}
		var latest model.PlaybookVersion
		if err := tx.Where("playbook_id = ? AND version = ?", playbook.ID, playbook.Version).First(&latest).Error; err != nil {
			return err
		}
		if latest.Entry == version.Entry && bytes.Equal(latest.Archive, version.Archive) {
			commit := version.Commit
			version = nil
			if latest.Commit != "" {
				return nil
			}
			// Such as the version that a new playbook starts with.
			return tx.Model(&model.PlaybookVersion{}).Where("playbook_id = ? AND version = ?", playbook.ID, playbook.Version).UpdateColumn("commit", commit).Error
		}
		playbook.Version++
		version.PlaybookID, version.Version = playbook.ID, playbook.Version
		if err := tx.Omit("User", "Playbook").Create(version).Error; err != nil {
			return err
		}
		return tx.Model(&playbook).Select("Version", "UpdatedAt").Updates(&playbook).Error
	})
	if err != nil {
		return nil, err
	}
	return version, nil
}

// same finds the source only if it still names the same repository.
func same(tx *gorm.DB, source model.PlaybookSource) *gorm.DB {
	return tx.Model(&model.PlaybookSource{}).Where(
		"playbook_id = ? AND url = ? AND ref = ? AND folder = ? AND entry = ? AND user_id = ?",
		source.PlaybookID, source.URL, source.Ref, source.Folder, source.Entry, source.UserID,
	)
}

func (s *Syncer) remember(ctx context.Context, source model.PlaybookSource, columns map[string]any) {
	if err := same(s.Database.WithContext(ctx), source).UpdateColumns(columns).Error; err != nil {
		s.Log.Error("Failed to store the result of a sync", zap.Uint("playbook", source.PlaybookID), zap.Error(err))
	}
}

// load reads the repository with the rights of the user who chose it. It returns nothing if there
// is no new commit.
func (s *Syncer) load(ctx context.Context, source model.PlaybookSource) (*model.PlaybookVersion, error) {
	var user model.AuthUser
	if err := s.Database.WithContext(ctx).First(&user, source.UserID).Error; err != nil {
		return nil, fmt.Errorf("load the user: %w", err)
	}
	var playbook model.Playbook
	if err := s.Database.WithContext(ctx).First(&playbook, source.PlaybookID).Error; err != nil {
		return nil, fmt.Errorf("load the playbook: %w", err)
	}
	access, err := teams.Load(ctx, s.Database, user, model.SharedPlaybook, playbook.ID)
	if err != nil {
		return nil, fmt.Errorf("load the playbook: %w", err)
	}
	if !user.IsActive || !access.CanEdit(playbook.ID, playbook.UserID) {
		return nil, fmt.Errorf("%s, who chose the repository, may not change this playbook any more", user.Username)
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
	files, err := filesOf(snapshot, source.Folder)
	if err != nil {
		return nil, err
	}
	version := &model.PlaybookVersion{Entry: source.Entry, UserID: user.ID, Commit: snapshot.Commit}
	if version.Content, err = files.content(source.Entry); err != nil {
		if _, found := files.files[source.Entry]; !found {
			err = fmt.Errorf("the repository has no file %q in that folder", source.Entry)
		}
		return nil, err
	}
	if version.Archive, err = files.pack(); err != nil {
		return nil, err
	}
	return version, nil
}

// look reads a repository.
//
//	@Summary		Read a Git repository.
//	@Description	Reads the files of a branch or tag from an allowed host, with an access token or SSH key of the credential store. The caller must check the fingerprint of an SSH server. Returns the playbooks in it without storing anything.
//	@Tags			Playbooks
//	@Accept			json
//	@Produce		json
//	@Param			source	body		SourceInput	true	"Repository; entry and automatic have no effect here"
//	@Success		200		{object}	Repository
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Router			/api/v1/playbooks/git [post]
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
	var files *project
	if err == nil {
		files, err = filesOf(snapshot, input.Folder)
	}
	var imported Imported
	if err == nil {
		imported, err = files.imported(gitsource.Name(input.URL, input.Folder))
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	c.JSON(http.StatusOK, Repository{Imported: imported, URL: input.URL, Ref: input.Ref, Folder: input.Folder, Commit: snapshot.Commit, Every: h.syncer.Minutes(),
		HostKey: snapshot.HostKey, Fingerprint: gitsource.Fingerprint(snapshot.HostKey),
	})
}

// Repository is what a Git repository holds. The address, branch and folder are as they get stored.
type Repository struct {
	Imported
	URL    string `json:"url"`
	Ref    string `json:"ref"`
	Folder string `json:"folder"`
	Commit string `json:"commit"`
	// Every is how many minutes pass between two looks for new commits, or 0 if that is turned off.
	Every int `json:"every"`
	// HostKey is what the server identified itself with, for SSH. Whoever chooses the repository must
	// check it, because it is trusted from then on.
	HostKey     string `json:"host_key"`
	Fingerprint string `json:"fingerprint"`
}

func bindSource(c *gin.Context) (SourceInput, bool) {
	var input SourceInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	err := c.ShouldBindJSON(&input)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The request is not valid JSON.")
		return input, false
	}
	address, ref, folder, err := gitsource.SplitAddress(input.URL, input.Ref)
	input.URL, input.Ref, input.Folder = address, ref, cmp.Or(strings.Trim(strings.TrimSpace(input.Folder), "/"), folder)
	if err == nil && input.Folder != "" && !gitsource.SafePath(input.Folder) {
		err = errors.New("the folder is not valid")
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return input, false
	}
	return input, true
}

// setSource makes a playbook follow a repository.
//
//	@Summary		Follow a Git repository.
//	@Description	Reads the repository right away, stores its files as a new version if they differ, and keeps following it. While a playbook follows a repository, its contents can't be edited here. The caller becomes the author of the versions from it, and the access token must stay usable for the caller.
//	@Tags			Playbooks
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int			true	"Playbook ID"
//	@Param			source	body		SourceInput	true	"Repository"
//	@Success		200		{object}	Detail
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks/{id}/source [put]
//	@Security		Bearer
func (h handler) setSource(c *gin.Context) {
	user, playbook, ok := h.findEditable(c)
	if !ok {
		return
	}
	input, ok := bindSource(c)
	if !ok {
		return
	}
	audit.From(c).Describe("%s follows %s", playbook.Name, input.URL)
	hostKey, err := gitsource.CheckHostKey(input.URL, input.HostKey)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	gitsource.MoreTime(c)
	source := model.PlaybookSource{
		PlaybookID: playbook.ID, URL: input.URL, Ref: input.Ref, Folder: input.Folder, Entry: input.Entry,
		HostKey: hostKey, CredentialID: input.CredentialID, Automatic: input.Automatic, UserID: user.ID, CheckedAt: time.Now(),
	}
	// A repository that can't be read isn't stored.
	version, err := h.syncer.load(c.Request.Context(), source)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	err = h.database.WithContext(c.Request.Context()).Omit("User").Clauses(clause.OnConflict{UpdateAll: true}).Create(&source).Error
	if err != nil {
		fail(c, "update", err)
		return
	}
	if _, err := h.syncer.store(c.Request.Context(), source, version); err != nil {
		fail(c, "update", err)
		return
	}
	h.detail(c)
	audit.From(c).Describe("%s follows %s", playbook.Name, input.URL)
}

// syncSource looks for new commits.
//
//	@Summary		Update a playbook from its Git repository.
//	@Description	Stores the files as a new version if there is a new commit that changes them.
//	@Tags			Playbooks
//	@Produce		json
//	@Param			id	path		int	true	"Playbook ID"
//	@Success		200	{object}	Detail
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks/{id}/sync [post]
//	@Security		Bearer
func (h handler) syncSource(c *gin.Context) {
	_, playbook, ok := h.findEditable(c)
	if !ok {
		return
	}
	if playbook.Source == nil {
		httputil.NewError(c, http.StatusBadRequest, "The playbook follows no repository.")
		return
	}
	gitsource.MoreTime(c)
	source := *playbook.Source
	version, err := h.syncer.update(c.Request.Context(), source)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	h.detail(c)
	if version != nil {
		audit.From(c).Describe("%s, version %d from %s, commit %.12s", playbook.Name, version.Version, source.URL, version.Commit)
	}
}

// removeSource stops following a repository.
//
//	@Summary		Stop following a Git repository.
//	@Description	The playbook keeps its contents and versions, and can be edited again.
//	@Tags			Playbooks
//	@Produce		json
//	@Param			id	path		int	true	"Playbook ID"
//	@Success		200	{object}	Detail
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks/{id}/source [delete]
//	@Security		Bearer
func (h handler) removeSource(c *gin.Context) {
	_, playbook, ok := h.findEditable(c)
	if !ok {
		return
	}
	if err := h.database.WithContext(c.Request.Context()).Delete(&model.PlaybookSource{}, playbook.ID).Error; err != nil {
		fail(c, "update", err)
		return
	}
	h.detail(c)
}

func (h handler) findEditable(c *gin.Context) (model.AuthUser, model.Playbook, bool) {
	user, playbook, access, ok := h.find(c)
	if ok && !access.CanEdit(playbook.ID, playbook.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner and teams with the edit role can change this playbook.")
		ok = false
	}
	return user, playbook, ok
}
