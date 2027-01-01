package jid

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/api/validate"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/dto"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/saltfilter"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// GetJIDs retrieves paginated jids based on the provided limit and page query parameters.
//
//	@Summary		Get Job data about all jobs (paginated).
//	@Description	Get paginated jids with count and navigation links.
//	@Tags			JID
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	dto.JIDPageResponse
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/api/v1/jid [get]
//	@Param			jid			query	string	false	"Filter based on JIDs starting with input string"
//	@Param			load_load	query	bool	false	"Load the Load field. This defaults to false for performance reasons"
//	@Param			load_summary	query	bool	false	"Fill the Load field with only the function, arguments, user and target of each job. The arguments are one line of text, shortened and without what looks like a secret. A list of targets is cut to its first 3, and tgt_count has the full number. salt_ssh is true for jobs of salt-ssh, whose user is who started them in Agartha, if anyone did. Ignored if load_load is true."
//	@Param			load_query	query	string	false	"JSON load query with logic (and/or) and typed clauses. Each clause supports root, key, or any_key scope; any_key may specify a container_path; path selects a nested value; and operators include eq, ne, gt, gte, lt, lte, contains, icontains, regex, includes, exists, or not_exists. For a list, contains, icontains and regex look at its items, and includes finds a whole item."
//	@Param			fun			query	string	false	"Filter items by function, also one that ran together with others (Supports wildcards * and ? for single char matches.)"
//	@Param			args		query	string	false	"Filter items by words that the arguments contain, in any order and case. Keyword arguments read as name=value, such as test=True."
//	@Param			client		query	string	false	"Filter items by how Salt reached the minions. ssh keeps the jobs of salt-ssh."	Enums(ssh)
//	@Param			since		query	string	false	"Filter items from this date (RFC3339 format)."
//	@Param			until		query	string	false	"Filter items up to this date (RFC3339 format)."
//	@Param			page		query	int		false	"Page number of results to retrieve"
//	@Param			per_page	query	int		false	"Number of items per page"
//	@Param			order_by	query	string	false	"Order by column(s). Comma separated list of columns to order by (e.g. jid,alter_time desc)"
//	@Security		Bearer
func GetJIDs(c *gin.Context) {
	scope := saltaccess.From(c)
	db := scope.JobLoads(db.DB.WithContext(c.Request.Context()), table, useJSONB).Scopes(scope.Jobs(returnsTable, useJSONB))
	log := logger.GetLogger()
	var jids []model.JID

	filter := c.Query("jid")

	if filter == "*" || filter == "?" {
		filter = ""
	}

	loadLoad := c.Query("load_load")
	loadQuery, hasLoadQuery := c.GetQuery("load_query")

	boolValue, err := strconv.ParseBool(loadLoad)
	if err != nil {
		log.Debug("Invalid load_load value, defaulting to false", zap.String("load_load", loadLoad))
		boolValue = false // Default or log the error
	}

	// Like load_load, anything but a true value counts as false.
	loadSummary, _ := strconv.ParseBool(c.Query("load_summary"))

	// Define selection fields
	selection := []string{"jid", "alter_time"}
	if boolValue {
		selection = append(selection, "load")
	}

	// Initialize base query to use throughout
	baseQuery := db.Select(selection).Model(&model.JID{})
	baseQuery, err = applyLoadFilter(baseQuery, loadQuery, hasLoadQuery, useJSONB)
	if err != nil {
		log.Debug("Invalid load filter", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}

	baseQuery, err = saltfilter.Function(baseQuery, saltfilter.JobFunction, c.Query("fun"), useJSONB)
	if err != nil {
		log.Debug("Invalid filter for what ran", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	baseQuery, err = saltfilter.Arguments(baseQuery, saltfilter.JobArguments, c.Query("args"), useJSONB)
	if err != nil {
		log.Debug("Invalid filter for what ran", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}

	baseQuery, err = saltfilter.Client(baseQuery, c.Query("client"), useJSONB)
	if err != nil {
		log.Debug("Invalid filter for the client", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}

	if filter != "" {
		if strings.Contains(filter, "*") {
			baseQuery = baseQuery.Where("jid LIKE ?", strings.ReplaceAll(filter, "*", "%"))
		} else if strings.Contains(filter, "?") {
			baseQuery = baseQuery.Where("jid LIKE ?", strings.ReplaceAll(filter, "?", "_"))
		} else {
			baseQuery = baseQuery.Where("jid = ?", filter)
		}
	}

	// Read and validate 'since' and 'until' query parameters
	since := c.Query("since")
	until := c.Query("until")

	// Check filter length
	filterLen := utf8.RuneCountInString(filter)

	if since != "" {
		fromTime, err := time.Parse(time.RFC3339, since)
		if err != nil {
			log.Error("Invalid 'since' date format", zap.String("since", since), zap.Error(err))
			httputil.NewError(c, http.StatusBadRequest, "invalid 'since' date format")
			return
		}
		baseQuery = baseQuery.Where("alter_time >= ?", fromTime)
	} else if filterLen <= 6 {
		// Default to the last 24*7 hours if 'since' is not specified and the filter is too short
		defaultSince := time.Now().Add(-24 * time.Hour * 7)
		baseQuery = baseQuery.Where("alter_time >= ?", defaultSince)
	}

	if until != "" {
		toTime, err := time.Parse(time.RFC3339, until)
		if err != nil {
			log.Error("Invalid 'until' date format", zap.String("until", until), zap.Error(err))
			httputil.NewError(c, http.StatusBadRequest, "invalid 'until' date format")
			return
		}
		baseQuery = baseQuery.Where("alter_time <= ?", toTime)
	}

	validColumns := []string{"jid", "alter_time"}
	// The order would tell something about returns in the loads, which JobLoads can't hide in text.
	if scope.AllPillar || useJSONB {
		validColumns = append(validColumns, "load")
	}
	orderBy := c.Query("order_by")
	validatedOrderBy, err := validate.OrderBy(orderBy, validColumns, "", []string{})
	if err != nil {
		log.Error("Invalid order_by parameter", zap.String("order_by", orderBy), zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	if validatedOrderBy != "" {
		// Break ties, or rows with equal values could repeat or go missing between pages.
		baseQuery = baseQuery.Order(validatedOrderBy + ", jid desc")
	} else {
		baseQuery = baseQuery.Order("alter_time desc, jid desc")
	}
	// Parse pagination query parameters with default values
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "50"))
	if perPage > 1000 {
		perPage = 1000
	}
	if boolValue && perPage > 10 {
		log.Info("Limiting per_page to 10 due to load_load being true", zap.Int("per_page", perPage))
		perPage = 10
	}

	// First, get the total count for pagination metadata
	var totalCount int64
	if err := baseQuery.Count(&totalCount).Error; err != nil {
		log.Error("Failed to count jids", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to count jids.")
		return
	}

	// Fetch the records with pagination
	paginatedQuery := baseQuery.Offset((page - 1) * perPage).Limit(perPage)
	if err := paginatedQuery.Find(&jids).Error; err != nil {
		log.Error("Failed to retrieve jids", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to retrieve jids.")
		return
	}
	if loadSummary && !boolValue {
		if err := addLoads(c.Request.Context(), jids); err != nil {
			log.Error("Failed to summarize jids", zap.Error(err))
			httputil.NewError(c, http.StatusInternalServerError, "Failed to retrieve jids.")
			return
		}
	}
	for _, job := range jids {
		scope.HideMinions(job.Load.Data)
		scope.HidePillar(job.Load.Data)
	}
	if loadSummary && !boolValue {
		for i := range jids {
			jids[i].Load.Data = summarizeLoad(jids[i].Load.Data)
		}
		if err := nameStarters(c.Request.Context(), jids); err != nil {
			// The jobs themselves matter more.
			log.Warn("Failed to find out who started jobs", zap.Error(err))
		}
	}

	// Generate URLs for next and previous pages
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	host := c.Request.Host
	path := c.Request.URL.Path
	baseURL := fmt.Sprintf("%s://%s%s", scheme, host, path)
	nextPage, previousPage := "", ""
	if page > 1 {
		previousPage = fmt.Sprintf("%s?page=%d&per_page=%d", baseURL, page-1, perPage)
	}
	if int64((page-1)*perPage+len(jids)) < totalCount {
		nextPage = fmt.Sprintf("%s?page=%d&per_page=%d", baseURL, page+1, perPage)
	}

	// Construct the pagination response
	paging := dto.PageResponse{
		PerPage:  int64(perPage),
		NumPages: int64(math.Ceil(float64(totalCount) / float64(perPage))),
		Count:    totalCount,
		Next:     nextPage,
		Previous: previousPage,
	}

	response := dto.JIDPageResponse{
		Results: jids,
		Paging:  paging,
	}

	// Handle the case when no jids are found
	if len(jids) == 0 {
		log.Debug("No jids present", zap.String("filter", filter), zap.String("since", since), zap.String("until", until))
		httputil.NewError(c, http.StatusNotFound, "No jids present.")
		return
	}

	// Log the successful retrieval of the jids
	log.Debug("Successfully retrieved jids",
		zap.String("filter", filter),
		zap.String("since", since),
		zap.String("until", until),
		zap.Int("page", page),
		zap.Int("per_page", perPage),
		zap.Int("result_count", len(jids)),
		zap.Int64("total_count", totalCount))

	// Return the paginated jids
	c.JSON(http.StatusOK, response)
}
