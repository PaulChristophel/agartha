// Package savedJobs stores Salt commands that users want to run again.
package savedJobs

import (
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AddRoutes registers the saved jobs with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, notifier *notify.Notifier) {
	h := handler{database: database, notifier: notifier}
	rg.GET("/saved_jobs", h.list)
	rg.GET("/saved_jobs/:id", h.get)
	rg.POST("/saved_jobs", h.create)
	rg.PUT("/saved_jobs/:id", h.update)
	rg.DELETE("/saved_jobs/:id", h.remove)
	rg.POST("/saved_jobs/:id/resolve", h.resolve)
}
