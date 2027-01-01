// Package changelog shows what changed in each release of Agartha, and whether a newer one is out.
package changelog

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/changelog"
)

// Changelog is the changelog of the running version, and the newer release if there is one.
type Changelog struct {
	// Running is the version that runs, such as 0.65.0, or empty for a development build.
	Running  string              `json:"running" example:"0.65.0"`
	Releases []changelog.Release `json:"releases"`
	// UpdateCheck tells whether Agartha looks for newer releases.
	UpdateCheck bool `json:"update_check"`
	// Update is the latest release, if it is newer than the running one.
	Update *changelog.Update `json:"update,omitempty"`
	// CheckedAt is when Agartha last found out the latest release.
	CheckedAt *time.Time `json:"checked_at,omitempty"`
}

// AddRoutes serves the changelog that was built into Agartha. checks tells whether update checks are on.
func AddRoutes(rg *gin.RouterGroup, md []byte, running string, checker *changelog.Checker, checks func() bool) {
	releases := changelog.Parse(md)
	if releases == nil {
		releases = []changelog.Release{}
	}
	if !changelog.IsRelease(running) {
		running = ""
	}
	rg.GET("/changelog", getChangelog(releases, strings.TrimPrefix(running, "v"), checker, checks))
}

// getChangelog godoc
//
//	@Summary		Changelog
//	@Description	What changed in each release of Agartha up to the running one, and the newer release with what changed since, if Agartha looks for one and found it.
//	@Tags			Version
//	@Produce		json
//	@Success		200	{object}	Changelog
//	@Router			/api/v1/changelog [get]
//	@Security		Bearer
func getChangelog(releases []changelog.Release, running string, checker *changelog.Checker, checks func() bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		// The overview asks for this on its own, so it isn't something the user did.
		audit.From(c).Skip()
		out := Changelog{Running: running, Releases: releases, UpdateCheck: checks()}
		update, checked := checker.Update()
		out.Update = update
		if !checked.IsZero() {
			out.CheckedAt = &checked
		}
		c.JSON(http.StatusOK, out)
	}
}
