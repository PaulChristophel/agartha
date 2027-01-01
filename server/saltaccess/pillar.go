package saltaccess

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PillarRefusal tells signed-in users why they can't read pillar.
const PillarRefusal = "Permission denied: your Salt permissions don't let you read the pillar of all minions."

// pillarFunctions show the values of pillar. Whoever may run one of them on a minion can read its
// pillar. pillar.ls, pillar.keys and pillar.obfuscate only tell names and types, so they don't count.
var pillarFunctions = []string{"pillar.items", "pillar.data", "pillar.item", "pillar.get", "pillar.fetch", "pillar.raw"}

// These find the functions whose returns hold pillar, in the name of one function as well as in a
// list such as {test.ping,pillar.items}. Go and PostgreSQL read them the same way. Runners show the
// pillar of any minion, and the wheel function shows the files that it comes from, whereas their
// returns belong to the master.
const (
	ranOnMinion = `(^|[^A-Za-z0-9_.])pillar[.]`
	ranOnMaster = `(^|[^A-Za-z0-9_.])(runner[.](pillar[.]|cache[.]pillar)|wheel[.]pillar_roots[.]read)`
)

var (
	ranOnMinionExpression = regexp.MustCompile(ranOnMinion)
	ranOnMasterExpression = regexp.MustCompile(ranOnMaster)
)

const hiddenReturn = "Agartha hides this, because your Salt permissions don't let you read this pillar."

func allowsPillar(functions any) bool {
	return slices.ContainsFunc(pillarFunctions, func(function string) bool { return allowsFunction(functions, function) })
}

// RestrictPillar limits the pillar that the scope opens to where the permissions allow a function
// that shows it. The minions stay the same.
//
//   - "pillar.items", "pillar.*" and ".*" without a target open the pillar of all minions.
//   - {"web*": ["pillar.get"]} opens that of the matching minions.
//   - The runners cache.pillar and pillar.show_pillar show the pillar of any minion, so they open all.
func (s Scope) RestrictPillar(permissions any) Scope {
	entries := entriesOf(permissions)
	s.AllPillar, s.PillarTargets, s.pillar = matching(entries, allowsPillar)
	if allowsRunner(entries, "cache", "pillar") || allowsRunner(entries, "pillar", "show_pillar") {
		s.AllPillar, s.PillarTargets, s.pillar = true, nil, nil
	}
	return s
}

// WithoutPillar takes all pillar out of the scope.
func (s Scope) WithoutPillar() Scope {
	s.AllPillar, s.PillarTargets, s.pillar = false, nil, nil
	if s.cache != nil {
		// The cache holds pillar.
		s.cache = &cacheRights{flush: s.cache.flush, store: s.cache.store}
	}
	return s
}

// SeesPillarOf reports whether the user can read the pillar of a minion, if they can read the minion
// at all. The ID can be "minion:resource".
func (s Scope) SeesPillarOf(id string) bool {
	minion, _, _ := strings.Cut(id, ":")
	return s.AllPillar || s.pillar.match(minion)
}

func (s Scope) pillarSQL(column string) (string, []any) {
	return s.pillar.sql("split_part(" + column + ", ':', 1)")
}

// PillarOf limits a query to minions whose pillar is visible. The column must be a trusted name.
func (s Scope) PillarOf(column string) func(*gorm.DB) *gorm.DB {
	return limit(s.AllPillar, s.pillar, "split_part("+column+", ':', 1)")
}

// MinionData starts a query on the data of the visible minions. Pillar that the user can't read is
// NULL in it, so that filters and sorting can't tell anything about it either.
func (s Scope) MinionData(database *gorm.DB) *gorm.DB {
	if s.AllPillar {
		return s.Minions("minion_id")(database)
	}
	visible, args := s.pillarSQL("minion_id")
	data := fresh(database).Raw("SELECT minion_id, grains, CASE WHEN "+visible+" THEN pillar END AS pillar, id, alter_time FROM vw_salt_minions", args...)
	return s.Minions("minion_id")(database.Table("(?) AS vw_salt_minions", data))
}

// HidesReturn reports whether a return holds pillar that the user can't read. It goes by the
// function, so pillar in the returns of others, such as states and shell commands, stays.
func (s Scope) HidesReturn(fun, id string) bool {
	if s.AllPillar {
		return false
	}
	return ranOnMasterExpression.MatchString(fun) || (ranOnMinionExpression.MatchString(fun) && !s.SeesPillarOf(id))
}

func (s Scope) hidesReturnSQL(fun, id string) (string, []any) {
	visible, args := s.pillarSQL(id)
	return "(" + fun + " ~ '" + ranOnMaster + "' OR (" + fun + " ~ '" + ranOnMinion + "' AND NOT " + visible + "))", args
}

// JobReturns starts a query on the table of returns, limited to the visible ones. What HidesReturn
// tells about is NULL in it, so that filters can't tell anything about it either.
func (s Scope) JobReturns(database *gorm.DB, table string) *gorm.DB {
	if s.AllPillar {
		return database.Table(table).Scopes(s.Returns("id"))
	}
	hidden, args := s.hidesReturnSQL("fun", "id")
	// Whether some returns are a success can only be told from what is hidden.
	returns := fresh(database).Raw(`SELECT fun, jid, id, alter_time, `+
		`CASE WHEN hidden THEN NULL ELSE "return" END AS "return", `+
		`CASE WHEN hidden THEN NULL ELSE full_ret END AS full_ret, `+
		`CASE WHEN hidden THEN `+model.Succeeded+`::text ELSE success::text END AS success `+
		`FROM (SELECT *, `+hidden+` AS hidden FROM ?) AS stored`, append(args, clause.Table{Name: table})...)
	return database.Table("(?) AS salt_returns", returns).Scopes(s.Returns("id"))
}

// MarkHidden marks the returns that HidesReturn tells about.
func (s Scope) MarkHidden(returns []model.SaltReturn) {
	for i := range returns {
		returns[i].PillarHidden = s.HidesReturn(returns[i].Fun, returns[i].ID)
	}
}

// JobLoads starts a query on the table of jobs for filters on their loads. Salt stores the return
// with the job for runners and for what minions run on their own. HidePillar does the same to loads
// that were read.
func (s Scope) JobLoads(database *gorm.DB, table string, jsonb bool) *gorm.DB {
	if s.AllPillar || !jsonb {
		return database.Table(table)
	}
	const outer, inner = `COALESCE("load" ->> 'fun', '')`, `COALESCE("load" #>> '{return,fun}', '')`
	hidden, args := s.hidesReturnSQL(outer, `COALESCE("load" ->> 'id', '')`)
	jobs := fresh(database).Raw(`SELECT jid, alter_time, CASE WHEN jsonb_typeof("load") <> 'object' THEN "load" `+
		`WHEN `+outer+` !~ '`+ranOnMinion+`' AND `+inner+` ~ '`+ranOnMaster+`' THEN "load" #- '{return,return}' `+
		`WHEN `+hidden+` THEN "load" - 'return' ELSE "load" END AS "load" FROM ?`,
		append(args, clause.Table{Name: table})...)
	return database.Table("(?) AS jids", jobs)
}

// HidePillar takes pillar that the user can't read out of the stored load of a job.
func (s Scope) HidePillar(load any) {
	object, ok := load.(map[string]any)
	if s.AllPillar || !ok {
		return
	}
	if _, stored := object["return"]; !stored {
		return
	}
	outer := functionText(object["fun"])
	if inner, ok := object["return"].(map[string]any); ok && !ranOnMinionExpression.MatchString(outer) &&
		ranOnMasterExpression.MatchString(functionText(inner["fun"])) {
		inner["return"] = hiddenReturn
		return
	}
	id, _ := object["id"].(string)
	if s.HidesReturn(outer, id) {
		object["return"] = hiddenReturn
	}
}

// functionText joins the functions of a job that ran several.
func functionText(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case []any:
		names := make([]string, len(value))
		for i, item := range value {
			names[i], _ = item.(string)
		}
		return strings.Join(names, ",")
	}
	return ""
}

func fresh(database *gorm.DB) *gorm.DB {
	return database.Session(&gorm.Session{NewDB: true})
}

// RequireAllPillar refuses users who can't read the pillar of all minions, for data that can hold
// any of it.
func RequireAllPillar(c *gin.Context) {
	if !From(c).AllPillar {
		httputil.NewError(c, http.StatusForbidden, PillarRefusal)
		c.Abort()
		return
	}
	c.Next()
}
