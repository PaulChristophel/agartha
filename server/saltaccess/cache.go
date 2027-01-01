package saltaccess

import (
	"net/http"
	"strings"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const onlyMinionCacheKey = "salt_cache_only_minions"

// cacheRights are the functions of Salt's cache runner that the user may run.
type cacheRights struct {
	fetch, flush, store bool
}

// RestrictCache opens Salt's cache as far as the permissions allow the runner functions that do the
// same: cache.fetch to read it, cache.flush to delete from it and cache.store to write to it. Access
// to all minions then no longer lets the user change the cache.
func (s Scope) RestrictCache(permissions any) Scope {
	entries := entriesOf(permissions)
	s.cache = &cacheRights{
		fetch: allowsRunner(entries, "cache", "fetch"),
		flush: allowsRunner(entries, "cache", "flush"),
		store: allowsRunner(entries, "cache", "store"),
	}
	return s
}

// FetchesCache reports whether the user can read Salt's cache, which holds the grains and pillar of
// all minions. Whoever can read all of that anyway needs no permission for the runner.
func (s Scope) FetchesCache() bool {
	return (s.Full() && s.AllPillar) || (s.cache != nil && s.cache.fetch)
}

// FlushesCache reports whether the user can delete from Salt's cache.
func (s Scope) FlushesCache() bool {
	if s.cache == nil {
		return s.Full()
	}
	return s.cache.flush
}

// StoresCache reports whether the user can write to Salt's cache.
func (s Scope) StoresCache() bool {
	if s.cache == nil {
		return s.Full()
	}
	return s.cache.store
}

// RequireCacheFetch refuses users who can't read Salt's cache.
func RequireCacheFetch(c *gin.Context) {
	scope := From(c)
	message := "Permission denied: this needs access to all minions and jobs in Salt, or its permission for the runner cache.fetch."
	if scope.Full() {
		message = PillarRefusal
	}
	requireCache(c, scope.FetchesCache(), message)
}

// RequireCacheRefresh refuses users who can read neither all minions nor Salt's cache.
func RequireCacheRefresh(c *gin.Context) {
	scope := From(c)
	requireCache(c, scope.Full() || scope.FetchesCache(), "Permission denied: this needs access to all minions and jobs in Salt.")
}

// RequireCacheFlush refuses users who can't delete from Salt's cache.
func RequireCacheFlush(c *gin.Context) {
	requireCache(c, From(c).FlushesCache(), "Permission denied: deleting from Salt's cache needs Salt's permission for the runner cache.flush.")
}

// RequireCacheStore refuses users who can't write to Salt's cache.
func RequireCacheStore(c *gin.Context) {
	requireCache(c, From(c).StoresCache(), "Permission denied: writing to Salt's cache needs Salt's permission for the runner cache.store.")
}

func requireCache(c *gin.Context, allowed bool, refusal string) {
	if !allowed {
		httputil.NewError(c, http.StatusForbidden, refusal)
		c.Abort()
		return
	}
	c.Next()
}

// OnlyMinionCache limits what the request can delete from Salt's cache to the entries of minions.
func OnlyMinionCache(c *gin.Context) { c.Set(onlyMinionCacheKey, true) }

// DeletableCache starts a query on the entries of Salt's cache that the request can delete.
func DeletableCache(c *gin.Context, database *gorm.DB, table string) *gorm.DB {
	query := Cache(database, table)
	if c.GetBool(onlyMinionCacheKey) {
		// Salt 3008 has shared banks for these, and older releases one bank for each minion.
		query = query.Where("(bank LIKE 'minions/%' OR bank IN ('grains', 'pillar', 'mine'))")
	}
	return query
}

// DeletesBank tells whether the request can delete a whole bank of Salt's cache.
func DeletesBank(c *gin.Context, bank string) bool {
	minion, own := strings.CutPrefix(bank, "minions/")
	return !c.GetBool(onlyMinionCacheKey) || (own && minion != "")
}
