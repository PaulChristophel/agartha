package admin

import (
	"net/http"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/gin-gonic/gin"
)

// StoredTable tells how much a table of Salt holds.
type StoredTable struct {
	Name string `json:"name" example:"salt_returns"`
	// Bytes includes the indexes.
	Bytes int64 `json:"bytes" example:"73400320"`
	// Rows is an estimate of the database. It is null until the database made one.
	Rows *int64 `json:"rows" example:"120000"`
	// Oldest is null if the table is empty.
	Oldest *time.Time `json:"oldest"`
	// KeepDays is after how many days Agartha deletes rows, or 0 if it doesn't.
	KeepDays int `json:"keep_days" example:"90"`
}

// storage measures the tables of Salt that grow all the time.
//
//	@Summary		Show how much Salt stored.
//	@Description	Returns the size, the estimated number of rows and the oldest row of the tables with jobs, returns and events, and after how many days Agartha deletes their rows.
//	@Tags			Administration
//	@Produce		json
//	@Success		200	{array}		StoredTable
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/admin/storage [get]
//	@Security		Bearer
func (h handler) storage(c *gin.Context) {
	keep := config.Current().Cleanup
	database := h.database.WithContext(c.Request.Context())
	tables := []StoredTable{
		{Name: h.tables.JIDs, KeepDays: keep.JobsDays},
		{Name: h.tables.SaltReturns, KeepDays: keep.JobsDays},
		{Name: h.tables.SaltEvents, KeepDays: keep.EventsDays},
	}
	for i := range tables {
		table := &tables[i]
		var size struct {
			Bytes int64
			Rows  *int64
		}
		err := database.Raw(`SELECT pg_total_relation_size(oid) AS bytes,
			CASE WHEN reltuples >= 0 THEN reltuples::bigint END AS rows FROM pg_class WHERE oid = to_regclass(?)`, table.Name).Scan(&size).Error
		if err == nil {
			err = database.Table(table.Name).Select("MIN(alter_time)").Row().Scan(&table.Oldest)
		}
		if err != nil {
			fail(c, "measure the table "+table.Name, err)
			return
		}
		table.Bytes, table.Rows = size.Bytes, size.Rows
	}
	c.JSON(http.StatusOK, tables)
}
