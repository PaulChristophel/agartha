package teams

import (
	"errors"
	"net/http"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ShareFrom checks what a request changes about who may use something, as Share does. If that isn't
// allowed, it answers the request.
func (a Access) ShareFrom(c *gin.Context, id, owner uint, before, after bool, wanted *[]Share) (Sharing, bool) {
	sharing, err := a.Share(c.Request.Context(), id, owner, before, after, wanted)
	if refusal, ok := errors.AsType[*Refusal](err); ok {
		httputil.NewError(c, refusal.Status, refusal.Message)
		return sharing, false
	}
	if err != nil {
		logger.GetLogger().Error("Failed to check with whom something is shared", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to check the teams.")
		return sharing, false
	}
	return sharing, true
}
