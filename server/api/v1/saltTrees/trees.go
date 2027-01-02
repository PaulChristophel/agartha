package saltTrees

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// maxArchive limits what every version takes in the database, compressed.
	maxArchive = 5 << 20
	// maxFile is for single files. Larger ones belong on a file server.
	maxFile = 2 << 20
	// maxRequest has room for 10 MB of files in base64.
	maxRequest = 16 << 20
	maxPillar  = 64 << 10
	// maxExpanded is how large pillar may get once its aliases are written out.
	maxExpanded = 512 << 10
	maxPatterns = 100
)

var (
	errConflict = errors.New("the files changed in the meantime")
	errTaken    = errors.New("the name is taken")
	errReserved = errors.New("the name belonged to someone else")
	errVersion  = errors.New("the version doesn't exist")
)

// saltenvPattern leaves out __env__, which stands for every environment in Salt.
var saltenvPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// namePattern has no dots, because they separate folders in the names of states.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Tree describes stored states or pillar without the files.
type Tree struct {
	ID   uint   `json:"id"`
	Kind string `json:"kind" enums:"states,pillar"`
	Name string `json:"name" example:"web"`
	// Saltenv is the environment of Salt that has the states or the pillar.
	Saltenv     string        `json:"saltenv" example:"base"`
	Description string        `json:"description"`
	Shared      bool          `json:"shared"`
	Teams       []teams.Share `json:"teams"`
	// Served tells whether the Salt master gets the latest version.
	Served bool `json:"served"`
	// Minions are the targets of the minions that get the pillar, or the states with each highstate. Each
	// is a compound matcher of Salt.
	Minions []string `json:"minions" example:"web*,G@os:Debian"`
	// Inventories are those whose minions get it too.
	Inventories []Inventory `json:"inventories"`
	Owner       string      `json:"owner"`
	Editable    bool        `json:"editable"`
	// Manageable tells whether the caller may delete and share it.
	Manageable bool      `json:"manageable"`
	Version    int       `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Detail is a tree with the files of one version.
type Detail struct {
	Tree
	ContentVersion int `json:"content_version"`
	// Archive is a zip file with all files.
	Archive []byte   `json:"archive" swaggertype:"string" format:"base64"`
	Files   []string `json:"files" example:"init.sls"`
}

// Version describes one version of a tree.
type Version struct {
	Version   int       `json:"version"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

// Input is what a client sends to create or change a tree.
type Input struct {
	// Kind, Name and Saltenv can't be changed later.
	Kind string `json:"kind" enums:"states,pillar"`
	Name string `json:"name" example:"web"`
	// Saltenv is base by default.
	Saltenv     string `json:"saltenv" example:"base"`
	Description string `json:"description"`
	Shared      bool   `json:"shared"`
	// Teams that may see or edit it. Without this list, they stay as they are.
	Teams  *[]teams.Share `json:"teams"`
	Served bool           `json:"served"`
	// Minions are compound matchers of Salt, such as an ID, a glob or G@os:Debian.
	Minions []string `json:"minions" example:"web*,G@os:Debian"`
	// Inventories are the IDs of saved inventories whose minions get it too. Without this list, they stay
	// as they are.
	Inventories *[]uint `json:"inventories" example:"4"`
	// Changes holds new text by path. Null deletes a file.
	Changes map[string]*string `json:"changes"`
	// Uploads holds new files by path in base64, for those that aren't text.
	Uploads map[string][]byte `json:"uploads" swaggertype:"object,string"`
	// From is the version that the changes apply to, or 0 for the latest.
	From int `json:"from"`
	// Version is the latest version that the client knows. Only changes need it.
	Version int `json:"version"`
}

type handler struct {
	database     *gorm.DB
	environments func() []string
}

// list retrieves the states or pillar that the caller can see.
//
//	@Summary		List states or pillar written in Agartha.
//	@Description	Returns the caller's own states or pillar and those that other users share, ordered by name.
//	@Tags			SaltTrees
//	@Produce		json
//	@Param			kind	query		string	true	"What to list"	Enums(states, pillar)
//	@Success		200		{array}		Tree
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_trees [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	kind := c.Query("kind")
	if !validKind(kind) {
		httputil.NewError(c, http.StatusBadRequest, "The kind must be states or pillar.")
		return
	}
	var stored []model.SaltTree
	err := h.database.WithContext(c.Request.Context()).Preload("User").
		Where(teams.Visible(model.SharedSaltTree, user.ID)).Where("kind = ?", kind).
		Order("name, saltenv").Find(&stored).Error
	if err != nil {
		fail(c, "list", err)
		return
	}
	ids := make([]uint, len(stored))
	for i, tree := range stored {
		ids[i] = tree.ID
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedSaltTree, ids...)
	if err != nil {
		fail(c, "list", err)
		return
	}
	inventories, err := inventoriesOf(h.database.WithContext(c.Request.Context()), stored...)
	if err != nil {
		fail(c, "list", err)
		return
	}
	trees := make([]Tree, len(stored))
	for i, tree := range stored {
		trees[i] = toTree(tree, access, inventories[tree.ID])
	}
	c.JSON(http.StatusOK, trees)
}

// detail retrieves states or pillar with the files.
//
//	@Summary		Get states or pillar written in Agartha.
//	@Description	Returns them with the latest files, or with those of the requested version.
//	@Tags			SaltTrees
//	@Produce		json
//	@Param			id		path		int	true	"ID"
//	@Param			version	query		int	false	"Version, the latest by default"
//	@Success		200		{object}	Detail
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_trees/{id} [get]
//	@Security		Bearer
func (h handler) detail(c *gin.Context) {
	_, tree, access, ok := h.find(c)
	if !ok {
		return
	}
	number := tree.Version
	if requested := c.Query("version"); requested != "" {
		var err error
		if number, err = strconv.Atoi(requested); err != nil {
			httputil.NewError(c, http.StatusNotFound, "Version not found.")
			return
		}
	}
	version, err := loadVersion(h.database.WithContext(c.Request.Context()), tree.ID, number)
	if errors.Is(err, errVersion) {
		httputil.NewError(c, http.StatusNotFound, "Version not found.")
		return
	}
	if err != nil {
		fail(c, "load", err)
		return
	}
	h.answer(c, http.StatusOK, tree, version, access)
}

// versions lists the versions of states or pillar.
//
//	@Summary		List the versions of states or pillar written in Agartha.
//	@Description	Returns who saved each version and when, latest first.
//	@Tags			SaltTrees
//	@Produce		json
//	@Param			id	path		int	true	"ID"
//	@Success		200	{array}		Version
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_trees/{id}/versions [get]
//	@Security		Bearer
func (h handler) versions(c *gin.Context) {
	_, tree, _, ok := h.find(c)
	if !ok {
		return
	}
	var stored []model.SaltTreeVersion
	err := h.database.WithContext(c.Request.Context()).Preload("User").
		Select("tree_id", "version", "user_id", "created_at").
		Where("tree_id = ?", tree.ID).Order("version DESC").Find(&stored).Error
	if err != nil {
		fail(c, "load", err)
		return
	}
	versions := make([]Version, len(stored))
	for i, version := range stored {
		versions[i] = Version{Version: version.Version, Author: version.User.Username, CreatedAt: version.CreatedAt}
	}
	c.JSON(http.StatusOK, versions)
}

// create stores states or pillar.
//
//	@Summary		Store states or pillar.
//	@Description	Stores a folder of Salt states with the files that they use, or pillar for some minions, as version 1. With served, the Salt master offers the states to all minions as agartha_states.NAME, or gives the pillar to the chosen minions under agartha_pillar:NAME, if it has the modules for that. Pillar is a single file named init.sls with plain YAML, because templates would run on the master. Minions are chosen with compound matchers of Salt and with inventories, which the caller's Salt permissions must cover. States with minions are part of their highstate, if the master has the module for that, which needs an init.sls and the right to run state.apply on them. States and pillar can be in any environment that salt.state_environments allows, and each can have some with the same name. A name that someone else used before can only be taken over by a superuser.
//	@Tags			SaltTrees
//	@Accept			json
//	@Produce		json
//	@Param			tree	body		Input	true	"States or pillar"
//	@Success		201		{object}	Detail
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		409		{object}	map[string]any
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_trees [post]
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
	if !validKind(input.Kind) {
		httputil.NewError(c, http.StatusBadRequest, "The kind must be states or pillar.")
		return
	}
	if !namePattern.MatchString(input.Name) {
		httputil.NewError(c, http.StatusBadRequest, "The name needs 1 to 64 lowercase letters, digits, - or _, and must start with a letter or digit.")
		return
	}
	if input.Saltenv == "" {
		input.Saltenv = "base"
	}
	if problem := h.checkSaltenv(input.Saltenv); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	if problem := checkMinions(input.Kind, input.Minions, nil, saltaccess.From(c)); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	var ids []uint
	if input.Inventories != nil {
		ids = *input.Inventories
	}
	inventories, problem, err := useInventories(c.Request.Context(), h.database, user, input.Kind, ids, nil, true, saltaccess.From(c))
	if err != nil {
		fail(c, "create", err)
		return
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	archive, err := build(input.Kind, nil, input, len(inventories) > 0)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	access, err := teams.Load(c.Request.Context(), h.database, user, model.SharedSaltTree)
	if err != nil {
		fail(c, "create", err)
		return
	}
	sharing, ok := access.ShareFrom(c, 0, user.ID, false, input.Shared, input.Teams)
	if !ok {
		return
	}
	tree := model.SaltTree{
		Kind: input.Kind, Name: input.Name, Saltenv: input.Saltenv, Description: input.Description, UserID: user.ID,
		Shared: input.Shared, Served: input.Served, Minions: input.Minions, Inventories: inventories,
		Version: 1, Checksum: checksum(archive),
	}
	version := model.SaltTreeVersion{Version: 1, Archive: archive, UserID: user.ID}
	audit.From(c).Describe("%s%s", describe(tree), sharing.Note)
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := claimName(tx, tree, user); err != nil {
			return err
		}
		if err := tx.Omit("User").Create(&tree).Error; err != nil {
			return err
		}
		if err := teams.Save(tx, model.SharedSaltTree, tree.ID, sharing.Teams); err != nil {
			return err
		}
		version.TreeID = tree.ID
		return tx.Omit("User", "Tree").Create(&version).Error
	})
	switch {
	case errors.Is(err, errTaken):
		httputil.NewError(c, http.StatusConflict, "This name is taken. Others may use it without sharing it with you.")
		return
	case errors.Is(err, errReserved):
		httputil.NewError(c, http.StatusConflict, "Someone else used this name before, and top files may still refer to it. Choose another name, or ask a superuser.")
		return
	case err != nil:
		fail(c, "create", err)
		return
	}
	tree.User = user
	if access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedSaltTree, tree.ID); err != nil {
		fail(c, "load", err)
		return
	}
	h.answer(c, http.StatusCreated, tree, version, access)
}

// claimName makes sure that nobody else had the name before. Otherwise, their states could be replaced
// where top files still name them.
func claimName(tx *gorm.DB, tree model.SaltTree, user model.AuthUser) error {
	claim := model.SaltTreeName{Kind: tree.Kind, Name: tree.Name, UserID: user.ID}
	// This also waits for others who want the same name now.
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&claim).Error; err != nil {
		return err
	}
	var used []string
	if err := tx.Model(&model.SaltTree{}).Where("kind = ? AND name = ?", tree.Kind, tree.Name).Pluck("saltenv", &used).Error; err != nil {
		return err
	}
	if slices.Contains(used, tree.Saltenv) {
		return errTaken
	}
	claims := tx.Model(&model.SaltTreeName{}).Where("kind = ? AND name = ?", tree.Kind, tree.Name)
	// Superusers can't take it over either while the owner has it in another environment.
	if !user.IsSuperuser || len(used) > 0 {
		claims = claims.Where("user_id = ?", user.ID)
	}
	result := claims.Update("user_id", user.ID)
	if result.Error == nil && result.RowsAffected == 0 {
		return errReserved
	}
	return result.Error
}

// update changes states or pillar.
//
//	@Summary		Change states or pillar written in Agartha.
//	@Description	Stores changed files as a new version, which the Salt master offers soon after if served is set. The owner can change them, and so can teams with the edit role and superusers. Changed files of states that are part of a highstate need the right to run state.apply on all of its minions. Only the owner and superusers can change with whom they are shared. The request fails when there is a newer version than the one given.
//	@Tags			SaltTrees
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int		true	"ID"
//	@Param			tree	body		Input	true	"States or pillar with the latest known version"
//	@Success		200		{object}	Detail
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		409		{object}	map[string]any
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_trees/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, tree, access, ok := h.find(c)
	if !ok {
		return
	}
	if !access.CanEdit(tree.ID, tree.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner and teams with the edit role can change this.")
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	if (input.Name != "" && input.Name != tree.Name) || (input.Kind != "" && input.Kind != tree.Kind) || (input.Saltenv != "" && input.Saltenv != tree.Saltenv) {
		httputil.NewError(c, http.StatusBadRequest, "The name and the environment can't be changed, because top files and other states may refer to it.")
		return
	}
	sharing, ok := access.ShareFrom(c, tree.ID, tree.UserID, tree.Shared, input.Shared, input.Teams)
	if !ok {
		return
	}
	database := h.database.WithContext(c.Request.Context())
	latest, err := loadVersion(database, tree.ID, tree.Version)
	from := latest
	if err == nil && input.From != 0 && input.From != tree.Version {
		from, err = loadVersion(database, tree.ID, input.From)
	}
	if errors.Is(err, errVersion) {
		httputil.NewError(c, http.StatusBadRequest, "The version to start from doesn't exist.")
		return
	}
	if err != nil {
		fail(c, "load", err)
		return
	}
	ids := make([]uint, len(tree.Inventories))
	for i, inventory := range tree.Inventories {
		ids[i] = inventory.ID
	}
	if input.Inventories != nil {
		ids = *input.Inventories
	}
	archive, err := build(tree.Kind, from.Archive, input, len(ids) > 0)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}

	changed := !bytes.Equal(archive, latest.Archive)
	before := tree.Minions
	// This runs on all of them with their next highstate, whoever chose them.
	all := tree.Kind == model.TreeStates && input.Served && (changed || !tree.Served)
	if all {
		before = nil
	}
	if problem := checkMinions(tree.Kind, input.Minions, before, saltaccess.From(c)); problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	inventories, problem, err := useInventories(c.Request.Context(), h.database, user, tree.Kind, ids, tree.Inventories, all, saltaccess.From(c))
	if err != nil {
		fail(c, "update", err)
		return
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	tree.Description, tree.Shared, tree.Served = input.Description, input.Shared, input.Served
	tree.Minions, tree.Inventories = input.Minions, inventories
	version := latest
	if changed {
		tree.Version++
		tree.Checksum = checksum(archive)
		version = model.SaltTreeVersion{TreeID: tree.ID, Version: tree.Version, Archive: archive, UserID: user.ID}
	}
	err = database.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&tree).Where("version = ?", input.Version).
			Select("Description", "Shared", "Served", "Minions", "Inventories", "Version", "Checksum", "UpdatedAt").Updates(&tree)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errConflict
		}
		if sharing.Note != "" {
			if err := teams.Save(tx, model.SharedSaltTree, tree.ID, sharing.Teams); err != nil {
				return err
			}
		}
		if !changed {
			return nil
		}
		return tx.Omit("User", "Tree").Create(&version).Error
	})
	if errors.Is(err, errConflict) {
		httputil.NewError(c, http.StatusConflict, "Someone else saved a newer version. Reload the page to see it.")
		return
	}
	if err != nil {
		fail(c, "update", err)
		return
	}
	audit.From(c).Describe("%s%s", describe(tree), sharing.Note)
	if access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedSaltTree, tree.ID); err != nil {
		fail(c, "load", err)
		return
	}
	h.answer(c, http.StatusOK, tree, version, access)
}

// remove deletes states or pillar.
//
//	@Summary		Delete states or pillar written in Agartha.
//	@Description	Deletes them with all versions, and the Salt master stops offering them. Only the owner and superusers can do that. The name stays reserved for the owner.
//	@Tags			SaltTrees
//	@Param			id	path	int	true	"ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/salt_trees/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	_, tree, access, ok := h.find(c)
	if !ok {
		return
	}
	if !access.CanManage(tree.UserID) {
		httputil.NewError(c, http.StatusForbidden, "Only the owner can delete this.")
		return
	}
	err := h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := teams.Remove(tx, model.SharedSaltTree, tree.ID); err != nil {
			return err
		}
		return tx.Delete(&model.SaltTree{}, tree.ID).Error
	})
	if err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// find loads the requested tree. One that the caller can't see looks like a missing one.
func (h handler) find(c *gin.Context) (model.AuthUser, model.SaltTree, teams.Access, bool) {
	var tree model.SaltTree
	var access teams.Access
	user, ok := currentUser(c)
	if !ok {
		return user, tree, access, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err == nil {
		err = h.database.WithContext(c.Request.Context()).Preload("User").
			Where(teams.Visible(model.SharedSaltTree, user.ID)).First(&tree, id).Error
	} else {
		err = gorm.ErrRecordNotFound
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Not found. It may have been deleted, or isn't shared with you any more.")
		return user, tree, access, false
	}
	if err == nil {
		access, err = teams.Load(c.Request.Context(), h.database, user, model.SharedSaltTree, tree.ID)
	}
	if err != nil {
		fail(c, "load", err)
		return user, tree, access, false
	}
	audit.From(c).Describe("%s", describe(tree))
	return user, tree, access, true
}

func checksum(archive []byte) string {
	sum := sha256.Sum256(archive)
	return hex.EncodeToString(sum[:])
}

func loadVersion(database *gorm.DB, tree uint, number int) (model.SaltTreeVersion, error) {
	var version model.SaltTreeVersion
	err := database.Where("tree_id = ? AND version = ?", tree, number).First(&version).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = errVersion
	}
	return version, err
}

func (h handler) answer(c *gin.Context, status int, tree model.SaltTree, version model.SaltTreeVersion, access teams.Access) {
	files, err := playbooks.Unpack(version.Archive)
	if err != nil {
		fail(c, "read", err)
		return
	}
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = file.Path
	}
	inventories, err := inventoriesOf(h.database.WithContext(c.Request.Context()), tree)
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(status, Detail{Tree: toTree(tree, access, inventories[tree.ID]), ContentVersion: version.Version, Archive: version.Archive, Files: names})
}

// describe tells the audit log what something is and whether the master gets it.
func describe(tree model.SaltTree) string {
	text := fmt.Sprintf("%s %s in %s, version %d", tree.Kind, tree.Name, tree.Saltenv, tree.Version)
	targets := slices.Clone(tree.Minions)
	for _, inventory := range tree.Inventories {
		targets = append(targets, fmt.Sprintf("the inventory %s (%s: %s)", inventory.Name, inventory.TgtType, inventory.Tgt))
	}
	switch {
	case !tree.Served:
		return text + ", not offered to Salt"
	case tree.Kind == model.TreePillar:
		if len(targets) == 0 {
			return text + ", for no minions"
		}
		return text + ", for " + strings.Join(targets, ", ")
	case len(targets) > 0:
		return text + ", in the highstate of " + strings.Join(targets, ", ")
	}
	return text + ", offered to Salt"
}

func toTree(tree model.SaltTree, access teams.Access, inventories []Inventory) Tree {
	return Tree{
		ID: tree.ID, Kind: tree.Kind, Name: tree.Name, Saltenv: tree.Saltenv, Description: tree.Description, Shared: tree.Shared,
		Teams: access.Shares(tree.ID), Served: tree.Served, Minions: append([]string{}, tree.Minions...), Inventories: inventories,
		Owner: tree.User.Username, Editable: access.CanEdit(tree.ID, tree.UserID), Manageable: access.CanManage(tree.UserID),
		Version: tree.Version, CreatedAt: tree.CreatedAt, UpdatedAt: tree.UpdatedAt,
	}
}

func bindInput(c *gin.Context) (Input, bool) {
	var input Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequest)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The files are too large or the request is not valid JSON.")
		return input, false
	}
	input.Description = strings.TrimSpace(input.Description)
	minions := []string{}
	for _, pattern := range input.Minions {
		if pattern = strings.Join(strings.Fields(pattern), " "); pattern != "" && !slices.Contains(minions, pattern) {
			minions = append(minions, pattern)
		}
	}
	input.Minions = minions
	return input, true
}

func validKind(kind string) bool { return kind == model.TreeStates || kind == model.TreePillar }

// checkSaltenv returns what is wrong with an environment, or an empty text.
func (h handler) checkSaltenv(saltenv string) string {
	if !saltenvPattern.MatchString(saltenv) {
		return "The environment needs 1 to 64 letters, digits, - or _, and must start with a letter or digit."
	}
	if allowed := h.environments(); len(allowed) > 0 && !slices.Contains(allowed, saltenv) {
		return fmt.Sprintf("States and pillar can't be in the environment %s here. Choose one of these: %s.", saltenv, strings.Join(allowed, ", "))
	}
	return ""
}

// build makes the archive of a new version and checks it. States with a target need an init.sls.
func build(kind string, archive []byte, input Input, inventories bool) ([]byte, error) {
	changes := maps.Clone(input.Changes)
	if changes == nil {
		changes = map[string]*string{}
	}
	for name, data := range input.Uploads {
		changes[name] = new(string(data))
	}
	for name, content := range changes {
		if content != nil && len(*content) > maxFile {
			return nil, fmt.Errorf("%s is larger than %d MB", name, maxFile>>20)
		}
	}
	archive, err := playbooks.Change(archive, changes)
	if err != nil {
		return nil, err
	}
	if len(archive) > maxArchive {
		return nil, fmt.Errorf("the files take %d KB compressed, and at most %d KB are possible", (len(archive)+1023)>>10, maxArchive>>10)
	}
	files, err := playbooks.Unpack(archive)
	if err != nil {
		return nil, errors.New("add at least one file")
	}
	if kind == model.TreePillar {
		if len(files) != 1 || files[0].Path != model.PillarFile {
			return nil, fmt.Errorf("pillar must be a single file named %s", model.PillarFile)
		}
		if len(files[0].Base64) > 0 {
			return nil, errors.New("the pillar must be text in UTF-8")
		}
		return archive, checkPillar(files[0].Content)
	}
	if (inventories || len(input.Minions) > 0) && !slices.ContainsFunc(files, func(file playbooks.File) bool { return file.Path == "init.sls" }) {
		return nil, errors.New("states need an init.sls to be part of a highstate")
	}
	return archive, nil
}

// checkPillar makes sure that the master can read the pillar. It reads plain YAML, without the
// renderers of Salt, because templates could run commands on the master.
func checkPillar(content string) error {
	if len(content) > maxPillar {
		return fmt.Errorf("the pillar is larger than %d KB", maxPillar>>10)
	}
	if !utf8.ValidString(content) {
		return errors.New("the pillar must be text in UTF-8")
	}
	var data, more any
	decoder := yaml.NewDecoder(strings.NewReader(content))
	err := decoder.Decode(&data)
	if err != nil && !errors.Is(err, io.EOF) {
		if strings.HasPrefix(content, "#!") || strings.Contains(content, "{%") || strings.Contains(content, "{{") {
			return errors.New("the pillar must be plain YAML. Templates don't work here, because they would run on the Salt master")
		}
		return fmt.Errorf("the pillar is not valid YAML: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if strings.HasPrefix(content, "#!") {
		return errors.New("the pillar must be plain YAML. Renderers such as #!py don't work here, because they would run on the Salt master")
	}
	switch data.(type) {
	case map[string]any, map[any]any:
	default:
		return errors.New("the pillar must be a YAML mapping, such as port: 8080")
	}
	if !errors.Is(decoder.Decode(&more), io.EOF) {
		return errors.New("the pillar must be a single YAML document")
	}
	if left := maxExpanded; !fits(data, &left) {
		return fmt.Errorf("the pillar is larger than %d KB with its aliases", maxExpanded>>10)
	}
	return nil
}

// fits takes the size of a value from what is left, and stops when nothing is.
func fits(value any, left *int) bool {
	*left--
	switch value := value.(type) {
	case string:
		*left -= len(value)
	case []any:
		for _, item := range value {
			if !fits(item, left) {
				return false
			}
		}
	case map[string]any:
		for key, item := range value {
			if *left -= len(key); !fits(item, left) {
				return false
			}
		}
	case map[any]any:
		for key, item := range value {
			if !fits(key, left) || !fits(item, left) {
				return false
			}
		}
	}
	return *left >= 0
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" states or pillar", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" states or pillar.")
}
