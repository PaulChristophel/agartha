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
	grp := rg.Group("/salt_cache")
	read := grp.Group("", saltaccess.RequireCacheFetch)

	post.SetRefreshing(&isRefreshing)
	get.SetRefreshing(&isRefreshing)

	flush := grp.Group("", saltaccess.RequireCacheFlush)
	flush.DELETE("/uuid/:uuid", delete.DeleteSaltCacheUUID)
	flush.DELETE("/bank/:bank", delete.DeleteSaltCacheBank)
	flush.DELETE("/:bank/*key", delete.DeleteSaltCacheBankKey)
	read.GET("", get.GetSaltCache)
	read.GET("/fun_keys", get.ListSaltCacheDataKeys)
	read.GET("/fun_keys/refresh", get.RefreshKeys)
	read.GET("/uuid/:uuid", get.GetSaltCacheUUID)
	read.GET("/:bank/*key", get.GetSaltCacheBankKey)
	grp.POST("/", saltaccess.RequireCacheStore, post.CreateSaltCache)
	// This only updates the list of keys that Agartha keeps.
	grp.POST("/fun_keys/refresh", saltaccess.RequireCacheRefresh, post.RefreshKeys)
}

func SetOptions(saltTables config.SaltDBTables) {
	get.SetOptions(saltTables)
	post.SetOptions(saltTables)
}
