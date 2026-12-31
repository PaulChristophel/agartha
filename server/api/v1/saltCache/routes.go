package saltCache

import (

	// "strings"
	delete "github.com/PaulChristophel/agartha/server/api/v1/saltCache/delete"
	get "github.com/PaulChristophel/agartha/server/api/v1/saltCache/get"
	post "github.com/PaulChristophel/agartha/server/api/v1/saltCache/post"
	"github.com/PaulChristophel/agartha/server/config"

	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
)

var (
	isRefreshing bool = false
)

func AddRoutes(rg *gin.RouterGroup) {
	grp := rg.Group("/salt_cache", saltaccess.RequireFull)
	// The cache holds the pillar of all minions.
	read := grp.Group("", saltaccess.RequireAllPillar)

	post.SetRefreshing(&isRefreshing)
	get.SetRefreshing(&isRefreshing)

	grp.DELETE("/uuid/:uuid", delete.DeleteSaltCacheUUID)
	grp.DELETE("/bank/:bank", delete.DeleteSaltCacheBank)
	grp.DELETE("/:bank/*key", delete.DeleteSaltCacheBankKey)
	read.GET("", get.GetSaltCache)
	read.GET("/fun_keys", get.ListSaltCacheDataKeys)
	read.GET("/fun_keys/refresh", get.RefreshKeys)
	read.GET("/uuid/:uuid", get.GetSaltCacheUUID)
	read.GET("/:bank/*key", get.GetSaltCacheBankKey)
	grp.POST("/", post.CreateSaltCache)
	grp.POST("/fun_keys/refresh", post.RefreshKeys)
}

func SetOptions(saltTables config.SaltDBTables) {
	get.SetOptions(saltTables)
	post.SetOptions(saltTables)
}
