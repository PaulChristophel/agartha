package saltaccess

import (
	"net/http"

	_ "github.com/PaulChristophel/agartha/server/httputil" // for the API documentation

	"github.com/gin-gonic/gin"
)

// Response tells the pages what to offer.
type Response struct {
	AllMinions bool     `json:"all_minions"`
	AllJobs    bool     `json:"all_jobs"`
	Targets    []string `json:"targets" example:"web*"`
	// MasterCommands tells whether Salt allows any command on the master and on all minions.
	MasterCommands bool `json:"master_commands"`
	// AllPillar tells whether the user can read the pillar of all minions that they can read.
	AllPillar     bool     `json:"all_pillar"`
	PillarTargets []string `json:"pillar_targets" example:"web*"`
	// CacheFlush tells whether the user may delete from Salt's cache.
	CacheFlush bool `json:"cache_flush"`
}

func AddRoutes(rg *gin.RouterGroup) {
	rg.GET("/salt_access", get)
}

// get returns what the signed-in user can read.
//
//	@Summary		Get which minions and jobs the signed-in user can read, and whether they can run commands on the master.
//	@Description	Follows the permissions that Salt returned at the last sign-in. targets lists the minion matchers that apply if all_minions or all_jobs is false. master_commands tells whether Salt allows both the runner salt.cmd and any command on all minions, also for staff and superusers. pillar_targets lists the minion matchers whose pillar the user can read if all_pillar is false, which it can only be with salt.restrict_pillar. cache_flush tells whether the user may delete from Salt's cache.
//	@Tags			SaltAccess
//	@Produce		json
//	@Success		200	{object}	Response
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/salt_access [get]
//	@Security		Bearer
func get(c *gin.Context) {
	scope := From(c)
	c.JSON(http.StatusOK, Response{
		AllMinions: scope.AllMinions, AllJobs: scope.AllJobs, Targets: append([]string{}, scope.Targets...), MasterCommands: scope.MasterCommands,
		AllPillar: scope.AllPillar, PillarTargets: append([]string{}, scope.PillarTargets...), CacheFlush: scope.FlushesCache(),
	})
}
