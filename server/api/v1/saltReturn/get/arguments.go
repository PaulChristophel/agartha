package saltReturn

import (
	"context"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/model/custom"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltargs"
	"github.com/PaulChristophel/agartha/server/saltfilter"
)

// addArguments fills in the arguments of returns that were already selected. A separate query reads
// only these returns, whereas the main query could read the output of all that it sorts.
func addArguments(ctx context.Context, returns []model.SaltReturn) error {
	if len(returns) == 0 {
		return nil
	}
	keys := make([][]any, len(returns))
	for i, row := range returns {
		keys[i] = []any{row.JID, row.ID}
	}
	var rows []struct {
		JID       string `gorm:"column:jid"`
		ID        string
		Arguments custom.JSON
	}
	err := db.DB.WithContext(ctx).Table(table).
		Select(`jid, id, COALESCE(`+saltfilter.ReturnArguments+`, '[]'::jsonb) AS arguments`).
		Where("(jid, id) IN ?", keys).Scan(&rows).Error
	if err != nil {
		return err
	}
	type key struct{ jid, id string }
	arguments := make(map[key]any, len(rows))
	for _, row := range rows {
		arguments[key{row.JID, row.ID}] = row.Arguments.Data
	}
	for i, row := range returns {
		returns[i].Arguments = saltargs.Text(saltargs.Functions(row.Fun), arguments[key{row.JID, row.ID}])
	}
	return nil
}
