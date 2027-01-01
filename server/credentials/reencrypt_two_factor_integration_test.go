//go:build integration

package credentials

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// addFactor stores an authenticator app of a new user, whose secret is encrypted with a key.
func addFactor(t *testing.T, database *gorm.DB, box *Box, name string, on bool) model.TwoFactor {
	t.Helper()
	user := model.AuthUser{Username: name, IsActive: true}
	require.NoError(t, database.Create(&user).Error)
	row := model.TwoFactor{UserID: user.ID, Secret: sealFactor(t, box, name), LastStep: 7, RecoveryCodes: []string{"hash"}, Failures: 2}
	if on {
		now := time.Now().Truncate(time.Millisecond)
		row.EnabledAt, row.BlockedUntil = &now, &now
	}
	require.NoError(t, database.Omit("User").Create(&row).Error)
	return loadFactor(t, database, user.ID)
}

func sealFactor(t *testing.T, box *Box, name string) []byte {
	t.Helper()
	sealed, err := box.Seal(model.SecretTwoFactor, Secret{Token: "app of " + name})
	require.NoError(t, err)
	return sealed
}

func loadFactor(t *testing.T, database *gorm.DB, id uint) model.TwoFactor {
	t.Helper()
	var row model.TwoFactor
	require.NoError(t, database.Where("user_id = ?", id).Take(&row).Error)
	return row
}

func requireFactor(t *testing.T, database *gorm.DB, box *Box, id uint, name string) {
	t.Helper()
	opened, err := box.Open(model.SecretTwoFactor, loadFactor(t, database, id).Secret)
	require.NoError(t, err)
	require.Equal(t, "app of "+name, opened.Token)
}

func TestReencryptTwoFactor(t *testing.T) {
	database := testDatabase(t)
	first, both, second := boxWith(firstKey, nil), boxWith(secondKey, firstKey), boxWith(secondKey, nil)
	add(t, database, second, "credential")
	var stored []model.TwoFactor
	// More than one batch, and some that aren't on yet.
	for i := range reencryptBatch + 5 {
		stored = append(stored, addFactor(t, database, first, fmt.Sprint("user ", i), i%2 == 0))
	}

	report, err := both.Inspect(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, Old: len(stored), HasOld: true}, report)
	require.False(t, report.OldKeyDone(), "the credentials are done, but the second factors are not")
	require.Equal(t, stored[0], loadFactor(t, database, stored[0].UserID), "looking changes nothing")

	report, err = both.Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, Changed: len(stored), HasOld: true}, report)
	require.True(t, report.OldKeyDone())
	for i, before := range stored {
		requireFactor(t, database, second, before.UserID, fmt.Sprint("user ", i))
		after := loadFactor(t, database, before.UserID)
		after.Secret = before.Secret
		require.Equal(t, before, after, "nothing but the secret changes")
	}

	report, err = both.Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: len(stored) + 1, HasOld: true}, report)
}

func TestReencryptTwoFactorInterrupted(t *testing.T) {
	database := testDatabase(t)
	first, both := boxWith(firstKey, nil), boxWith(secondKey, firstKey)
	add(t, database, first, "credential")
	var stored []model.TwoFactor
	for i := range 5 {
		stored = append(stored, addFactor(t, database, first, fmt.Sprint(i), true))
	}
	// The third change is the second one of a second factor. It fails before the commit.
	updates, broken := 0, errors.New("connection lost")
	require.NoError(t, database.Callback().Update().After("gorm:update").Register("test:break", func(tx *gorm.DB) {
		if updates++; updates == 3 {
			_ = tx.AddError(broken)
		}
	}))
	report, err := both.Reencrypt(t.Context(), database)
	require.ErrorIs(t, err, broken)
	require.Equal(t, 2, report.Changed)
	for i, row := range stored {
		requireFactor(t, database, both, row.UserID, fmt.Sprint(i))
	}
	requireFactor(t, database, first, stored[1].UserID, "1")
	left, err := both.Inspect(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 2, Old: 4, HasOld: true}, left)
	require.False(t, left.OldKeyDone())

	report, err = both.Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 2, Changed: 4, HasOld: true}, report)
	for i, row := range stored {
		requireFactor(t, database, boxWith(secondKey, nil), row.UserID, fmt.Sprint(i))
	}
}

func TestReencryptTwoFactorWrongOldKey(t *testing.T) {
	database := testDatabase(t)
	lost := addFactor(t, database, boxWith(firstKey, nil), "lost", true)
	fine := addFactor(t, database, boxWith(secondKey, nil), "fine", true)

	report, err := boxWith(secondKey, wrongKey).Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, HasOld: true, Unreadable: []Unreadable{{ID: lost.UserID, Kind: model.SecretTwoFactor, Name: "lost"}}}, report)
	require.False(t, report.OldKeyDone())
	require.Equal(t, lost, loadFactor(t, database, lost.UserID))

	// The right key still brings it back.
	report, err = boxWith(secondKey, firstKey).Reencrypt(t.Context(), database)
	require.NoError(t, err)
	require.Equal(t, Report{Current: 1, Changed: 1, HasOld: true}, report)
	requireFactor(t, database, boxWith(secondKey, nil), lost.UserID, "lost")
	requireFactor(t, database, boxWith(secondKey, nil), fine.UserID, "fine")
}

func TestReencryptTwoFactorOnSeveralServers(t *testing.T) {
	database := testDatabase(t)
	var stored []model.TwoFactor
	for i := range 30 {
		stored = append(stored, addFactor(t, database, boxWith(firstKey, nil), fmt.Sprint(i), true))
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
	for i, row := range stored {
		requireFactor(t, database, boxWith(secondKey, nil), row.UserID, fmt.Sprint(i))
	}
}

// Someone changes their second factor after the batch was read, while the encryption waits for the row.
func TestReencryptTwoFactorWaitsForTheUser(t *testing.T) {
	both := boxWith(secondKey, firstKey)
	for name, test := range map[string]struct {
		change func(*testing.T, *gorm.DB, uint) error
		want   Report
		check  func(*testing.T, *gorm.DB, uint)
	}{
		"turned off": {
			change: func(_ *testing.T, tx *gorm.DB, id uint) error {
				return tx.Delete(&model.TwoFactor{}, "user_id = ?", id).Error
			},
			want: Report{HasOld: true},
			check: func(t *testing.T, database *gorm.DB, _ uint) {
				var count int64
				require.NoError(t, database.Model(&model.TwoFactor{}).Count(&count).Error)
				require.Zero(t, count, "it must not come back")
			},
		},
		"set up again": {
			change: func(t *testing.T, tx *gorm.DB, id uint) error {
				return tx.Model(&model.TwoFactor{}).Where("user_id = ?", id).Update("secret", sealFactor(t, both, "new phone")).Error
			},
			want: Report{Current: 1, HasOld: true},
			check: func(t *testing.T, database *gorm.DB, id uint) {
				requireFactor(t, database, boxWith(secondKey, nil), id, "new phone")
			},
		},
		"signed in": {
			change: func(_ *testing.T, tx *gorm.DB, id uint) error {
				return tx.Model(&model.TwoFactor{}).Where("user_id = ?", id).Update("last_step", 99).Error
			},
			want: Report{Changed: 1, HasOld: true},
			check: func(t *testing.T, database *gorm.DB, id uint) {
				requireFactor(t, database, boxWith(secondKey, nil), id, "alice's phone")
				require.EqualValues(t, 99, loadFactor(t, database, id).LastStep, "the code stays used")
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			database := testDatabase(t)
			row := addFactor(t, database, boxWith(firstKey, nil), "alice's phone", true)
			// The user is on another server.
			other, err := gorm.Open(postgres.Open(database.Dialector.(*postgres.Dialector).DSN), &gorm.Config{})
			require.NoError(t, err)
			pool, err := other.DB()
			require.NoError(t, err)
			defer func() { _ = pool.Close() }()
			tx := other.Begin()
			require.NoError(t, tx.Error)
			defer tx.Rollback()
			require.NoError(t, test.change(t, tx, row.UserID))
			var user int
			require.NoError(t, tx.Raw("SELECT pg_backend_pid()").Scan(&user).Error)

			var report Report
			var problem error
			done := make(chan struct{})
			go func() {
				defer close(done)
				report, problem = both.Reencrypt(t.Context(), database)
			}()
			require.Eventually(t, func() bool {
				var waits bool
				err := database.Raw("SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE ? = ANY (pg_blocking_pids(pid)))", user).Scan(&waits).Error
				return err == nil && waits
			}, 10*time.Second, 10*time.Millisecond, "the encryption waits for the row")
			require.NoError(t, tx.Commit().Error)
			<-done
			require.NoError(t, problem)
			require.Equal(t, test.want, report)
			test.check(t, database, row.UserID)
		})
	}
}
