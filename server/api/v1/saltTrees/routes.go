// Package saltTrees stores Salt states and pillar that users write, and shows the files in the
// file_roots and pillar_roots of the Salt master.
package saltTrees

import (
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AddRoutes registers the routes with the caller's Salt authorization middleware.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB, salt *saltapi.Client) {
	h := handler{database: database}
	rg.GET("/salt_trees", h.list)
	rg.POST("/salt_trees", h.create)
	rg.GET("/salt_trees/:id", h.detail)
	rg.PUT("/salt_trees/:id", h.update)
	rg.DELETE("/salt_trees/:id", h.remove)
	rg.GET("/salt_trees/:id/versions", h.versions)

	// The web pages get a new Salt token when something below netapi answers 401.
	m := master{call: func(token string) caller { return salt.Session(token) }}
	rg.GET("/netapi/roots/:kind", m.roots)
	rg.GET("/netapi/roots/:kind/file", m.file)
}
