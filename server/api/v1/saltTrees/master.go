package saltTrees

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/PaulChristophel/agartha/server/api/validate"
	"github.com/PaulChristophel/agartha/server/gitsource"
	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// maxShown is the size of the largest file that the pages show.
const maxShown = 1 << 20

// wheels are the modules of Salt that read the folders of each kind.
var wheels = map[string]string{model.TreeStates: "file_roots", model.TreePillar: "pillar_roots"}

// Root is a folder on the Salt master with the files in it.
type Root struct {
	Saltenv string `json:"saltenv" example:"base"`
	// Path is where the folder is on the master.
	Path  string   `json:"path" example:"/srv/salt"`
	Files []string `json:"files" example:"top.sls"`
}

// Copy is a file as one of the folders has it.
type Copy struct {
	// Path is where the file is on the master.
	Path    string `json:"path" example:"/srv/salt/top.sls"`
	Content string `json:"content"`
}

type caller interface {
	Call(ctx context.Context, command model.JobCommand) ([]any, error)
}

// master reads files with the caller's own Salt session, so Salt decides who may do that.
type master struct{ call func(token string) caller }

// roots lists the files in the file_roots or pillar_roots.
//
//	@Summary		List the files in the file_roots or pillar_roots of the Salt master.
//	@Description	Returns the folders of each environment with their files, ordered by name. Reading a file tells which folder Salt takes it from. Salt must let the caller use the wheel function file_roots.list_roots or pillar_roots.list_roots. Files that the master gets in other ways, such as gitfs, and folders behind symbolic links are not in the list, and neither is what is in .git folders.
//	@Tags			SaltTrees
//	@Produce		json
//	@Param			kind	path		string	true	"What to list"	Enums(states, pillar)
//	@Success		200		{array}		Root
//	@Failure		401		{object}	httputil.HTTPError401	"Salt refused"
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		502		{object}	map[string]any	"Salt didn't answer"
//	@Router			/api/v1/netapi/roots/{kind} [get]
//	@Security		Bearer
func (m master) roots(c *gin.Context) {
	answer, ok := m.ask(c, "list_roots", nil)
	if !ok {
		return
	}
	roots, err := readRoots(answer)
	if err != nil {
		httputil.NewError(c, http.StatusBadGateway, sentence(err))
		return
	}
	c.JSON(http.StatusOK, roots)
}

// file reads a file in the file_roots or pillar_roots.
//
//	@Summary		Read a file in the file_roots or pillar_roots of the Salt master.
//	@Description	Returns the file from each folder of the environment that has it, in the order in which Salt searches them, so Salt uses the first. The list is empty if the file doesn't exist or isn't text, and for states also if it is a symbolic link that leads out of the folder, which Salt doesn't read. Salt must let the caller use the wheel function file_roots.read or pillar_roots.read.
//	@Tags			SaltTrees
//	@Produce		json
//	@Param			kind	path		string	true	"Which folders"	Enums(states, pillar)
//	@Param			saltenv	query		string	true	"Environment"
//	@Param			path	query		string	true	"Path of the file in the folder"
//	@Success		200		{array}		Copy
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401	"Salt refused"
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Failure		502		{object}	map[string]any	"Salt didn't answer"
//	@Router			/api/v1/netapi/roots/{kind}/file [get]
//	@Security		Bearer
func (m master) file(c *gin.Context) {
	path, saltenv := c.Query("path"), c.Query("saltenv")
	if !gitsource.SafePath(path) || saltenv == "" {
		httputil.NewError(c, http.StatusBadRequest, "The request needs an environment and the path of a file in it.")
		return
	}
	answer, ok := m.ask(c, "read", []any{path, saltenv})
	if !ok {
		return
	}
	copies, err := readCopies(answer)
	if err != nil {
		httputil.NewError(c, http.StatusBadGateway, sentence(err))
		return
	}
	c.JSON(http.StatusOK, copies)
}

// ask runs a function of the wheel module for the requested kind. If it fails, it answers the request.
func (m master) ask(c *gin.Context, function string, args []any) (any, bool) {
	module, known := wheels[c.Param("kind")]
	if !known {
		httputil.NewError(c, http.StatusNotFound, "The kind must be states or pillar.")
		return nil, false
	}
	if c.Param("kind") == model.TreePillar && !saltaccess.From(c).AllPillar {
		httputil.NewError(c, http.StatusForbidden, saltaccess.PillarRefusal)
		return nil, false
	}
	token := c.GetHeader("X-Auth-Token")
	if token == "" {
		token, _ = sessions.Default(c).Get("salt_token").(string)
	}
	if _, err := validate.Token(token); err != nil {
		httputil.NewError(c, http.StatusUnauthorized, "Sign in again to use Salt.")
		return nil, false
	}
	function = module + "." + function
	answers, err := m.call(token).Call(c.Request.Context(), model.JobCommand{Client: "wheel", Fun: function, Args: args})
	switch {
	case errors.Is(err, saltapi.ErrDenied):
		httputil.NewError(c, http.StatusUnauthorized, fmt.Sprintf("Your Salt permissions don't let you read this. It needs the wheel function %s.", function))
		return nil, false
	case err != nil:
		httputil.NewError(c, http.StatusBadGateway, sentence(err))
		return nil, false
	}
	if len(answers) == 1 {
		if answer, ok := answers[0].(map[string]any); ok {
			if data, ok := answer["data"].(map[string]any); ok && data["success"] == true {
				return data["return"], true
			}
		}
	}
	httputil.NewError(c, http.StatusBadGateway, "Salt couldn't read the files. The log of the master tells why.")
	return nil, false
}

var errAnswer = errors.New("the answer of Salt is not valid")

// readRoots reads {"base": [{"/srv/salt": {"top.sls": "f", "web": {"init.sls": "f"}}}]}.
func readRoots(answer any) ([]Root, error) {
	environments, ok := answer.(map[string]any)
	if !ok {
		return nil, errAnswer
	}
	roots := []Root{}
	for saltenv, value := range environments {
		list, ok := value.([]any)
		if !ok {
			return nil, errAnswer
		}
		for _, item := range list {
			folders, ok := item.(map[string]any)
			if !ok {
				return nil, errAnswer
			}
			for path, content := range folders {
				files := addFiles([]string{}, "", content)
				slices.Sort(files)
				roots = append(roots, Root{Saltenv: saltenv, Path: path, Files: files})
			}
		}
	}
	// JSON objects have no order, and Salt puts all folders of an environment in one.
	slices.SortFunc(roots, func(a, b Root) int {
		return strings.Compare(a.Saltenv+"\x00"+a.Path, b.Saltenv+"\x00"+b.Path)
	})
	return roots, nil
}

func addFiles(files []string, prefix string, content any) []string {
	folder, ok := content.(map[string]any)
	if !ok {
		return append(files, strings.TrimSuffix(prefix, "/"))
	}
	for name, inside := range folder {
		// Checkouts hold thousands of files there, which aren't for minions.
		if name != ".git" {
			files = addFiles(files, prefix+name+"/", inside)
		}
	}
	return files
}

// readCopies reads [{"/srv/salt/top.sls": "base: ..."}], which has the order of the folders.
func readCopies(answer any) ([]Copy, error) {
	list, ok := answer.([]any)
	if !ok {
		return nil, errAnswer
	}
	copies := []Copy{}
	for _, item := range list {
		found, ok := item.(map[string]any)
		if !ok {
			return nil, errAnswer
		}
		for path, value := range found {
			content, ok := value.(string)
			if !ok {
				return nil, errAnswer
			}
			if len(content) > maxShown {
				return nil, fmt.Errorf("%s is larger than %d MB, which is too much to show", path, maxShown>>20)
			}
			copies = append(copies, Copy{Path: path, Content: content})
		}
	}
	return copies, nil
}

func sentence(err error) string {
	message := err.Error()
	return strings.ToUpper(message[:1]) + message[1:] + "."
}
