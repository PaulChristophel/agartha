// Package saltaccess limits what users can read to the minions that Salt lets them run commands on.
package saltaccess

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const contextKey = "salt_access"

// credentialBanks of Salt's cache hold sign-in tokens and the master's private keys. Whether they
// are in the cache table depends on how Salt is set up.
var credentialBanks = []string{"tokens", "master_keys"}

// reported holds the targets that the log already names.
var reported sync.Map

// Scope is what a user can read. The zero value allows nothing.
type Scope struct {
	// AllMinions and AllJobs mean that the minions don't matter.
	AllMinions bool
	AllJobs    bool
	// Targets are the minion matchers that apply, as written in Salt's configuration.
	Targets []string
	// MasterCommands means that the user can run any command on the master and on all minions. The
	// master controls every minion, so the first must not be offered without the second.
	MasterCommands bool
	// AllPillar means that the user can read the pillar of all minions that they can read. It is only
	// false after RestrictPillar or WithoutPillar, or without any permissions.
	AllPillar bool
	// PillarTargets are the minion matchers that apply to pillar otherwise.
	PillarTargets []string
	// AllStates means that the user can apply states to all minions. Like MasterCommands, it follows
	// Salt for everyone.
	AllStates bool
	// StateTargets are the minion matchers that apply to states otherwise, including those that only
	// Salt can evaluate.
	StateTargets []string
	states       anyOf
	minions      anyOf
	pillar       anyOf
	// cache is nil without RestrictCache.
	cache *cacheRights
}

// Everything is the scope of administrators for reading. What they can run is up to Salt.
func Everything() Scope {
	return Scope{AllMinions: true, AllJobs: true, AllPillar: true}
}

// Full reports whether the user can read data that doesn't belong to one minion, such as events.
func (s Scope) Full() bool {
	return s.AllMinions && s.AllJobs
}

// Parse reads the permissions that Salt returns at login.
//
//   - A function without a target, such as "test.*", may run everywhere, so it opens all minions,
//     unless RestrictMinions limits it.
//   - {"web*": ["test.*"]} opens the matching minions.
//   - Runners that read from the master open what they can show: jobs.lookup_jid all jobs, and
//     cache.grains with cache.pillar all minions.
//
// The scope opens the pillar of these minions too, unless RestrictPillar limits it.
func Parse(permissions any) Scope {
	entries := entriesOf(permissions)
	scope := parseReading(entries, grantsAnything)
	// Being able to read all minions isn't enough: "test.ping" opens that too.
	scope.MasterCommands = allowsRunner(entries, "salt", "cmd") && allowsOnAllMinions(entries, "cmd.exec_code_all")
	applies := func(functions any) bool { return allowsFunction(functions, "state.apply") }
	scope.AllStates, _, scope.states = matching(entries, applies)
	if !scope.AllStates {
		scope.StateTargets = written(entries, applies)
	}
	return scope
}

func entriesOf(permissions any) []any {
	if entries, ok := permissions.([]any); ok {
		return entries
	}
	return []any{permissions}
}

func parseReading(entries []any, counts func(functions any) bool) Scope {
	all, targets, minions := matching(entries, counts)
	if all {
		return Everything()
	}
	return Scope{
		AllJobs:    allowsRunner(entries, "jobs", "lookup_jid"),
		AllMinions: allowsRunner(entries, "cache", "grains") && allowsRunner(entries, "cache", "pillar"),
		AllPillar:  true,
		Targets:    targets,
		minions:    minions,
	}
}

// matching returns the minions on which the permissions grant functions that count: all of them, or
// those that match the targets.
func matching(entries []any, counts func(functions any) bool) (all bool, targets []string, minions anyOf) {
	var exact names
	for _, entry := range entries {
		switch entry := entry.(type) {
		case string:
			if !strings.HasPrefix(entry, "@") && counts(entry) {
				return true, nil, nil
			}
		case map[string]any:
			// Salt ignores entries with several keys.
			if len(entry) != 1 {
				continue
			}
			for expression, functions := range entry {
				if strings.HasPrefix(expression, "@") || !counts(functions) || slices.Contains(targets, expression) {
					continue
				}
				if expression == "*" {
					return true, nil, nil
				}
				parsed, err := parseTarget(expression)
				if err != nil {
					// Permissions are read with every request, so once is enough.
					if _, known := reported.LoadOrStore(expression, true); !known {
						logger.GetLogger().Warn("Salt permission ignored for reading: target not supported",
							zap.String("target", expression), zap.Error(err))
					}
					continue
				}
				targets = append(targets, expression)
				// Generated rules can list many minions, which the database finds faster together.
				if ids, ok := parsed.(names); ok {
					exact = append(exact, ids...)
				} else {
					minions = append(minions, parsed)
				}
			}
		}
	}
	if len(exact) > 0 {
		minions = append(minions, exact)
	}
	return false, targets, minions
}

// written returns the targets of the permissions that grant functions that count, as they are written.
func written(entries []any, counts func(functions any) bool) []string {
	var targets []string
	for _, entry := range entries {
		rule, ok := entry.(map[string]any)
		if !ok || len(rule) != 1 {
			continue
		}
		for expression, functions := range rule {
			if !strings.HasPrefix(expression, "@") && counts(functions) && !slices.Contains(targets, expression) {
				targets = append(targets, expression)
			}
		}
	}
	return targets
}

func grantsAnything(functions any) bool {
	switch functions := functions.(type) {
	case string:
		return strings.TrimSpace(functions) != ""
	case []any:
		return slices.ContainsFunc(functions, grantsAnything)
	case map[string]any:
		return len(functions) == 1
	}
	return false
}

// allowsRunner follows spec_check of Salt. Rules that depend on arguments don't count.
func allowsRunner(entries []any, module, function string) bool {
	return slices.ContainsFunc(entries, func(entry any) bool {
		switch entry := entry.(type) {
		case string:
			return entry == "@runner" || entry == "@runners" || entry == "@"+module
		case map[string]any:
			if len(entry) != 1 {
				return false
			}
			return allowsFunction(entry["@runner"], module+"."+function) ||
				allowsFunction(entry["@runners"], module+"."+function) ||
				allowsFunction(entry["@"+module], function)
		}
		return false
	})
}

// allowsOnAllMinions only counts rules for every minion, not several that together match them all.
func allowsOnAllMinions(entries []any, function string) bool {
	return slices.ContainsFunc(entries, func(entry any) bool {
		switch entry := entry.(type) {
		case string:
			return !strings.HasPrefix(entry, "@") && allowsFunction(entry, function)
		case map[string]any:
			return len(entry) == 1 && allowsFunction(entry["*"], function)
		}
		return false
	})
}

func allowsFunction(rules any, function string) bool {
	switch rules := rules.(type) {
	case string:
		if strings.TrimSpace(rules) == "" {
			return false
		}
		// Salt only ties the start of the expression.
		expression, err := regexp.Compile("^(?:" + rules + ")")
		return err == nil && expression.MatchString(function)
	case []any:
		return slices.ContainsFunc(rules, func(rule any) bool { return allowsFunction(rule, function) })
	}
	return false
}

// Set stores the scope of the signed-in user for the handlers.
func Set(c *gin.Context, scope Scope) {
	c.Set(contextKey, scope)
}

// From returns the scope of the signed-in user. Without one, nothing can be read.
func From(c *gin.Context) Scope {
	value, _ := c.Get(contextKey)
	scope, _ := value.(Scope)
	return scope
}

// RequireFull refuses users who may only read some minions.
func RequireFull(c *gin.Context) {
	if !From(c).Full() {
		httputil.NewError(c, http.StatusForbidden, "Permission denied: this needs access to all minions and jobs in Salt.")
		c.Abort()
		return
	}
	c.Next()
}

// Minions limits a query to visible minions. The column must be a trusted name. It can hold
// "minion:resource" IDs, which belong to the minion.
func (s Scope) Minions(column string) func(*gorm.DB) *gorm.DB {
	return limit(s.AllMinions, s.minions, "split_part("+column+", ':', 1)")
}

// Returns limits a query to the job results of visible minions.
func (s Scope) Returns(column string) func(*gorm.DB) *gorm.DB {
	return limit(s.AllJobs, s.minions, column)
}

func limit(all bool, minions anyOf, column string) func(*gorm.DB) *gorm.DB {
	return func(query *gorm.DB) *gorm.DB {
		if all {
			return query
		}
		sql, args := minions.sql(column)
		return query.Where(sql, args...)
	}
}

// Jobs limits a query on the jobs table to jobs that visible minions were targeted by or answered.
// Jobs stored as text don't show before the first answer.
func (s Scope) Jobs(returnsTable string, jsonb bool) func(*gorm.DB) *gorm.DB {
	return func(query *gorm.DB) *gorm.DB {
		if s.AllJobs {
			return query
		}
		answered, args := s.minions.sql("answer.id")
		condition := "EXISTS (SELECT 1 FROM (SELECT jid AS wanted) AS job JOIN ? AS answer ON answer.jid = job.wanted WHERE " + answered + ")"
		args = append([]any{clause.Table{Name: returnsTable}}, args...)
		if jsonb {
			targeted, targetedArgs := s.minions.sql("targeted.id")
			condition += ` OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(CASE ` +
				`WHEN jsonb_typeof("load" -> 'Minions') = 'array' THEN "load" -> 'Minions' ` +
				`WHEN jsonb_typeof("load" -> 'minions') = 'array' THEN "load" -> 'minions' ` +
				`ELSE '[]'::jsonb END) AS targeted(id) WHERE ` + targeted + `)`
			args = append(args, targetedArgs...)
		}
		return query.Where("("+condition+")", args...)
	}
}

// SeesMinion reports whether the user can read a minion.
func (s Scope) SeesMinion(id string) bool {
	return s.AllMinions || s.minions.match(id)
}

// Commands returns the scope with what another one can run.
func (s Scope) Commands(from Scope) Scope {
	s.MasterCommands, s.AllStates, s.StateTargets, s.states = from.MasterCommands, from.AllStates, from.StateTargets, from.states
	return s
}

// SeesJobsOf reports whether the user can read the job results of a minion.
func (s Scope) SeesJobsOf(id string) bool {
	return s.AllJobs || s.minions.match(id)
}

// HideMinions takes the names of other minions out of the stored load of a job.
func (s Scope) HideMinions(load any) {
	object, ok := load.(map[string]any)
	if s.AllJobs || !ok {
		return
	}
	for _, key := range []string{"Minions", "minions", "tgt"} {
		if list, ok := object[key].([]any); ok {
			object[key] = slices.DeleteFunc(list, func(value any) bool {
				id, ok := value.(string)
				return !ok || !s.SeesJobsOf(id)
			})
		}
	}
}

// Cache starts a query on Salt's cache table that leaves out credentials.
func Cache(database *gorm.DB, table string) *gorm.DB {
	return database.Table(table).Where("bank NOT IN ?", credentialBanks)
}

// IsCredentialBank reports whether a bank of Salt's cache must not be written by users.
func IsCredentialBank(bank string) bool {
	return slices.Contains(credentialBanks, bank)
}
