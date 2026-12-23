// Package playbooks stores Ansible playbooks and every version of their contents.
package playbooks

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AddRoutes registers the playbooks with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, syncer *Syncer, pipIndex func() string) {
	h := handler{database: database, importer: syncer.importer, syncer: syncer}
	rg.GET("/playbooks", h.list)
	rg.POST("/playbooks", h.create)
	rg.POST("/playbooks/import", h.importURL)
	rg.POST("/playbooks/git", h.look)
	rg.GET("/playbooks/package_index", packageIndex(pipIndex))
	rg.GET("/playbooks/:id", h.detail)
	rg.PUT("/playbooks/:id/source", h.setSource)
	rg.DELETE("/playbooks/:id/source", h.removeSource)
	rg.POST("/playbooks/:id/sync", h.syncSource)
	rg.PUT("/playbooks/:id", h.update)
	rg.DELETE("/playbooks/:id", h.remove)
	rg.GET("/playbooks/:id/versions", h.versions)
}
