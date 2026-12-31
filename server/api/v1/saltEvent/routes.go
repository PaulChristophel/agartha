package saltEvent

import (
	get "github.com/PaulChristophel/agartha/server/api/v1/saltEvent/get"
	"github.com/PaulChristophel/agartha/server/config"

	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
)

func AddRoutes(rg *gin.RouterGroup) {
	// Events hold the returns of all jobs, some of which show pillar.
	grp := rg.Group("/salt_event", saltaccess.RequireFull, saltaccess.RequireAllPillar)

	grp.GET("/", get.GetSaltEvents)
	grp.GET("/:id", get.GetSaltEvent)
}

func SetOptions(saltTables config.SaltDBTables) {
	get.SetOptions(saltTables)
}
