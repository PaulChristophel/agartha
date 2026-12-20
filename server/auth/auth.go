package auth

import (
	"github.com/gin-gonic/gin"
)

// AddRoutes registers signing in and out. Sign-in services return to fixed paths outside rg.
func AddRoutes(rg *gin.RouterGroup, root gin.IRoutes) {
	grp := rg.Group("/")

	grp.POST("/token", RetrieveToken)
	grp.POST("/logout", Logout)
	grp.GET("/method", GetMethod)
	addSSORoutes(root)
}

func AddSessionRoutes(rg *gin.RouterGroup) {
	rg.GET("/session", GetSession)
}
