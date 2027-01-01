package schedules

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/gitreport"
	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
)

// validateReport tidies up where to report, and returns what is wrong with it.
func (h handler) validateReport(ctx context.Context, user model.AuthUser, report *model.GitReport) (string, error) {
	report.URL, report.Label = strings.TrimSpace(report.URL), strings.TrimSpace(report.Label)
	if h.service == nil || h.service.Reporter == nil {
		return "Reporting to Git is not available.", nil
	}
	return h.service.Reporter.Validate(ctx, user, *report)
}

// checkReport tries to reach a repository.
//
//	@Summary		Check the access to a repository.
//	@Description	Finds out whether the token can read the repository that results would be reported to. Whether it may also write commit statuses only shows at the first report.
//	@Tags			Schedules
//	@Accept			json
//	@Param			report	body	model.GitReport	true	"Where to report"
//	@Success		204
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Failure		502	{object}	httputil.HTTPError500
//	@Router			/api/v1/schedules/report/check [post]
//	@Security		Bearer
func (h handler) checkReport(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var report model.GitReport
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&report); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The request is not valid JSON.")
		return
	}
	problem, err := h.validateReport(c.Request.Context(), user, &report)
	if err != nil {
		fail(c, "check the report of", err)
		return
	}
	if problem != "" {
		httputil.NewError(c, http.StatusBadRequest, problem)
		return
	}
	audit.From(c).Describe("Check %s", report.URL)
	// A secret store may have to answer first.
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(4 * gitreport.Timeout))
	if err := h.service.Reporter.Check(c.Request.Context(), user, report); err != nil {
		message := err.Error()
		httputil.NewError(c, http.StatusBadGateway, strings.ToUpper(message[:1])+message[1:]+".")
		return
	}
	c.Status(http.StatusNoContent)
}
