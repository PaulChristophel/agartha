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
}

func AddRoutes(rg *gin.RouterGroup) {
	rg.GET("/salt_access", get)
}

// get returns what the signed-in user can read.
//
//	@Summary		Get which minions and jobs the signed-in user can read.
//	@Description	Follows the permissions that Salt returned at the last sign-in. targets lists the minion matchers that apply if all_minions or all_jobs is false.
//	@Tags			SaltAccess
//	@Produce		json
//	@Success		200	{object}	Response
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/salt_access [get]
//	@Security		Bearer
func get(c *gin.Context) {
	scope := From(c)
	targets := scope.Targets
	if targets == nil {
		targets = []string{}
	}
	c.JSON(http.StatusOK, Response{AllMinions: scope.AllMinions, AllJobs: scope.AllJobs, Targets: targets})
}
