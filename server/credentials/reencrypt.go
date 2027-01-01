package credentials

import (
	"context"
	"crypto/cipher"
	"errors"
	"fmt"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// reencryptBatch is how many credentials are read at once. Each is changed on its own.
const reencryptBatch = 100

var (
	errDamaged = errors.New("the secret is damaged")
	errKey     = errors.New("the secret can't be decrypted; was credentials.key changed?")
)

// AcceptOld also decrypts with the key that was used before. New secrets never use it.
func (b *Box) AcceptOld(key []byte) {
	if b != nil {
		b.old = newAEAD(key)
	}
}

// unseal decrypts what Seal made, and tells whether that took the old key.
func (b *Box) unseal(kind string, sealed []byte) (plain []byte, old bool, err error) {
	size := b.aead.NonceSize()
	if len(sealed) < size {
		return nil, false, errDamaged
	}
	for _, aead := range []cipher.AEAD{b.aead, b.old} {
		if aead == nil {
			continue
		}
		if plain, err := aead.Open(nil, sealed[:size], sealed[size:], []byte(kind)); err == nil {
			return plain, aead == b.old, nil
		}
	}
	return nil, false, errKey
}

// Unreadable is a credential or second factor that none of the keys decrypts. It holds nothing secret.
type Unreadable struct {
	// ID is that of the credential, or of the user whose second factor it is.
	ID   uint
	Kind string
	Name string
}

func (u Unreadable) String() string {
	if u.Kind == model.SecretTwoFactor {
		return fmt.Sprintf("the second factor of user %d (%q)", u.ID, u.Name)
	}
	return fmt.Sprintf("credential %d (%s %q)", u.ID, u.Kind, u.Name)
}

// Report counts the stored secrets, of credentials and second factors, by the key that decrypts them. Credentials whose secret is in a
// secret store don't count, because they have nothing encrypted.
type Report struct {
	// Current were encrypted with credentials.key already.
	Current int
	// Old still need credentials.old_key.
	Old int
	// Changed needed credentials.old_key, and are encrypted with credentials.key now.
	Changed    int
	Unreadable []Unreadable
	// HasOld tells whether there is a credentials.old_key.
	HasOld bool
}

// OldKeyDone tells whether credentials.old_key can go. With secrets that can't be decrypted it stays,
// because the key may be the wrong one.
func (r Report) OldKeyDone() bool { return r.HasOld && r.Old == 0 && len(r.Unreadable) == 0 }

func (r Report) String() string {
	lines := []string{fmt.Sprintf("Secrets encrypted with credentials.key: %d, of which %d were encrypted again now.", r.Current+r.Changed, r.Changed)}
	if r.Old > 0 {
		lines = append(lines, fmt.Sprintf("Secrets that still need credentials.old_key: %d.", r.Old))
	}
	for _, credential := range r.Unreadable {
		lines = append(lines, fmt.Sprintf("Can't decrypt %s. It stays as it is.", credential))
	}
	if r.OldKeyDone() {
		lines = append(lines, "The database doesn't need credentials.old_key any more. Backups from before still do.")
	}
	return strings.Join(lines, "\n")
}

// Inspect tells which keys the stored secrets need, without changing any.
func (b *Box) Inspect(ctx context.Context, database *gorm.DB) (Report, error) {
	return b.walk(ctx, database, false)
}

// Reencrypt encrypts the secrets that need the old key with the current one. It can stop at any point
// and run again, also on several servers at once, because each secret changes on its own and only while
// its row is locked. Secrets that can't be decrypted stay as they are. With an error, the report covers
// what was done before.
func (b *Box) Reencrypt(ctx context.Context, database *gorm.DB) (Report, error) {
	return b.walk(ctx, database, true)
}

func (b *Box) walk(ctx context.Context, database *gorm.DB, change bool) (Report, error) {
	if b == nil {
		return Report{}, ErrOff
	}
	report := Report{HasOld: b.old != nil}
	database = database.WithContext(ctx)
	if err := b.walkCredentials(database, change, &report); err != nil {
		return report, err
	}
	return report, b.walkTwoFactor(database, change, &report)
}

func (b *Box) walkCredentials(database *gorm.DB, change bool, report *Report) error {
	for last := uint(0); ; {
		var batch []model.Credential
		err := database.Select("id", "name", "kind", "store_id", "secret").Where("id > ?", last).Order("id").Limit(reencryptBatch).Find(&batch).Error
		if err != nil {
			return fmt.Errorf("load the credentials: %w", err)
		}
		for _, credential := range batch {
			last = credential.ID
			state := b.state(credential)
			if state == needsOld && change {
				if state, err = b.reseal(database, credential.ID); err != nil {
					return fmt.Errorf("encrypt credential %d again: %w", credential.ID, err)
				}
			}
			report.add(state, Unreadable{ID: credential.ID, Kind: credential.Kind, Name: credential.Name})
		}
		if len(batch) < reencryptBatch {
			return nil
		}
	}
}

// add counts a secret. what names it in case it can't be decrypted.
func (r *Report) add(state secretState, what Unreadable) {
	switch state {
	case isCurrent:
		r.Current++
	case needsOld:
		r.Old++
	case wasChanged:
		r.Changed++
	case isUnreadable:
		r.Unreadable = append(r.Unreadable, what)
	}
}

type secretState int

const (
	// noSecret is a credential or second factor that is gone, or whose secret is in a secret store.
	noSecret secretState = iota
	isCurrent
	needsOld
	wasChanged
	isUnreadable
)

func (b *Box) state(credential model.Credential) secretState {
	if credential.StoreID != nil && len(credential.Secret) == 0 {
		return noSecret
	}
	return b.stateOf(credential.Kind, credential.Secret)
}

func (b *Box) stateOf(kind string, sealed []byte) secretState {
	_, old, err := b.unseal(kind, sealed)
	switch {
	case err != nil:
		return isUnreadable
	case old:
		return needsOld
	}
	return isCurrent
}

// reseal encrypts one secret with the current key, and returns what became of it. It reads the secret
// again under a lock, so that it never overwrites what someone saved meanwhile.
func (b *Box) reseal(database *gorm.DB, id uint) (secretState, error) {
	state := noSecret
	err := database.Transaction(func(tx *gorm.DB) error {
		var credential model.Credential
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "kind", "store_id", "secret").First(&credential, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if state = b.state(credential); state != needsOld {
			return nil
		}
		sealed, err := b.sealAgain(credential.Kind, credential.Secret)
		if err != nil {
			return err
		}
		state = wasChanged
		return tx.Model(&credential).UpdateColumn("secret", sealed).Error
	})
	return state, err
}

// sealAgain encrypts with the current key what one of the keys decrypts.
func (b *Box) sealAgain(kind string, sealed []byte) ([]byte, error) {
	// The text itself, because decoding the JSON could change large numbers.
	plain, _, err := b.unseal(kind, sealed)
	if err != nil {
		return nil, err
	}
	return seal(b.aead, plain, []byte(kind))
}

// walkTwoFactor covers the authenticator apps, also those that are still being set up.
func (b *Box) walkTwoFactor(database *gorm.DB, change bool, report *Report) error {
	for last := uint(0); ; {
		var batch []struct {
			UserID   uint
			Username string
			Secret   []byte
		}
		err := database.Table("user_two_factor AS f").Select("f.user_id, u.username, f.secret").Joins("JOIN auth_user AS u ON u.id = f.user_id").
			Where("f.user_id > ?", last).Order("f.user_id").Limit(reencryptBatch).Scan(&batch).Error
		if err != nil {
			return fmt.Errorf("load the second factors: %w", err)
		}
		for _, row := range batch {
			last = row.UserID
			state := b.stateOf(model.SecretTwoFactor, row.Secret)
			if state == needsOld && change {
				if state, err = b.resealTwoFactor(database, row.UserID); err != nil {
					return fmt.Errorf("encrypt the second factor of user %d again: %w", row.UserID, err)
				}
			}
			report.add(state, Unreadable{ID: row.UserID, Kind: model.SecretTwoFactor, Name: row.Username})
		}
		if len(batch) < reencryptBatch {
			return nil
		}
	}
}

// resealTwoFactor is reseal for the authenticator app of a user. Signing in, setting up and turning off
// lock the same row, so none of them loses what the other did.
func (b *Box) resealTwoFactor(database *gorm.DB, userID uint) (secretState, error) {
	state := noSecret
	err := database.Transaction(func(tx *gorm.DB) error {
		var row model.TwoFactor
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("user_id", "secret").Where("user_id = ?", userID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if state = b.stateOf(model.SecretTwoFactor, row.Secret); state != needsOld {
			return nil
		}
		sealed, err := b.sealAgain(model.SecretTwoFactor, row.Secret)
		if err != nil {
			return err
		}
		state = wasChanged
		return tx.Model(&model.TwoFactor{}).Where("user_id = ?", userID).UpdateColumn("secret", sealed).Error
	})
	return state, err
}
