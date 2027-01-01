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

// TestSucceeded uses temporary tables only.
func TestSucceeded(t *testing.T) {
	databaseURL := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(databaseURL)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path)
	database, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	require.NoError(t, err)

	const several = "{state.apply,test.ping}"
	rows := map[string]struct {
		fun, stored, full string
		want              bool
	}{
		"both worked":       {several, "false", `{"retcode":{"a":0,"b":0},"success":{"a":true,"b":true}}`, true},
		"one code":          {several, "false", `{"retcode":{"a":0,"b":2},"success":{"a":true,"b":true}}`, false},
		"one crashed":       {several, "false", `{"retcode":{"a":0},"success":{"a":true,"b":false}}`, false},
		"no flags":          {several, "false", `{"retcode":{"a":0,"b":0}}`, true},
		"no codes":          {several, "false", `{"success":{"a":true}}`, false},
		"empty":             {several, "false", `{"retcode":{},"success":{}}`, false},
		"no code yet":       {several, "false", `{"retcode":{"a":0,"b":null}}`, false},
		"odd code":          {several, "false", `{"retcode":{"a":0,"b":"x"}}`, false},
		"not an object":     {several, "false", `[]`, false},
		"in order":          {several, "false", `{"retcode":[0,0],"success":[true,true]}`, true},
		"in order, crashed": {several, "false", `{"retcode":[0,null],"success":[true,false]}`, false},
		"stored as success": {several, "true", `{}`, true},
		// As Salt 3008 stores them.
		"ssh worked":         {"test.ping", "false", `{"id":"pi1","return":{"id":"pi1","fun":"test.ping","return":false,"retcode":0}}`, true},
		"ssh without a code": {"grains.get", "false", `{"id":"pi1","return":{"return":"Debian"}}`, true},
		"ssh returns null":   {"grains.get", "false", `{"id":"pi1","return":{"return":null}}`, true},
		"ssh state failed":   {"state.apply", "false", `{"id":"pi1","return":{"return":{"test_|-a_|-a_|-nop":{"result":false}},"retcode":2}}`, false},
		"ssh can't render":   {"state.apply", "false", `{"id":"pi1","return":["Rendering SLS failed"]}`, false},
		"ssh can't connect":  {"test.ping", "false", `{"id":"pi1","return":{"_error":"Failed","stderr":"refused","retcode":255}}`, false},
		"ssh says nothing":   {"test.ping", "false", `{"id":"pi1","return":"Target 'pi1' did not return any data"}`, false},
		"minion's own dict":  {"cmd.run_all", "false", `{"return":{"return":1,"retcode":0},"retcode":1}`, false},
		"one function":       {"state.apply", "true", `{"retcode":0,"success":true}`, true},
		"one function fails": {"state.apply", "false", `{"retcode":0,"success":true}`, false},
	}
	for json, flag := range map[string]string{"text": "varchar(10)", "jsonb": "boolean"} {
		t.Run(json, func(t *testing.T) {
			tx := database.Begin()
			require.NoError(t, tx.Error)
			defer tx.Rollback()
			require.NoError(t, tx.Exec(`CREATE TEMP TABLE returns (id text, fun varchar(50), success `+flag+`, "return" `+json+`, full_ret `+json+`) ON COMMIT DROP`).Error)
			for id, row := range rows {
				require.NoError(t, tx.Exec(`INSERT INTO returns VALUES (?, ?, CAST(CAST(? AS text) AS `+flag+`), '{}', ?)`, id, row.fun, row.stored, row.full).Error)
			}
			var found []struct {
				ID                string
				Succeeded, Failed bool
			}
			require.NoError(t, tx.Table("returns").Select("id, "+Succeeded+" AS succeeded, "+Failed+" AS failed").Where("id <> ?", "").Find(&found).Error)
			require.Len(t, found, len(rows))
			for _, row := range found {
				require.Equal(t, rows[row.ID].want, row.Succeeded, row.ID)
				require.Equal(t, !rows[row.ID].want, row.Failed, row.ID)
			}
		})
	}
}
