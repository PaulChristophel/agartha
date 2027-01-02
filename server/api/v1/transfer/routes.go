package transfer

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/devices"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const maxBodySize = 32 << 20

// Input is a file to import.
type Input struct {
	// Content is the text of the file, as YAML or JSON.
	Content string `json:"content"`
	// Update changes what the caller already has under the same names. Otherwise it stays as it is.
	Update bool `json:"update"`
	// Check only tells what would happen.
	Check bool `json:"check"`
	// Runner is the ID of the minion from which Ansible reaches the hosts of an export of Tower. Lists
	// that exist keep their own. With check, it can be missing.
	Runner string `json:"runner" example:"runner1"`
}

// Result tells what an import did, or what is wrong. If there are problems, nothing was stored.
type Result struct {
	Items    []Item   `json:"items"`
	Problems []string `json:"problems"`
	Stored   bool     `json:"stored"`
	// Tower tells that the file is an export of Ansible Tower or AWX. Such an import leaves out what has
	// problems and stores the rest.
	Tower bool `json:"tower"`
	// Left tells what was left out of an export of Tower, and why.
	Left []Note `json:"left"`
	// Notes tell what works differently from Tower, or is left to do.
	Notes []Note `json:"notes"`
}

type handler struct {
	database *gorm.DB
	notifier *notify.Notifier
}

// AddRoutes registers export and import with the caller's Salt authorization middleware, including
// SaltMasterCommands.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, notifier *notify.Notifier) {
	h := handler{database: database, notifier: notifier}
	rg.GET("/export", h.export)
	rg.POST("/import", h.load)
}

// export writes a file.
//
//	@Summary		Export saved jobs, playbooks and inventories.
//	@Description	Returns a YAML file with the chosen things and everything that they need, or with all that the caller owns if nothing is chosen. The things refer to each other by name. The file names credentials but doesn't hold them, and it doesn't tell with whom something is shared. Notification channels are named too, and must exist where the file is imported.
//	@Tags			Transfer
//	@Produce		application/yaml
//	@Param			jobs		query		string	false	"IDs of saved jobs, separated by commas"
//	@Param			playbooks	query		string	false	"IDs of playbooks, separated by commas"
//	@Param			inventories	query		string	false	"IDs of inventories, separated by commas"
//	@Success		200			{string}	string
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		500			{object}	httputil.HTTPError500
//	@Router			/api/v1/export [get]
//	@Security		Bearer
func (h handler) export(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	text, err := h.write(c, user)
	if found, ok := errors.AsType[problem](err); ok {
		httputil.NewError(c, http.StatusBadRequest, string(found))
		return
	}
	if err != nil {
		fail(c, "Export", err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="agartha.yaml"`)
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", text)
}

func (h handler) write(c *gin.Context, user model.AuthUser) ([]byte, error) {
	chosen := [3][]uint{}
	some := false
	for i, name := range []string{"inventories", "playbooks", "jobs"} {
		list := c.Query(name)
		if list == "" {
			continue
		}
		some = true
		for text := range strings.SplitSeq(list, ",") {
			id, err := strconv.ParseUint(text, 10, 63)
			if err != nil {
				return nil, problemf("The %s must be numbers, separated by commas.", name)
			}
			chosen[i] = append(chosen[i], uint(id))
		}
	}
	if !some {
		for i, kind := range []any{&model.Inventory{}, &model.Playbook{}, &model.JobTemplate{}} {
			err := h.database.WithContext(c.Request.Context()).Model(kind).
				Where("user_id = ?", user.ID).Order("lower(name), id").Pluck("id", &chosen[i]).Error
			if err != nil {
				return nil, err
			}
		}
	}
	exporter := newExporter(c.Request.Context(), h.database, user)
	for _, id := range chosen[0] {
		if _, err := exporter.inventory(id); err != nil {
			return nil, err
		}
	}
	for _, id := range chosen[2] {
		if _, err := exporter.job(id); err != nil {
			return nil, err
		}
	}
	for _, id := range chosen[1] {
		if _, _, err := exporter.playbook(id, 0); err != nil {
			return nil, err
		}
	}
	return encode(exporter.file)
}

// errNotStored rolls an import back.
var errNotStored = errors.New("not stored")

// load reads a file.
//
//	@Summary		Import saved jobs, playbooks and inventories.
//	@Description	Stores the contents of an export as things of the caller. Those with the name of something that the caller owns change it if update is set, and keep with whom it is shared. Playbooks get a new version if they changed. Either all is stored or, if there are problems, nothing. With check, it only tells what would happen. The file can also be what "awx export" writes. Its inventories become device lists, and its job templates become saved jobs of the playbooks here that follow the same files in Git. What has problems is left out then, and the rest is stored.
//	@Tags			Transfer
//	@Accept			json
//	@Produce		json
//	@Param			file	body		Input	true	"File to import"
//	@Success		200		{object}	Result
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/import [post]
//	@Security		Bearer
func (h handler) load(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var input Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, fmt.Sprintf("The request is not valid JSON or is larger than %d MB.", maxBodySize>>20))
		return
	}
	if input.Check {
		audit.From(c).Skip()
	}
	fields, err := read(input.Content)
	var file File
	fromTower := err == nil && isTower(fields)
	if err == nil && !fromTower {
		file, err = fileOf(fields)
	}
	if err == nil && fromTower {
		input.Runner = strings.TrimSpace(input.Runner)
		if input.Runner == "" && input.Check {
			input.Runner = "runner"
		}
		if !devices.ValidRunner(input.Runner) {
			err = errors.New("the runner must be the ID of one minion")
		}
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	result := Result{Tower: fromTower, Left: []Note{}, Notes: []Note{}}
	err = h.database.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		importer := newImporter(c.Request.Context(), tx, user, h.notifier, saltaccess.From(c), input.Update)
		if fromTower {
			followed, err := followedPlaybooks(importer.tx, user.ID)
			if err != nil {
				return err
			}
			importer.tower = convertTower(fields, input.Runner, followed)
			importer.playbooks, file = importer.tower.playbooks, importer.tower.file
		}
		if err := importer.run(file); err != nil {
			return err
		}
		if fromTower {
			result.Left, result.Notes = importer.tower.outcome()
		}
		result.Items, result.Problems = importer.items, importer.problems
		if input.Check || len(result.Problems) > 0 {
			return errNotStored
		}
		return nil
	})
	if err != nil && !errors.Is(err, errNotStored) {
		fail(c, "Import", err)
		return
	}
	result.Stored = err == nil
	audit.From(c).Describe("%s", summary(result))
	c.JSON(http.StatusOK, result)
}

func summary(result Result) string {
	if !result.Stored {
		return fmt.Sprintf("nothing, because of %d problems", len(result.Problems))
	}
	names := map[string][]string{}
	for _, item := range result.Items {
		names[item.Action] = append(names[item.Action], item.Name)
	}
	parts := []string{}
	for _, action := range []string{created, updated} {
		if len(names[action]) > 0 {
			parts = append(parts, action+" "+strings.Join(names[action], ", "))
		}
	}
	if len(parts) == 0 {
		return "no changes"
	}
	return strings.Join(parts, "; ")
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

func sentence(err error) string {
	message := err.Error()
	return strings.ToUpper(message[:1]) + message[1:] + "."
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error(action+" failed", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, action+" failed.")
}
