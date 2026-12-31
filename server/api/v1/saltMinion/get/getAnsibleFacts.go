package saltMinion

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	agartha "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AnsibleFacts are the facts that Ansible last gathered on a minion.
type AnsibleFacts struct {
	Minion string `json:"minion" example:"web1"`
	// RunID is the run that gathered the facts. The run may be gone.
	RunID   uint           `json:"run_id" example:"42"`
	RunName string         `json:"run_name" example:"Patch web servers"`
	Facts   map[string]any `json:"facts" swaggertype:"object"`
	FactsAt time.Time      `json:"facts_at"`
}

// GetAnsibleFacts retrieves the facts that Ansible last gathered on a minion.
//
//	@Summary		Get the Ansible facts of a minion.
//	@Description	Returns the facts that the last playbook to gather them found on the minion, when the playbook ran on the minion itself or reached it from the Salt master, without the environment of the shell. Playbooks from a runner don't count.
//	@Tags			SaltMinion
//	@Produce		json
//	@Success		200	{object}	AnsibleFacts
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/api/v1/salt_minion/{minion_id}/ansible_facts [get]
//	@Param			minion_id	path	string	true	"minion_id of the minion"
//	@Security		Bearer
func GetAnsibleFacts(c *gin.Context) {
	log := logger.GetLogger()
	minionID, _ := url.PathUnescape(c.Param("minion_id"))
	if minionID == "" {
		httputil.NewError(c, http.StatusBadRequest, "minion_id required.")
		return
	}

	var stored agartha.MinionFacts
	err := db.DB.WithContext(c.Request.Context()).Scopes(saltaccess.From(c).Minions("minion")).Where("minion = ?", minionID).Take(&stored).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "No playbook has gathered facts on this minion.")
		return
	}
	if err != nil {
		log.Error("Failed to fetch the Ansible facts of a minion", zap.String("minion_id", minionID), zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to fetch the Ansible facts.")
		return
	}
	c.JSON(http.StatusOK, AnsibleFacts{
		Minion: stored.Minion, RunID: stored.RunID, RunName: stored.RunName, Facts: stored.Facts, FactsAt: stored.FactsAt,
	})
}
