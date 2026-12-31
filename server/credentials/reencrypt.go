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

// Unreadable is a credential that none of the keys decrypts. It holds nothing secret.
type Unreadable struct {
	ID   uint
	Kind string
	Name string
}

func (u Unreadable) String() string { return fmt.Sprintf("%d (%s %q)", u.ID, u.Kind, u.Name) }

// Report counts the stored secrets by the key that decrypts them. Credentials whose secret is in a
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
	lines := []string{fmt.Sprintf("Credentials encrypted with credentials.key: %d, of which %d were encrypted again now.", r.Current+r.Changed, r.Changed)}
	if r.Old > 0 {
		lines = append(lines, fmt.Sprintf("Credentials that still need credentials.old_key: %d.", r.Old))
	}
	for _, credential := range r.Unreadable {
		lines = append(lines, fmt.Sprintf("Can't decrypt credential %s. It stays as it is.", credential))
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
	for last := uint(0); ; {
		var batch []model.Credential
		err := database.Select("id", "name", "kind", "store_id", "secret").Where("id > ?", last).Order("id").Limit(reencryptBatch).Find(&batch).Error
		if err != nil {
			return report, fmt.Errorf("load the credentials: %w", err)
		}
		for _, credential := range batch {
			last = credential.ID
			state := b.state(credential)
			if state == needsOld && change {
				if state, err = b.reseal(database, credential.ID); err != nil {
					return report, fmt.Errorf("encrypt credential %d again: %w", credential.ID, err)
				}
			}
			switch state {
			case isCurrent:
				report.Current++
			case needsOld:
				report.Old++
			case wasChanged:
				report.Changed++
			case isUnreadable:
				report.Unreadable = append(report.Unreadable, Unreadable{ID: credential.ID, Kind: credential.Kind, Name: credential.Name})
			}
		}
		if len(batch) < reencryptBatch {
			return report, nil
		}
	}
}

type secretState int

const (
	// noSecret is a credential that is gone, or whose secret is in a secret store.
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
	_, old, err := b.unseal(credential.Kind, credential.Secret)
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
		// The text itself, because decoding the JSON could change large numbers.
		plain, _, err := b.unseal(credential.Kind, credential.Secret)
		if err != nil {
			return err
		}
		sealed, err := seal(b.aead, plain, []byte(credential.Kind))
		if err != nil {
			return err
		}
		state = wasChanged
		return tx.Model(&credential).UpdateColumn("secret", sealed).Error
	})
	return state, err
}
