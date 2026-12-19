// Package playbooks stores Ansible playbooks and every version of their contents.
package playbooks

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AddRoutes registers the playbooks with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, importHosts []string) {
	h := handler{database: database, importer: newImporter(importHosts)}
	rg.GET("/playbooks", h.list)
	rg.POST("/playbooks", h.create)
	rg.POST("/playbooks/import", h.importURL)
	rg.GET("/playbooks/:id", h.detail)
	rg.PUT("/playbooks/:id", h.update)
	rg.DELETE("/playbooks/:id", h.remove)
	rg.GET("/playbooks/:id/versions", h.versions)
}
