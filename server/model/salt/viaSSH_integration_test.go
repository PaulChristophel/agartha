//go:build integration

package model

import (
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestLoadViaSSH(t *testing.T) {
	databaseURL := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(databaseURL)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path)
	database, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	require.NoError(t, err)
	for load, want := range loads {
		var got bool
		require.NoError(t, database.Raw("SELECT "+LoadViaSSH+` FROM (SELECT CAST(? AS jsonb) AS "load") AS job`, load).Scan(&got).Error)
		require.Equal(t, want, got, load)
	}
}
