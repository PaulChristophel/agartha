package playbooks

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	errConflict = errors.New("the playbook changed in the meantime")
	errFollows  = errors.New("the playbook follows a repository")
)

// Playbook describes a stored playbook without its contents.
type Playbook struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Shared      bool   `json:"shared"`
	// Teams that may use or edit it.
	Teams    []teams.Share `json:"teams"`
	Owner    string        `json:"owner"`
	Editable bool          `json:"editable"`
	// Manageable tells whether the caller may delete and share it.
	Manageable bool `json:"manageable"`
	// Source is the Git repository that it follows, or null.
	Source    *Source   `json:"source"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Detail is a playbook with one version of its contents.
type Detail struct {
	Playbook
	// AuthorID is who saved these contents, which can be someone else than the owner.
	AuthorID       uint   `json:"-"`
	OwnerID        uint   `json:"-"`
	ContentVersion int    `json:"content_version"`
	Content        string `json:"content"`
	// Archive is a zip file with the whole project, or empty for a single-file playbook.
	Archive []byte `json:"archive" swaggertype:"string" format:"base64"`
	// Entry is the path of the playbook in the archive.
	Entry    string   `json:"entry"`
	Entries  []string `json:"entries"`
	Files    []string `json:"files"`
	Checksum string   `json:"checksum"`
	// Groups lists the inventory groups and hosts that the plays name.
	Groups []string `json:"groups"`
	// Requirements lists the files whose contents must be installed before the playbook runs.
	Requirements []Requirement `json:"requirements"`
	Warnings     []string      `json:"warnings"`
}

// Version describes one version of a playbook.
type Version struct {
	Version int    `json:"version"`
	Author  string `json:"author"`
	// Commit is where it comes from, if the playbook followed a Git repository.
	Commit    string    `json:"commit"`
	CreatedAt time.Time `json:"created_at"`
}

// Input is what a client sends to create or change a playbook.
type Input struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Shared      bool   `json:"shared"`
	// Teams that may use or edit it. Without this list, they stay as they are.
	Teams *[]teams.Share `json:"teams"`
	// Content holds a single-file playbook. A project takes it from its archive.
	Content string `json:"content"`
	// Archive is a zip file with a whole project.
	Archive []byte `json:"archive" swaggertype:"string" format:"base64"`
	// Entry is the path of the playbook in the archive.
	Entry string `json:"entry"`
	// Changes holds new contents by path, to apply to the archive. Null deletes a file.
	Changes map[string]*string `json:"changes"`
	// Version is the latest version that the client knows. Only changes need it.
	Version int `json:"version"`
}

// ImportInput holds either an address to download or an uploaded zip file.
type ImportInput struct {
	// URL is the address of a playbook, a repository, or a folder in a repository.
	URL     string `json:"url" example:"https://github.com/owner/repository"`
	Archive []byte `json:"archive" swaggertype:"string" format:"base64"`
}

// Imported is a playbook or project that isn't stored yet. Archive is empty for a single file.
type Imported struct {
	Name     string   `json:"name"`
	Content  string   `json:"content"`
	Archive  []byte   `json:"archive" swaggertype:"string" format:"base64"`
	Entry    string   `json:"entry"`
	Entries  []string `json:"entries"`
	Files    []string `json:"files"`
	Warnings []string `json:"warnings"`
}

type handler struct {
	database *gorm.DB
	importer importer
	syncer   *Syncer
}

// list retrieves the caller's playbooks and the shared ones.
//
//	@Summary		List playbooks.
//	@Description	Returns the caller's own playbooks and those that other users share, ordered by name.
//	@Tags			Playbooks
//	@Produce		json
//	@Success		200	{array}		Playbook
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var stored []model.Playbook
	err := h.database.WithContext(c.Request.Context()).
		Preload("User").Preload("Source.User").
		Where(teams.Visible(model.SharedPlaybook, user.ID)).
		Order("lower(name), id").
		Find(&stored).Error
	if err != nil {
		fail(c, "list", err)
		return
	}
	ids := make([]uint, len(stored))
	for i, playbook := range stored {
		ids[i] = playbook.ID
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedPlaybook, ids...)
	if err != nil {
		fail(c, "list", err)
		return
	}
	playbooks := make([]Playbook, len(stored))
	for i, playbook := range stored {
		playbooks[i] = toPlaybook(playbook, access)
	}
	c.JSON(http.StatusOK, playbooks)
}

// detail retrieves a playbook with its contents.
//
//	@Summary		Get a playbook.
//	@Description	Returns a playbook with its latest contents, or with those of the requested version.
//	@Tags			Playbooks
//	@Produce		json
//	@Param			id		path		int	true	"Playbook ID"
//	@Param			version	query		int	false	"Version, the latest by default"
//	@Success		200		{object}	Detail
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks/{id} [get]
//	@Security		Bearer
func (h handler) detail(c *gin.Context) {
	_, playbook, access, ok := h.find(c)
	if !ok {
		return
	}
	number := playbook.Version
	if requested := c.Query("version"); requested != "" {
		var err error
		if number, err = strconv.Atoi(requested); err != nil {
			httputil.NewError(c, http.StatusNotFound, "Playbook version not found.")
			return
		}
	}
	var version model.PlaybookVersion
	err := h.database.WithContext(c.Request.Context()).
		Where("playbook_id = ? AND version = ?", playbook.ID, number).
		First(&version).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Playbook version not found.")
		return
	}
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(http.StatusOK, toDetail(playbook, version, access))
}

// versions lists the versions of a playbook.
//
//	@Summary		List the versions of a playbook.
//	@Description	Returns who saved each version and when, latest first.
//	@Tags			Playbooks
//	@Produce		json
//	@Param			id	path		int	true	"Playbook ID"
//	@Success		200	{array}		Version
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks/{id}/versions [get]
//	@Security		Bearer
func (h handler) versions(c *gin.Context) {
	_, playbook, _, ok := h.find(c)
	if !ok {
		return
	}
	var stored []model.PlaybookVersion
	err := h.database.WithContext(c.Request.Context()).
		Preload("User").
		Select("playbook_id", "version", "commit", "user_id", "created_at").
		Where("playbook_id = ?", playbook.ID).
		Order("version DESC").
		Find(&stored).Error
	if err != nil {
		fail(c, "load", err)
		return
	}
	versions := make([]Version, len(stored))
	for i, version := range stored {
		versions[i] = Version{Version: version.Version, Author: version.User.Username, Commit: version.Commit, CreatedAt: version.CreatedAt}
	}
	c.JSON(http.StatusOK, versions)
}

// create stores a playbook.
//
//	@Summary		Store a playbook.
//	@Description	Stores an Ansible playbook as version 1, either a single file or a project with roles and other files. It does not run the playbook.
//	@Tags			Playbooks
//	@Accept			json
//	@Produce		json
//	@Param			playbook	body		Input	true	"Playbook"
//	@Success		201			{object}	Detail
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedPlaybook)
	if err != nil {
		fail(c, "create", err)
		return
	}
	sharing, ok := access.ShareFrom(c, 0, user.ID, false, input.Shared, input.Teams)
	if !ok {
		return
	}
	audit.From(c).Describe("%s, version 1%s", input.Name, sharing.Note)
	playbook := model.Playbook{
		Name: input.Name, Description: input.Description, Shared: input.Shared, UserID: user.ID, Version: 1,
	}
	version := model.PlaybookVersion{
		Version: 1, Content: input.Content, Archive: input.Archive, Entry: input.Entry, UserID: user.ID,
	}
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("User", "Source").Create(&playbook).Error; err != nil {
			return err
		}
		if err := teams.Save(tx, model.SharedPlaybook, playbook.ID, sharing.Teams); err != nil {
			return err
		}
		version.PlaybookID = playbook.ID
		return tx.Omit("User", "Playbook").Create(&version).Error
	})
	if err != nil {
		fail(c, "create", err)
		return
	}
	playbook.User = user
	if access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedPlaybook, playbook.ID); err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(http.StatusCreated, toDetail(playbook, version, access))
}

// update changes a playbook.
//
//	@Summary		Change a playbook.
//	@Description	Stores changed contents as a new version. The owner can change a playbook, and so can teams with the edit role. Superusers can also change shared ones. Only the owner and superusers can change with whom it is shared. The request fails when the playbook has a newer version than the one given.
//	@Tags			Playbooks
//	@Accept			json
//	@Produce		json
//	@Param			id			path		int		true	"Playbook ID"
//	@Param			playbook	body		Input	true	"Playbook with the latest known version"
//	@Success		200			{object}	Detail
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		404			{object}	httputil.HTTPError404
//	@Failure		409			{object}	map[string]any
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, playbook, access, ok := h.find(c)
	if !ok {
		return
	}
	if !access.CanEdit(playbook.ID, playbook.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner and teams with the edit role can change this playbook.")
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	sharing, ok := access.ShareFrom(c, playbook.ID, playbook.UserID, playbook.Shared, input.Shared, input.Teams)
	if !ok {
		return
	}
	var version model.PlaybookVersion
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("playbook_id = ? AND version = ?", playbook.ID, playbook.Version).First(&version).Error; err != nil {
			return err
		}
		playbook.Name, playbook.Description, playbook.Shared = input.Name, input.Description, input.Shared
		changed := version.Content != input.Content || version.Entry != input.Entry || !bytes.Equal(version.Archive, input.Archive)
		if changed && playbook.Source != nil {
			return errFollows
		}
		if changed {
			playbook.Version++
		}
		result := tx.Model(&playbook).
			Where("version = ?", input.Version).
			Select("Name", "Description", "Shared", "Version", "UpdatedAt").
			Updates(&playbook)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errConflict
		}
		if sharing.Note != "" {
			if err := teams.Save(tx, model.SharedPlaybook, playbook.ID, sharing.Teams); err != nil {
				return err
			}
		}
		if !changed {
			return nil
		}
		version = model.PlaybookVersion{
			PlaybookID: playbook.ID, Version: playbook.Version,
			Content: input.Content, Archive: input.Archive, Entry: input.Entry, UserID: user.ID,
		}
		return tx.Omit("User", "Playbook").Create(&version).Error
	})
	if errors.Is(err, errFollows) {
		httputil.NewError(c, http.StatusBadRequest, "The playbook follows a Git repository, so change it there.")
		return
	}
	if errors.Is(err, errConflict) {
		httputil.NewError(c, http.StatusConflict, "Someone else saved a newer version. Reload the page to see it.")
		return
	}
	if err != nil {
		fail(c, "update", err)
		return
	}
	audit.From(c).Describe("%s, version %d%s", playbook.Name, playbook.Version, sharing.Note)
	if access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedPlaybook, playbook.ID); err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(http.StatusOK, toDetail(playbook, version, access))
}

// remove deletes a playbook.
//
//	@Summary		Delete a playbook.
//	@Description	Deletes a playbook with all versions. Only the owner can delete a playbook. Superusers can also delete shared ones.
//	@Tags			Playbooks
//	@Param			id	path	int	true	"Playbook ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/playbooks/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	_, playbook, access, ok := h.find(c)
	if !ok {
		return
	}
	if !access.CanManage(playbook.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner can delete this playbook.")
		return
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := teams.Remove(tx, model.SharedPlaybook, playbook.ID); err != nil {
			return err
		}
		return tx.Delete(&model.Playbook{}, playbook.ID).Error
	})
	if err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// importURL reads a playbook or project.
//
//	@Summary		Download or unpack a playbook.
//	@Description	Reads a playbook or a whole project from an allowed Git host or from an uploaded zip file. Returns it without storing it.
//	@Tags			Playbooks
//	@Accept			json
//	@Produce		json
//	@Param			source	body		ImportInput	true	"Address or zip file"
//	@Success		200		{object}	Imported
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Router			/api/v1/playbooks/import [post]
//	@Security		Bearer
func (h handler) importURL(c *gin.Context) {
	var input ImportInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2*maxUploadSize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("The file is larger than %d MB or the request is not valid JSON.", maxUploadSize>>20))
		return
	}
	if input.URL != "" {
		audit.From(c).Describe("%s", input.URL)
	} else {
		audit.From(c).Describe("Uploaded zip file")
	}
	var imported Imported
	var err error
	if len(input.Archive) > maxUploadSize {
		err = fmt.Errorf("the file is larger than %d MB", maxUploadSize>>20)
	} else if len(input.Archive) > 0 {
		imported, err = importProject("", input.Archive, "")
	} else {
		imported, err = h.importer.load(c.Request.Context(), input.URL)
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	c.JSON(http.StatusOK, imported)
}

// find loads the requested playbook. One that the caller can't see looks like a missing one.
func (h handler) find(c *gin.Context) (model.AuthUser, model.Playbook, teams.Access, bool) {
	var playbook model.Playbook
	var access teams.Access
	user, ok := currentUser(c)
	if !ok {
		return user, playbook, access, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).
			Preload("User").Preload("Source.User").
			Where(teams.Visible(model.SharedPlaybook, user.ID)).
			First(&playbook, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Playbook not found.")
		return user, playbook, access, false
	}
	if err == nil {
		access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedPlaybook, playbook.ID)
	}
	if err != nil {
		fail(c, "load", err)
		return user, playbook, access, false
	}
	audit.From(c).Describe("%s, version %d", playbook.Name, playbook.Version)
	return user, playbook, access, true
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

func bindInput(c *gin.Context) (Input, bool) {
	var input Input
	// JSON escapes can make the content several times larger.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4*maxContentSize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The playbook is too large or the request is not valid JSON.")
		return input, false
	}
	if problem := input.Validate(); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return input, false
	}
	return input, true
}

// Validate returns what is wrong with the playbook, or an empty text. It trims the texts and brings
// the archive of a project into the form in which it is stored.
func (input *Input) Validate() string {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if input.Name == "" {
		return "A name is required."
	}
	if utf8.RuneCountInString(input.Name) > 255 {
		return "The name can't be longer than 255 characters."
	}
	if err := input.normalize(); err != nil {
		return sentence(err)
	}
	return ""
}

// normalize checks the playbook and, for a project, stores its archive in a uniform way.
func (input *Input) normalize() error {
	if len(input.Archive) == 0 {
		input.Archive, input.Entry = nil, ""
		_, err := parse(input.Content)
		return err
	}
	files, err := readProject(input.Archive, false, "")
	if err != nil {
		return err
	}
	if err := files.apply(input.Changes); err != nil {
		return err
	}
	if input.Content, err = files.content(input.Entry); err != nil {
		return err
	}
	input.Archive, err = files.pack()
	return err
}

func toPlaybook(playbook model.Playbook, access teams.Access) Playbook {
	return Playbook{
		ID:          playbook.ID,
		Name:        playbook.Name,
		Description: playbook.Description,
		Shared:      playbook.Shared,
		Teams:       access.Shares(playbook.ID),
		Owner:       playbook.User.Username,
		Editable:    access.CanEdit(playbook.ID, playbook.UserID),
		Manageable:  access.CanManage(playbook.UserID),
		Version:     playbook.Version,
		Source:      toSource(playbook.Source),
		CreatedAt:   playbook.CreatedAt,
		UpdatedAt:   playbook.UpdatedAt,
	}
}

func toDetail(playbook model.Playbook, version model.PlaybookVersion, access teams.Access) Detail {
	detail := Detail{
		Playbook:       toPlaybook(playbook, access),
		AuthorID:       version.UserID,
		OwnerID:        playbook.UserID,
		ContentVersion: version.Version,
		Content:        version.Content,
		Archive:        version.Archive,
		Entry:          version.Entry,
		Entries:        []string{},
		Files:          []string{},
	}
	var files *project
	checksum := sha256.Sum256([]byte(version.Content))
	if len(version.Archive) > 0 {
		checksum = sha256.Sum256(version.Archive)
		var err error
		if files, err = readProject(version.Archive, false, ""); err != nil {
			logger.GetLogger().Error("Failed to read a stored project", zap.Uint("playbook", playbook.ID), zap.Error(err))
		} else {
			detail.Entries, detail.Files = files.entries(), files.names()
		}
	}
	detail.Checksum = hex.EncodeToString(checksum[:])
	found := analyze(version.Entry, version.Content, files)
	detail.Groups, detail.Requirements, detail.Warnings = found.groups, found.requirements, found.warnings
	return detail
}

// Load returns a version of a playbook that the user can see, or its latest one for version 0.
func Load(ctx context.Context, database *gorm.DB, user model.AuthUser, id uint, number int) (Detail, error) {
	var playbook model.Playbook
	err := database.WithContext(ctx).Preload("User").Where(teams.Visible(model.SharedPlaybook, user.ID)).First(&playbook, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Detail{}, errors.New("the playbook was deleted or isn't shared any more")
	}
	if err != nil {
		return Detail{}, fmt.Errorf("load the playbook: %w", err)
	}
	if number == 0 {
		number = playbook.Version
	}
	var version model.PlaybookVersion
	err = database.WithContext(ctx).Where("playbook_id = ? AND version = ?", playbook.ID, number).First(&version).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Detail{}, fmt.Errorf("the playbook has no version %d", number)
	}
	if err != nil {
		return Detail{}, fmt.Errorf("load the playbook: %w", err)
	}
	access, err := teams.Load(ctx, database, user, model.SharedPlaybook, playbook.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("load the playbook: %w", err)
	}
	return toDetail(playbook, version, access), nil
}

func sentence(err error) string {
	message := err.Error()
	return strings.ToUpper(message[:1]) + message[1:] + "."
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" playbooks", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" playbooks.")
}
