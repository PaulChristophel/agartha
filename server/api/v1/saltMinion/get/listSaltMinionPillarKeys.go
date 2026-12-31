package saltMinion

import (
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/PaulChristophel/agartha/server/dto"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ListSaltMinionPillarKeys func retrieves the list of JSON keys from the materialized view with optional filtering and pagination
//
//	@Summary		Retrieve the list of JSON keys from the salt_minions pillar with optional filtering and pagination
//	@Description	Retrieve the list of JSON keys from the salt_minions pillar with optional filtering and pagination. It only has the keys of minions whose pillar the user can read.
//	@Tags			SaltMinion
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	dto.SaltMinionPillarKeyResponse
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/api/v1/salt_minion/pillar_keys [get]
//	@Param			exact_includes	query	string	false	"Comma separated list of exact patterns to include"
//	@Param			like_includes	query	string	false	"Comma separated list of like patterns to include"
//	@Param			exact_excludes	query	string	false	"Comma separated list of exact patterns to exclude"
//	@Param			like_excludes	query	string	false	"Comma separated list of like patterns to exclude"
//	@Param			page			query	int		false	"Page number of results to retrieve"
//	@Param			per_page		query	int		false	"Number of items per page"
//	@Security		Bearer
func ListSaltMinionPillarKeys(c *gin.Context) {
	log := logger.GetLogger()
	var pillarKeys []string

	// Read query parameters
	exactIncludes := c.Query("exact_includes")
	likeIncludes := c.Query("like_includes")
	exactExcludes := c.Query("exact_excludes")
	likeExcludes := c.Query("like_excludes")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "50"))

	log.Info("Received request to get salt minions pillar keys",
		zap.String("exact_includes", exactIncludes),
		zap.String("like_includes", likeIncludes),
		zap.String("exact_excludes", exactExcludes),
		zap.String("like_excludes", likeExcludes),
		zap.Int("page", page),
		zap.Int("per_page", perPage))

	// Create the base query
	query := pillarKeyList.visible(c)

	// Apply exact includes if provided
	if exactIncludes != "" {
		exactIncludePatterns := strings.Split(exactIncludes, ",")
		for _, pattern := range exactIncludePatterns {
			query = query.Where("path = ?", pattern)
		}
		log.Debug("Applied exact includes", zap.Strings("exact_includes", exactIncludePatterns))
	}

	// Apply like includes if provided
	if likeIncludes != "" {
		likeIncludePatterns := strings.Split(likeIncludes, ",")
		for _, pattern := range likeIncludePatterns {
			query = query.Where("path LIKE ?", "%"+pattern+"%")
		}
		log.Debug("Applied like includes", zap.Strings("like_includes", likeIncludePatterns))
	}

	// Apply exact excludes if provided
	if exactExcludes != "" {
		exactExcludePatterns := strings.Split(exactExcludes, ",")
		for _, pattern := range exactExcludePatterns {
			query = query.Where("path != ?", pattern)
		}
		log.Debug("Applied exact excludes", zap.Strings("exact_excludes", exactExcludePatterns))
	}

	// Apply like excludes if provided
	if likeExcludes != "" {
		likeExcludePatterns := strings.Split(likeExcludes, ",")
		for _, pattern := range likeExcludePatterns {
			query = query.Where("path NOT LIKE ?", "%"+pattern+"%")
		}
		log.Debug("Applied like excludes", zap.Strings("like_excludes", likeExcludePatterns))
	}

	// Get the total count for pagination
	var totalCount int64
	if err := query.Count(&totalCount).Error; err != nil {
		log.Error("Failed to count salt minions pillar keys", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to count salt minions pillar keys.")
		return
	}

	// Get the raw SQL query and log it
	sql := query.Statement.SQL.String()
	args := query.Statement.Vars
	log.Debug("Generated SQL query", zap.String("sql", sql), zap.Any("args", args))

	// Apply pagination
	query = query.Order("path").Offset((page - 1) * perPage).Limit(perPage)

	// Execute the query to fetch pillar keys
	if err := query.Find(&pillarKeys).Error; err != nil {
		log.Error("Failed to fetch salt minions pillar keys", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to fetch salt minions pillar keys.")
		return
	}

	// If no pillar keys are present, return an error
	if len(pillarKeys) == 0 {
		log.Debug("No pillar keys present in the materialized view")
		httputil.NewError(c, http.StatusNotFound, "No pillar keys present in the materialized view.")
		return
	}

	// Prepare the pagination response
	paging := dto.PageResponse{
		PerPage:  int64(perPage),
		NumPages: int64(math.Ceil(float64(totalCount) / float64(perPage))),
		Count:    totalCount,
	}

	// Construct and return the structured response
	response := dto.SaltMinionPillarKeyResponse{
		Paging:  paging,
		Results: pillarKeys,
	}

	log.Debug("Successfully retrieved salt minions pillar keys", zap.Int("count", len(pillarKeys)))
	// Return the paginated list of data keys
	c.JSON(http.StatusOK, response)
}
