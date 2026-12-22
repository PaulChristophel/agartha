package inventories

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/PaulChristophel/agartha/server/api/validate"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/devices"
	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

const (
	// patience is how long a request waits for a plugin.
	patience = 20 * time.Second
	// How often a plugin can run, in minutes.
	minMinutes = 5
	maxMinutes = 7 * 24 * 60
)

// PluginInput is an inventory plugin of Ansible, which a runner runs.
type PluginInput struct {
	// Config is the YAML file that configures the plugin. It names the plugin.
	Config string `json:"config" example:"plugin: netbox.netbox.nb_inventory"`
	// Runner is the ID of the minion that runs the plugin. It needs Ansible with the plugin.
	Runner string `json:"runner" example:"runner1"`
	// Credentials are secret variables and tokens, which the plugin gets as environment variables.
	Credentials []uint `json:"credentials"`
	// Keep names the variables to keep, with wildcards. Those of Ansible always stay. Empty keeps all.
	Keep []string `json:"keep"`
	// Minutes is how often the server runs the plugin, if automatic is set.
	Minutes int `json:"minutes" example:"60"`
	// Devices are what the plugin found, to start with.
	Devices *model.DeviceList `json:"devices,omitempty"`
}

// LookedUp is what an inventory plugin found.
type LookedUp struct {
	// Done is false while the plugin still runs.
	Done     bool              `json:"done"`
	Devices  *model.DeviceList `json:"devices"`
	Warnings []string          `json:"warnings"`
	// LeftOut names variables that held passwords.
	LeftOut []string `json:"left_out"`
	// Automatic is false if the server only looks for changes by hand.
	Automatic bool `json:"automatic"`
}

// check returns how to run the plugin.
func (input PluginInput) check() (runs.Lookup, error) {
	plugin, file, err := devices.CheckPlugin(input.Config)
	if err != nil {
		return runs.Lookup{}, err
	}
	if !devices.ValidRunner(input.Runner) {
		return runs.Lookup{}, errors.New("the runner must be the ID of a single minion")
	}
	if problem := devices.CheckPatterns(input.Keep); problem != "" {
		return runs.Lookup{}, errors.New(problem)
	}
	return runs.Lookup{Runner: input.Runner, Plugin: plugin, File: file, Config: input.Config, Keep: input.Keep, Credentials: input.Credentials}, nil
}

// lookUp runs the plugin of a source with the rights of the user who chose it.
func (s *Syncer) lookUp(ctx context.Context, user model.AuthUser, source model.InventorySource) (*contents, error) {
	lookup, err := PluginInput{Config: source.Config, Runner: source.Runner, Credentials: source.Credentials, Keep: source.Keep}.check()
	if err != nil {
		return nil, err
	}
	found, err := s.Runs.LookUp(ctx, user, lookup)
	if err != nil {
		return nil, err
	}
	list, _, err := devices.ParseFound(found.Inventory)
	if err != nil {
		return nil, err
	}
	return &contents{list: list}, nil
}

func (h handler) checkPlugin(c *gin.Context, user model.AuthUser, input PluginInput) (runs.Lookup, bool) {
	lookup, err := input.check()
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return lookup, false
	}
	if len(input.Credentials) == 0 {
		return lookup, true
	}
	if _, err = credentials.Usable(c.Request.Context(), h.database, user, input.Credentials); errors.Is(err, credentials.ErrMissing) {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return lookup, false
	} else if err != nil {
		fail(c, "load", err)
		return lookup, false
	}
	return lookup, true
}

// startLookup runs an inventory plugin.
//
//	@Summary		Find devices with an inventory plugin.
//	@Description	Runs an inventory plugin of Ansible on a runner, without storing the devices. It answers at once, with a run whose result can be read later. Salt has to let the caller run commands (cmd.run_all) on the runner.
//	@Tags			Inventories
//	@Accept			json
//	@Produce		json
//	@Param			plugin	body		PluginInput	true	"Plugin; minutes and devices have no effect here"
//	@Success		202		{object}	Lookup
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		500		{object}	httputil.HTTPError500
//	@Router			/api/v1/inventories/lookup [post]
//	@Security		Bearer
func (h handler) startLookup(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	token := c.GetHeader("X-Auth-Token")
	if token == "" {
		token, _ = sessions.Default(c).Get("salt_token").(string)
	}
	if _, err := validate.Token(token); err != nil {
		httputil.NewError(c, http.StatusUnauthorized, "Sign in again to use Salt.")
		return
	}
	var input PluginInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSource)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The request is not valid JSON.")
		return
	}
	lookup, ok := h.checkPlugin(c, user, input)
	if !ok {
		return
	}
	record := audit.From(c)
	record.Describe("%s on %s", lookup.Plugin, lookup.Runner)
	record.Save()
	run, err := h.syncer.Runs.Start(c.Request.Context(), user, runs.Job{Name: runs.LookupName, Lookup: &lookup}, token, false, record.ID())
	if err != nil {
		fail(c, "start", err)
		return
	}
	c.JSON(http.StatusAccepted, Lookup{ID: run.ID})
}

// Lookup is a plugin that runs.
type Lookup struct {
	ID uint `json:"id"`
}

// readLookup returns what an inventory plugin found.
//
//	@Summary		Read what an inventory plugin found.
//	@Description	Returns the devices that a lookup of the caller found. Passwords, and values that Ansible would run as templates, are left out.
//	@Tags			Inventories
//	@Produce		json
//	@Param			lookup	path		int	true	"ID of the lookup"
//	@Success		200		{object}	LookedUp
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Router			/api/v1/inventories/lookup/{lookup} [get]
//	@Security		Bearer
func (h handler) readLookup(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("lookup"), 10, 32)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The ID is not valid.")
		return
	}
	found, done, err := h.syncer.Runs.LookupResult(c.Request.Context(), user, uint(id))
	result := LookedUp{Automatic: h.syncer.Every > 0, Done: done, Warnings: []string{}, LeftOut: []string{}}
	if err == nil && done {
		var list model.DeviceList
		if list, result.Warnings, err = devices.ParseFound(found.Inventory); err == nil {
			result.Devices, result.LeftOut = &list, append(result.LeftOut, found.LeftOut...)
		}
	}
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, sentence(err))
		return
	}
	c.JSON(http.StatusOK, result)
}

// setPlugin makes a list follow a plugin. The devices come from the caller, who may change them anyway:
// the page has just looked them up.
func (h handler) setPlugin(c *gin.Context, user model.AuthUser, inventory model.Inventory, input SourceInput) {
	lookup, ok := h.checkPlugin(c, user, input.PluginInput)
	if !ok {
		return
	}
	audit.From(c).Describe("%s follows %s on %s", inventory.Name, lookup.Plugin, lookup.Runner)
	problem := ""
	switch {
	case inventory.TgtType != model.TargetDevices:
		problem = "Only lists of devices can follow a plugin."
	case inventory.Smart != nil:
		problem = "A smart list chooses its devices with its filter, so it can't follow a plugin."
	case input.Devices == nil:
		problem = "The devices that the plugin found are required."
	case input.Automatic && (input.Minutes < minMinutes || input.Minutes > maxMinutes):
		problem = "A plugin can run every 5 minutes at most, and once a week at least."
	default:
		problem = devices.Validate(input.Devices)
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	source := model.InventorySource{
		InventoryID: inventory.ID, Plugin: lookup.Plugin, Config: input.Config, Runner: input.Runner, Credentials: input.Credentials,
		Keep: input.Keep, Minutes: input.Minutes, Automatic: input.Automatic, UserID: user.ID, CheckedAt: time.Now(),
	}
	err := h.database.WithContext(c.Request.Context()).Omit("User").Clauses(clause.OnConflict{UpdateAll: true}).Create(&source).Error
	if err == nil {
		_, err = h.syncer.store(c.Request.Context(), source, contents{list: *input.Devices})
	}
	if err != nil {
		fail(c, "update", err)
		return
	}
	h.get(c)
}

// syncPlugin runs the plugin of a list. It goes on after the request if that takes long.
func (h handler) syncPlugin(c *gin.Context, inventory model.Inventory) {
	source := *inventory.Source
	ctx := context.WithoutCancel(c.Request.Context())
	type result struct {
		changed *contents
		err     error
	}
	// Whoever comes second, the request or the result, tells the audit log.
	finished, late := make(chan result), make(chan struct{})
	go func() {
		changed, err := h.syncer.update(ctx, source)
		select {
		case finished <- result{changed, err}:
		case <-late:
			h.syncer.record(ctx, source, changed, err)
		}
	}()
	select {
	case got := <-finished:
		if got.err != nil {
			httputil.NewError(c, http.StatusBadRequest, sentence(got.err))
			return
		}
		h.get(c)
		if got.changed != nil {
			audit.From(c).Describe("%s", describe(inventory.Name, origin(source), *got.changed))
		}
	case <-time.After(patience):
		close(late)
		if _, inventory, access, ok := h.find(c); ok {
			c.JSON(http.StatusAccepted, toInventory(inventory, access))
		}
	}
}
