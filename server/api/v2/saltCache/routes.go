package saltCache

import (

	// "strings"
	delete "github.com/PaulChristophel/agartha/server/api/v2/saltCache/delete"
	get "github.com/PaulChristophel/agartha/server/api/v2/saltCache/get"
	"github.com/PaulChristophel/agartha/server/config"

	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
)

func AddRoutes(rg *gin.RouterGroup) {
	grp := rg.Group("/salt_cache", saltaccess.RequireFull)

	grp.DELETE("/:key/*bank", delete.DeleteSaltCacheBankKey)
	// The cache holds the pillar of all minions.
	grp.GET("/:key/*bank", saltaccess.RequireAllPillar, get.GetSaltCacheBankKey)
}

func SetOptions(saltTables config.SaltDBTables) {
	get.SetOptions(saltTables)
}
