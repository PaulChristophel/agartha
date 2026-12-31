//go:build integration

package upkeep

import (
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const auditSchema = "audit_cleanup_test"

func auditDatabase(t *testing.T) *gorm.DB {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path, "only a disposable database may be used")
	open := func(address string) *gorm.DB {
		database, err := gorm.Open(postgres.Open(address), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
		require.NoError(t, err)
		t.Cleanup(func() {
			if sqlDB, err := database.DB(); err == nil {
				_ = sqlDB.Close()
			}
		})
		return database
	}
	plain := open(address)
	reset := func() {
		require.NoError(t, plain.Exec("DROP SCHEMA IF EXISTS "+auditSchema+" CASCADE").Error)
	}
	reset()
	t.Cleanup(reset)
	require.NoError(t, plain.Exec("CREATE SCHEMA "+auditSchema).Error)
	query := parsed.Query()
	query.Set("search_path", auditSchema)
	parsed.RawQuery = query.Encode()
	database := open(parsed.String())
	require.NoError(t, database.AutoMigrate(&model.AuditEntry{}))
	return database
}

func TestAuditCleanupOnSeveralServers(t *testing.T) {
	database := auditDatabase(t)
	const old, recent = 3*cleanupBatch + 500, 200
	before := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -90)
	fill := func(count int, latest time.Time) {
		require.NoError(t, database.Exec(`INSERT INTO audit_log (created_at, username, action, summary, status, client_ip, user_agent, details)
			SELECT ?::timestamptz - n * interval '1 minute', 'alice', 'salt.run', 'test.ping on *', 200, '', '', '{}' FROM generate_series(0, ?) n`,
			latest, count-1).Error)
	}
	fill(old, before.Add(-time.Second))
	// The last of these was made exactly at the limit.
	fill(recent, before.Add((recent-1)*time.Minute))

	options := config.Config{Cleanup: config.CleanupOptions{AuditDays: 90}}
	round := func() {
		var servers sync.WaitGroup
		for range 3 {
			service := &Service{Database: database, Options: func() config.Config { return options }, Log: zap.NewNop()}
			servers.Go(func() {
				if err := service.cleanup(t.Context()); err != nil {
					t.Error(err)
				}
			})
		}
		servers.Wait()
	}
	round()
	// A server that found another one at work left the rest to it, so this finds nothing more.
	round()

	var kept int64
	require.NoError(t, database.Model(&model.AuditEntry{}).Where("username = 'alice'").Count(&kept).Error)
	require.EqualValues(t, recent, kept)
	var records []model.AuditEntry
	require.NoError(t, database.Where("action = 'audit.cleanup'").Find(&records).Error)
	require.NotEmpty(t, records)
	require.LessOrEqual(t, len(records), 3)
	deleted := 0
	for _, record := range records {
		var count int
		var limit string
		_, err := fmt.Sscanf(record.Summary, "Deleted %d audit entries from before %s", &count, &limit)
		require.NoError(t, err, record.Summary)
		require.Equal(t, before.Format(time.RFC3339), limit)
		deleted += count
	}
	require.Equal(t, old, deleted, "the entries account for all that was deleted")

	var plan []string
	require.NoError(t, database.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL enable_seqscan = off").Error; err != nil {
			return err
		}
		return tx.Raw("EXPLAIN "+oldAuditEntries, map[string]any{"before": before, "limit": cleanupBatch}).Scan(&plan).Error
	}))
	require.Contains(t, fmt.Sprint(plan), "idx_audit_log_created_at")
}
