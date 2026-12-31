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
	// These take the password, so that they work before a session exists.
	grp.POST("/two_factor/setup", setupSecondFactor)
	grp.POST("/two_factor/enable", enableSecondFactor)
	addSSORoutes(root)
}

func AddSessionRoutes(rg *gin.RouterGroup) {
	rg.GET("/session", GetSession)
	rg.GET("/two_factor", secondFactorStatus)
	rg.POST("/two_factor/disable", disableSecondFactor)
	rg.POST("/two_factor/recovery_codes", renewRecoveryCodes)
}
