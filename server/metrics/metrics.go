// Package metrics tells monitoring systems how Agartha and the minions are doing, in the text format
// of Prometheus.
package metrics

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/upkeep"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// keep is how long the answer is good for, however many systems ask.
	keep = 30 * time.Second
	// keepSlow is that for what reads the returns of days.
	keepSlow = 15 * time.Minute
	// maxFunctions limits the functions that are named, those with the most failures first.
	maxFunctions = 500
)

var statuses = []string{"conforming", "non_conforming", "failed_to_run", "no_highstate"}

// Finder finds problems.
type Finder interface {
	Problems(ctx context.Context, kind string) (subjects []string, known bool, err error)
}

type collector struct {
	database *gorm.DB
	finder   Finder
	log      *zap.Logger

	mutex   sync.Mutex
	text    []byte
	at      time.Time
	quiet   int
	quietAt time.Time
}

// AddRoute registers the metrics. Without a token, there are none.
func AddRoute(rg *gin.RouterGroup, database *gorm.DB, finder Finder, token string, log *zap.Logger) {
	c := &collector{database: database, finder: finder, log: log}
	want := sha256.Sum256([]byte(token))
	rg.GET("/metrics", func(ctx *gin.Context) {
		if token == "" {
			httputil.NewError(ctx, http.StatusNotFound, "Metrics are off. Set metrics.token in the configuration to turn them on.")
			return
		}
		given, bearer := strings.CutPrefix(ctx.GetHeader("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(given))
		if !bearer || subtle.ConstantTimeCompare(sum[:], want[:]) != 1 {
			ctx.Header("WWW-Authenticate", "Bearer")
			httputil.NewError(ctx, http.StatusUnauthorized, "The metrics need the token from metrics.token in the configuration.")
			return
		}
		c.serve(ctx)
	})
}

// serve answers with the metrics.
//
//	@Summary		Metrics for Prometheus.
//	@Description	Returns numbers about all minions and jobs in the text format of Prometheus: minions by conformity and when that was collected, quiet minions, waiting keys, functions that fail more than usual, the returns of today by function and result, unfinished runs, and the database connections of this server. It needs the token from metrics.token in the configuration as a bearer token; without one there, the metrics are off.
//	@Tags			Metrics
//	@Produce		plain
//	@Success		200	{string}	string
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/metrics [get]
func (c *collector) serve(ctx *gin.Context) {
	text, err := c.collect(ctx.Request.Context(), time.Now())
	if err != nil {
		c.log.Error("Failed to collect metrics", zap.Error(err))
		httputil.NewError(ctx, http.StatusInternalServerError, "Failed to collect metrics.")
		return
	}
	pool, err := c.database.DB()
	if err != nil {
		c.log.Error("Failed to collect metrics", zap.Error(err))
		httputil.NewError(ctx, http.StatusInternalServerError, "Failed to collect metrics.")
		return
	}
	ctx.Data(http.StatusOK, "text/plain; version=0.0.4; charset=utf-8", slices.Concat(text, connections(pool.Stats())))
}

func (c *collector) collect(ctx context.Context, now time.Time) ([]byte, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.text != nil && now.Sub(c.at) < keep {
		return c.text, nil
	}
	database := c.database.WithContext(ctx)
	out := &writer{}

	var conformity []struct {
		Status      string
		Minions     int
		RefreshedAt *time.Time
	}
	err := database.Table("mat_conformity").Select("status, COUNT(*) AS minions, MAX(refreshed_at) AS refreshed_at").
		Group("status").Scan(&conformity).Error
	if err != nil {
		return nil, fmt.Errorf("conformity: %w", err)
	}
	minions, refreshed := map[string]int{}, time.Time{}
	for _, row := range conformity {
		minions[row.Status] = row.Minions
		if row.RefreshedAt != nil && row.RefreshedAt.After(refreshed) {
			refreshed = *row.RefreshedAt
		}
	}
	out.gauge("agartha_minions", "Minions by conformity with their highstate at the last refresh.")
	for _, status := range statuses {
		out.sample("agartha_minions", minions[status], "status", status)
	}
	if !refreshed.IsZero() {
		out.gauge("agartha_conformity_refreshed_timestamp_seconds", "When the conformity data was collected.")
		out.sample("agartha_conformity_refreshed_timestamp_seconds", int(refreshed.Unix()))
	}

	if c.quietAt.IsZero() || now.Sub(c.quietAt) >= keepSlow {
		quiet, _, err := c.finder.Problems(ctx, upkeep.AlertQuiet)
		if err != nil {
			return nil, fmt.Errorf("quiet minions: %w", err)
		}
		c.quiet, c.quietAt = len(quiet), now
	}
	out.gauge("agartha_quiet_minions", "Accepted minions that returned nothing for alerts.quiet_days.")
	out.sample("agartha_quiet_minions", c.quiet)

	keys, known, err := c.finder.Problems(ctx, upkeep.AlertKey)
	if err != nil {
		return nil, fmt.Errorf("waiting keys: %w", err)
	}
	if known {
		out.gauge("agartha_waiting_keys", "Minion keys that wait to be accepted.")
		out.sample("agartha_waiting_keys", len(keys))
	}
	failing, _, err := c.finder.Problems(ctx, upkeep.AlertFailures)
	if err != nil {
		return nil, fmt.Errorf("failing functions: %w", err)
	}
	out.gauge("agartha_unusually_failing_functions", "Functions that fail far more often than in the two weeks before.")
	out.sample("agartha_unusually_failing_functions", len(failing))

	var functions []model.FunctionDay
	err = database.Model(&model.FunctionDay{}).Select("fun, succeeded, failed").Where("day = ?", now.Format(time.DateOnly)).
		Order("failed DESC, succeeded DESC, fun").Limit(maxFunctions).Scan(&functions).Error
	if err != nil {
		return nil, fmt.Errorf("functions: %w", err)
	}
	out.gauge("agartha_function_returns_today", "Returns since midnight by function and result, counted every 15 minutes.")
	for _, row := range functions {
		out.sample("agartha_function_returns_today", int(row.Succeeded), "function", row.Fun, "result", "succeeded")
		out.sample("agartha_function_returns_today", int(row.Failed), "function", row.Fun, "result", "failed")
	}

	var unfinished []struct {
		State string
		Runs  int
	}
	states := []string{model.RunQueued, model.RunStarting, model.RunRunning}
	if err := database.Model(&model.JobRun{}).Select("state, COUNT(*) AS runs").Where("state IN ?", states).Group("state").Scan(&unfinished).Error; err != nil {
		return nil, fmt.Errorf("runs: %w", err)
	}
	out.gauge("agartha_runs", "Jobs that Agartha started and that haven't finished.")
	runs := map[string]int{}
	for _, row := range unfinished {
		runs[row.State] = row.Runs
	}
	for _, state := range states {
		out.sample("agartha_runs", runs[state], "state", state)
	}
	c.text, c.at = out.Bytes(), now
	return c.text, nil
}

// connections tells how this server uses its database connections. That needs no query, so it is
// always current.
func connections(stats sql.DBStats) []byte {
	out := &writer{}
	out.gauge("agartha_database_connections", "Open database connections of this server.")
	out.sample("agartha_database_connections", stats.InUse, "state", "in_use")
	out.sample("agartha_database_connections", stats.Idle, "state", "idle")
	out.gauge("agartha_database_connections_limit", "db.max_open_connections of this server. 0 means no limit.")
	out.sample("agartha_database_connections_limit", stats.MaxOpenConnections)
	out.counter("agartha_database_connection_waits_total", "How often something had to wait for a free database connection.")
	out.sample("agartha_database_connection_waits_total", int(stats.WaitCount))
	out.counter("agartha_database_connection_wait_seconds_total", "How long all of them waited for a free database connection.")
	_, _ = fmt.Fprintf(out, "agartha_database_connection_wait_seconds_total %.3f\n", stats.WaitDuration.Seconds())
	return out.Bytes()
}

type writer struct{ bytes.Buffer }

func (w *writer) gauge(name, help string)   { w.describe(name, help, "gauge") }
func (w *writer) counter(name, help string) { w.describe(name, help, "counter") }

func (w *writer) describe(name, help, kind string) {
	_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
}

var escape = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// sample writes a value with labels, given as names and values in turn.
func (w *writer) sample(name string, value int, labels ...string) {
	w.WriteString(name)
	for i := 0; i+1 < len(labels); i += 2 {
		start := ","
		if i == 0 {
			start = "{"
		}
		_, _ = fmt.Fprintf(w, `%s%s="%s"`, start, labels[i], escape.Replace(strings.ToValidUTF8(labels[i+1], "?")))
	}
	if len(labels) > 0 {
		w.WriteByte('}')
	}
	_, _ = fmt.Fprintf(w, " %d\n", value)
}
