package saltMinion

import (
	"fmt"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// keyList describes a materialized view that lists the keys of all minions.
type keyList struct {
	view      string
	column    string
	key       string
	separator string
}

var (
	grainsKeyList = keyList{view: "mat_salt_minions_grains_keys", column: "grains", key: "entry.key", separator: ":"}
	pillarKeyList = keyList{view: "mat_salt_minions_pillar_keys", column: "pillar", key: "'''' || entry.key || ''''", separator: "."}
)

// visible starts a query on the list. Users who can't read all minions, or not the pillar of all, get
// the keys of those they can read, since the names of the others can give something away.
func (l keyList) visible(c *gin.Context) *gorm.DB {
	scope := saltaccess.From(c)
	ofPillar := l == pillarKeyList
	if scope.AllMinions && (!ofPillar || scope.AllPillar) {
		return db.DB.WithContext(c.Request.Context()).Table(l.view)
	}
	minions := db.DB.WithContext(c.Request.Context()).Table("vw_salt_minions").
		Select(l.column + " AS document").
		Where("jsonb_typeof(" + l.column + ") = 'object'").
		Where(`POSITION('\u0000' IN ` + l.column + `::text) = 0`).
		Scopes(scope.Minions("minion_id"))
	if ofPillar {
		minions = minions.Scopes(scope.PillarOf("minion_id"))
	}
	keys := db.DB.WithContext(c.Request.Context()).Raw(fmt.Sprintf(`WITH RECURSIVE json_tree AS (
	SELECT entry.value, %[1]s AS path
	FROM (?) AS minions, LATERAL jsonb_each(minions.document) AS entry
	UNION ALL
	SELECT entry.value, json_tree.path || '%[2]s' || %[1]s AS path
	FROM json_tree, LATERAL jsonb_each(json_tree.value) AS entry
	WHERE jsonb_typeof(json_tree.value) = 'object'
)
SELECT DISTINCT path
FROM json_tree
WHERE jsonb_typeof(value) IN ('string', 'number', 'boolean', 'array')
ORDER BY path`, l.key, l.separator), minions)
	return db.DB.WithContext(c.Request.Context()).Table("(?) AS keys", keys)
}
