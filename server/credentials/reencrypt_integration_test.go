//go:build integration

package credentials

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const testSchema = "credentials_reencrypt_test"

func testDatabase(t *testing.T) *gorm.DB {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path, "only a disposable database may be used")
	open := func(address string) *gorm.DB {
		database, err := gorm.Open(postgres.Open(address), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent), QueryFields: true})
		require.NoError(t, err)
		t.Cleanup(func() {
			if sqlDB, err := database.DB(); err == nil {
				_ = sqlDB.Close()
			}
		})
		return database
	}
	plain := open(address)
	reset := func() { require.NoError(t, plain.Exec("DROP SCHEMA IF EXISTS "+testSchema+" CASCADE").Error) }
	reset()
	t.Cleanup(reset)
	require.NoError(t, plain.Exec("CREATE SCHEMA "+testSchema).Error)
	query := parsed.Query()
	query.Set("search_path", testSchema)
	parsed.RawQuery = query.Encode()
	database := open(parsed.String())
	// With so few connections, a transaction that also uses another one hangs.
	pool, err := database.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(2)
	require.NoError(t, database.AutoMigrate(&model.AuthUser{}, &model.CredentialType{}, &model.Credential{}, &model.TwoFactor{}))
	require.NoError(t, database.Create(&model.AuthUser{Username: "alice", IsActive: true}).Error)
	return database
}

// add stores a credential of the only user, whose secret is encrypted with a key.
func add(t *testing.T, database *gorm.DB, box *Box, name string) model.Credential {
	sealed, err := box.Seal(model.CredentialVaultPassword, Secret{Password: "secret of " + name})
	require.NoError(t, err)
	credential := model.Credential{Name: name, Kind: model.CredentialVaultPassword, Names: []string{}, Secret: sealed, UserID: 1}
	require.NoError(t, database.Omit("User", "Type").Create(&credential).Error)
	return credential
}

func load(t *testing.T, database *gorm.DB, id uint) model.Credential {
	var credential model.Credential
	require.NoError(t, database.First(&credential, id).Error)
	return credential
}

func requireSecret(t *testing.T, database *gorm.DB, box *Box, before model.Credential) {
	t.Helper()
	opened, err := box.Open(before.Kind, load(t, database, before.ID).Secret)
	require.NoError(t, err)
	require.Equal(t, "secret of "+before.Name, opened.Password)
}

func TestReencrypt(t *testing.T) {
	database := testDatabase(t)
	first, both, second := boxWith(firstKey, nil), boxWith(secondKey, firstKey), boxWith(secondKey, nil)
	var stored []model.Credential
	// More than one batch.
	for i := range reencryptBatch + 5 {
		stored = append(stored, add(t, database, first, fmt.Sprint("old ", i)))
	}
	stored = append(stored, add(t, database, second, "new"))
	linked := model.Credential{Name: "linked", Kind: model.CredentialVaultPassword, Names: []string{}, Secret: []byte{}, StoreID: &stored[0].ID, UserID: 1}
	require.NoError(t, database.Omit("User", "Type").Create(&linked).Error)
	unchanged := load(t, database, stored[0].ID)

	report, err := both.Inspect(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, Old: reencryptBatch + 5, HasOld: true}, report)
	require.Equal(t, unchanged, load(t, database, unchanged.ID), "looking changes nothing")

	report, err = both.Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, Changed: reencryptBatch + 5, HasOld: true}, report)
	require.True(t, report.OldKeyDone())
	for _, credential := range stored {
		requireSecret(t, database, second, credential)
	}
	after := load(t, database, unchanged.ID)
	require.NotEqual(t, unchanged.Secret, after.Secret)
	after.Secret = unchanged.Secret
	require.Equal(t, unchanged, after, "nothing but the secret changes")
	require.Empty(t, load(t, database, linked.ID).Secret)

	report, err = both.Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: reencryptBatch + 6, HasOld: true}, report)
}

// Numbers above 2^53 don't survive decoding and encoding the JSON.
func TestReencryptKeepsNumbers(t *testing.T) {
	database := testDatabase(t)
	plain := []byte(`{"variables":{"id":12345678901234567891}}`)
	sealed, err := seal(newAEAD(firstKey), plain, []byte(model.CredentialVariables))
	require.NoError(t, err)
	credential := model.Credential{Name: "numbers", Kind: model.CredentialVariables, Names: []string{"id"}, Secret: sealed, UserID: 1}
	require.NoError(t, database.Omit("User", "Type").Create(&credential).Error)
	both := boxWith(secondKey, firstKey)
	_, err = both.Reencrypt(t.Context(), database)
	require.NoError(t, err)
	after, old, err := both.unseal(credential.Kind, load(t, database, credential.ID).Secret)
	require.NoError(t, err)
	require.False(t, old)
	require.Equal(t, string(plain), string(after))
}

func TestReencryptInterrupted(t *testing.T) {
	database := testDatabase(t)
	first, both := boxWith(firstKey, nil), boxWith(secondKey, firstKey)
	var stored []model.Credential
	for i := range 6 {
		stored = append(stored, add(t, database, first, fmt.Sprint(i)))
	}
	// The third change fails after the statement ran, as if the connection broke before the commit.
	updates, broken := 0, errors.New("connection lost")
	require.NoError(t, database.Callback().Update().After("gorm:update").Register("test:break", func(tx *gorm.DB) {
		if updates++; updates == 3 {
			_ = tx.AddError(broken)
		}
	}))
	report, err := both.Reencrypt(t.Context(), database)
	require.ErrorIs(t, err, broken)
	require.Equal(t, 2, report.Changed)
	for _, credential := range stored {
		requireSecret(t, database, both, credential)
	}
	requireSecret(t, database, first, stored[2])
	left, err := both.Inspect(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 2, Old: 4, HasOld: true}, left)
	require.False(t, left.OldKeyDone())

	report, err = both.Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 2, Changed: 4, HasOld: true}, report)
	for _, credential := range stored {
		requireSecret(t, database, boxWith(secondKey, nil), credential)
	}
}

func TestReencryptWrongOldKey(t *testing.T) {
	database := testDatabase(t)
	lost := add(t, database, boxWith(firstKey, nil), "lost")
	fine := add(t, database, boxWith(secondKey, nil), "fine")
	damaged := model.Credential{Name: "damaged", Kind: model.CredentialVaultPassword, Names: []string{}, Secret: []byte{1, 2}, UserID: 1}
	require.NoError(t, database.Omit("User", "Type").Create(&damaged).Error)
	want := []Unreadable{{ID: lost.ID, Kind: lost.Kind, Name: "lost"}, {ID: damaged.ID, Kind: damaged.Kind, Name: "damaged"}}

	report, err := boxWith(secondKey, wrongKey).Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, HasOld: true, Unreadable: want}, report)
	require.False(t, report.OldKeyDone())
	require.Equal(t, lost.Secret, load(t, database, lost.ID).Secret)
	require.Equal(t, damaged.Secret, load(t, database, damaged.ID).Secret)

	// The right key still brings the secret back.
	report, err = boxWith(secondKey, firstKey).Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, Changed: 1, HasOld: true, Unreadable: want[1:]}, report)
	requireSecret(t, database, boxWith(secondKey, nil), lost)
	requireSecret(t, database, boxWith(secondKey, nil), fine)
}

func TestReencryptOnSeveralServers(t *testing.T) {
	database := testDatabase(t)
	var stored []model.Credential
	for i := range 40 {
		stored = append(stored, add(t, database, boxWith(firstKey, nil), fmt.Sprint(i)))
	}
	reports, problems := make([]Report, 4), make([]error, 4)
	var servers sync.WaitGroup
	for i := range reports {
		servers.Go(func() { reports[i], problems[i] = boxWith(secondKey, firstKey).Reencrypt(t.Context(), database) })
	}
	servers.Wait()
	changed := 0
	for i, report := range reports {
		require.NoError(t, problems[i])
		require.Equal(t, len(stored), report.Current+report.Changed)
		changed += report.Changed
	}
	require.Equal(t, len(stored), changed, "each secret changes once")
	for _, credential := range stored {
		requireSecret(t, database, boxWith(secondKey, nil), credential)
	}
}

// A credential can change or go between reading the batch and locking the row.
func TestResealReadsAgain(t *testing.T) {
	database := testDatabase(t)
	both := boxWith(secondKey, firstKey)
	credential := add(t, database, both, "saved meanwhile")
	state, err := both.reseal(database, credential.ID)
	require.NoError(t, err)
	require.Equal(t, isCurrent, state)
	require.Equal(t, credential.Secret, load(t, database, credential.ID).Secret)
	state, err = both.reseal(database, credential.ID+1)
	require.NoError(t, err)
	require.Equal(t, noSecret, state)
}
