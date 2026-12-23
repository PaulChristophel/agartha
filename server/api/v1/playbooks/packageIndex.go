package playbooks

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// PackageIndex is where Python packages such as Ansible are installed from.
type PackageIndex struct {
	// PipIndex is empty if the configuration of pip on each machine decides.
	PipIndex string `json:"pip_index" example:"https://mirror.example.com/pypi/simple"`
}

// packageIndex returns the setting, because only superusers can read the settings themselves.
//
//	@Summary		Get the package index.
//	@Description	Returns the address that Ansible is installed from, as playbooks.pip_index sets it. It is empty if the configuration of pip on each machine decides.
//	@Tags			Playbooks
//	@Produce		json
//	@Success		200	{object}	PackageIndex
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/playbooks/package_index [get]
//	@Security		Bearer
func packageIndex(pipIndex func() string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, PackageIndex{PipIndex: pipIndex()})
	}
}
