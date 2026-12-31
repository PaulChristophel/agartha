package saltEvent

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/api/validate"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/dto"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltfilter"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// GetSaltEvents func get all SaltEvents
//
//	@Summary		Get a list of all salt events (paginated).
//	@Description	Get all SaltEvents
//	@Tags			SaltEvent
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	dto.SaltEventPageResponse
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/api/v1/salt_event [get]
//	@Param			tag				query	string	false	"tag of the event sent to the master (Supports wildcards * and ? for single char matches.)"
//	@Param			master_id		query	string	false	"id of the master that received the event"
//	@Param			load_data		query	bool	false	"Load the data field. This defaults to false for performance reasons"
//	@Param			data_match		query	string	false	"Match operation for the JSONB data field."	Enums(key_exists,string_equals,key_field_equals)
//	@Param			data_filter		query	string	false	"Object key used by key_exists or root string used by string_equals."
//	@Param			data_key		query	string	false	"Top-level object key used by key_field_equals."
//	@Param			data_field		query	string	false	"Field immediately below data_key used by key_field_equals."
//	@Param			data_value		query	string	false	"Value used by key_field_equals."
//	@Param			data_value_type	query	string	false	"Type of data_value used by key_field_equals."	Enums(string,bool,int,float,null)
//	@Param			data_query		query	string	false	"JSON data query with logic (and/or) and typed clauses. Each clause supports root, key, or any_key scope; any_key may specify a container_path; path selects a nested value; and operators include eq, ne, gt, gte, lt, lte, contains, icontains, regex, includes, exists, or not_exists. For a list, contains, icontains and regex look at its items, and includes finds a whole item."
//	@Param			fun				query	string	false	"Filter items by function, also one that ran together with others (Supports wildcards * and ? for single char matches.)"
//	@Param			args			query	string	false	"Filter items by words that the arguments contain, in any order and case. Keyword arguments read as name=value, such as test=True."
//	@Param			since			query	string	false	"Filter items from this date (RFC3339 format)."
//	@Param			until			query	string	false	"Filter items up to this date (RFC3339 format)."
//	@Param			page			query	int		false	"Page number of results to retrieve"
//	@Param			per_page		query	int		false	"restrict to X results"
//	@Param			order_by		query	string	false	"Order by column(s). Comma separated list of columns to order by (e.g. tag,master_id desc)"
//	@Security		Bearer
func GetSaltEvents(c *gin.Context) {
	db := db.DB.WithContext(c.Request.Context()).Table(table)
	log := logger.GetLogger()
	var saltEvents []model.SaltEvent

	tag := c.Query("tag")
	masterID := c.Query("master_id")
	loadData := c.Query("load_data")
	dataMatch, hasDataMatch := c.GetQuery("data_match")
	dataFilter, hasDataFilter := c.GetQuery("data_filter")
	dataKey, hasDataKey := c.GetQuery("data_key")
	dataField, hasDataField := c.GetQuery("data_field")
	dataValue, hasDataValue := c.GetQuery("data_value")
	dataValueType, hasDataValueType := c.GetQuery("data_value_type")
	dataQuery, hasDataQuery := c.GetQuery("data_query")
	since := c.Query("since")
	until := c.Query("until")

	log.Debug("Received request to get salt events",
		zap.String("tag", tag),
		zap.String("master_id", masterID),
		zap.String("load_data", loadData),
		zap.String("data_match", dataMatch),
		zap.Int("data_filter_length", len(dataFilter)),
		zap.Int("data_key_length", len(dataKey)),
		zap.Int("data_field_length", len(dataField)),
		zap.String("data_value_type", dataValueType),
		zap.Int("data_query_length", len(dataQuery)),
		zap.String("since", since),
		zap.String("until", until),
	)

	boolValue, err := strconv.ParseBool(loadData)
	if err != nil {
		boolValue = false
		log.Debug("Invalid load_data value, defaulting to false", zap.Error(err))
	} else {
		log.Debug("Parsed load_data successfully", zap.Bool("load_data", boolValue))
	}

	selection := []string{"id", "tag", "alter_time", "master_id"}
	if boolValue {
		selection = append(selection, "data")
	}

	page, err := positiveQueryInt(c, "page", 1)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	limit, err := positiveQueryInt(c, "per_page", 50)
	if err != nil {
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}

	if limit > 1000 {
		limit = 1000
		log.Debug("Limit exceeds maximum, setting to 1000")
	}
	if boolValue && limit > 10 {
		limit = 10
		log.Debug("Limit exceeds maximum for detailed data, setting to 10")
	}

	filterQuery := db.Select(selection).Model(&model.SaltEvent{})
	filterQuery, err = applyDataFilter(filterQuery, dataFilterOptions{
		Match:        dataMatch,
		Filter:       dataFilter,
		Key:          dataKey,
		Field:        dataField,
		Value:        dataValue,
		ValueType:    dataValueType,
		HasMatch:     hasDataMatch,
		HasFilter:    hasDataFilter,
		HasKey:       hasDataKey,
		HasField:     hasDataField,
		HasValue:     hasDataValue,
		HasValueType: hasDataValueType,
	}, useJSONB)
	if err != nil {
		log.Debug("Invalid data filter", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	filterQuery, err = applyAdvancedDataFilter(filterQuery, dataQuery, hasDataQuery, useJSONB)
	if err != nil {
		log.Debug("Invalid advanced data filter", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	filterQuery, err = saltfilter.Function(filterQuery, saltfilter.EventFunction, c.Query("fun"), useJSONB)
	if err != nil {
		log.Debug("Invalid filter for what ran", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	filterQuery, err = saltfilter.Arguments(filterQuery, saltfilter.EventArguments, c.Query("args"), useJSONB)
	if err != nil {
		log.Debug("Invalid filter for what ran", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	if tag != "" {
		if strings.Contains(tag, "*") {
			filterQuery = filterQuery.Where("tag LIKE ?", strings.ReplaceAll(tag, "*", "%"))
		} else if strings.Contains(tag, "?") {
			filterQuery = filterQuery.Where("tag LIKE ?", strings.ReplaceAll(tag, "?", "_"))
		} else {
			filterQuery = filterQuery.Where("tag = ?", tag)
		}
		log.Debug("Applied tag filter", zap.String("tag", tag))
	}
	if masterID != "" {
		if strings.Contains(masterID, "*") {
			pattern := strings.ReplaceAll(masterID, "_", "\\_")
			filterQuery = filterQuery.Where("master_id LIKE ?", strings.ReplaceAll(pattern, "*", "%"))
		} else if strings.Contains(masterID, "?") {
			pattern := strings.ReplaceAll(masterID, "_", "\\_")
			filterQuery = filterQuery.Where("master_id LIKE ?", strings.ReplaceAll(pattern, "?", "_"))
		} else {
			filterQuery = filterQuery.Where("master_id = ?", masterID)
		}
		log.Debug("Applied master_id filter", zap.String("master_id", masterID))
	}

	if since != "" {
		fromTime, err := time.Parse(time.RFC3339, since)
		if err != nil {
			log.Debug("Invalid since date format", zap.Error(err))
			httputil.NewError(c, http.StatusBadRequest, "invalid 'since' date format")
			return
		}
		filterQuery = filterQuery.Where("alter_time >= ?", fromTime)
	} else {
		defaultSince := time.Now().Add(-24 * time.Hour * 7)
		filterQuery = filterQuery.Where("alter_time >= ?", defaultSince)
		log.Debug("Applied default since date", zap.Time("default_since", defaultSince))
	}
	if until != "" {
		toTime, err := time.Parse(time.RFC3339, until)
		if err != nil {
			log.Debug("Invalid until date format", zap.Error(err))
			httputil.NewError(c, http.StatusBadRequest, "invalid 'until' date format")
			return
		}
		filterQuery = filterQuery.Where("alter_time <= ?", toTime)
		log.Debug("Applied until date", zap.Time("until", toTime))
	}

	validColumns := []string{
		"id",
		"tag",
		"alter_time",
		"master_id",
	}
	orderBy := c.Query("order_by")
	validatedOrderBy, err := validate.OrderBy(orderBy, validColumns, "", []string{})
	if err != nil {
		log.Debug("Invalid order_by value", zap.Error(err))
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	if validatedOrderBy != "" {
		// Break ties, or rows with equal values could repeat or go missing between pages.
		filterQuery = filterQuery.Order(validatedOrderBy + ", id desc")
	} else {
		filterQuery = filterQuery.Order("id desc")
	}

	var totalCount int64
	if err := filterQuery.Count(&totalCount).Error; err != nil {
		log.Error("Failed to count salt events", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to count salt events.")
		return
	}

	resultsQuery := filterQuery.Offset((page - 1) * limit).Limit(limit)
	if err := resultsQuery.Find(&saltEvents).Error; err != nil {
		log.Error("Failed to retrieve salt events", zap.Error(err))
		httputil.NewError(c, http.StatusInternalServerError, "Failed to retrieve salt events.")
		return
	}

	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	host := c.Request.Host
	path := c.Request.URL.Path
	baseURL := fmt.Sprintf("%s://%s%s", scheme, host, path)

	var nextPage, previousPage string
	if page > 1 {
		previousPage = fmt.Sprintf("%s?page=%d&per_page=%d", baseURL, page-1, limit)
	}
	if int64((page-1)*limit+len(saltEvents)) < totalCount {
		nextPage = fmt.Sprintf("%s?page=%d&per_page=%d", baseURL, page+1, limit)
	}

	paging := dto.PageResponse{
		PerPage:  int64(limit),
		NumPages: int64(math.Ceil(float64(totalCount) / float64(limit))),
		Count:    totalCount,
		Next:     nextPage,
		Previous: previousPage,
	}

	response := dto.SaltEventPageResponse{
		Results: saltEvents,
		Paging:  paging,
	}

	if len(saltEvents) == 0 {
		log.Debug("No salt_events found")
		httputil.NewError(c, http.StatusNotFound, "No salt_events present.")
		return
	}

	log.Debug("Returning salt_events", zap.Int("count", len(saltEvents)))
	c.JSON(http.StatusOK, response)
}

func positiveQueryInt(c *gin.Context, name string, defaultValue int) (int, error) {
	value, err := strconv.Atoi(c.DefaultQuery(name, strconv.Itoa(defaultValue)))
	if err != nil || value < 1 {
		return 0, fmt.Errorf("invalid %s parameter", name)
	}
	return value, nil
}
