//go:build integration

package credentials

import (
	"net/url"
	"os"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testSchema = "credentials_save_test"

// Someone who saves a credential while "agartha reencrypt" runs must not bring back the secret that
// needs the old key.
func TestSaveKeepsReencryptedSecret(t *testing.T) {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path, "only a disposable database may be used")
	query := parsed.Query()
	query.Set("search_path", testSchema)
	parsed.RawQuery = query.Encode()
	database, err := gorm.Open(postgres.Open(parsed.String()), &gorm.Config{QueryFields: true})
	require.NoError(t, err)
	reset := func() { require.NoError(t, database.Exec("DROP SCHEMA IF EXISTS "+testSchema+" CASCADE").Error) }
	reset()
	t.Cleanup(func() {
		reset()
		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, database.Exec("CREATE SCHEMA "+testSchema).Error)
	require.NoError(t, database.AutoMigrate(&model.AuthUser{}, &model.CredentialType{}, &model.Credential{}))
	require.NoError(t, database.Create(&model.AuthUser{Username: "alice"}).Error)
	stored := model.Credential{Name: "before", Kind: model.CredentialVaultPassword, Names: []string{}, Secret: []byte("with the old key"), UserID: 1}
	require.NoError(t, database.Omit("User", "Type").Create(&stored).Error)
	load := func() (found model.Credential) {
		require.NoError(t, database.First(&found, stored.ID).Error)
		return found
	}

	edited := load()
	edited.Name = "renamed"
	require.NoError(t, save(database, &edited, stored.Secret))
	require.Equal(t, "renamed", load().Name)
	require.Equal(t, stored.Secret, load().Secret)

	stale := load()
	require.NoError(t, database.Model(&stored).UpdateColumn("secret", []byte("with the new key")).Error)
	stale.Name = "too late"
	require.ErrorIs(t, save(database, &stale, stale.Secret), errChanged)
	require.Equal(t, "renamed", load().Name)
	require.Equal(t, "with the new key", string(load().Secret))

	before := stale.Secret
	stale.Secret = []byte("another secret")
	require.NoError(t, save(database, &stale, before))
	require.Equal(t, "another secret", string(load().Secret))
}
