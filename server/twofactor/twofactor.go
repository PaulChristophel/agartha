package twofactor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/credentials"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Kind is what the secrets are bound to when they are encrypted. Rotating credentials.key needs it.
const Kind = "two_factor"

const (
	secretSize    = 20
	recoveryCount = 10
	recoverySize  = 10
	// allowed is how many wrong codes in a row have no wait after them.
	allowed  = 4
	longWait = time.Hour
)

var (
	// ErrWrong is a code that isn't right, or was used before.
	ErrWrong = errors.New("wrong code")
	// ErrOff tells that the account has no second factor.
	ErrOff = errors.New("the second factor is off")
	// ErrOn tells that the account has one already.
	ErrOn = errors.New("the second factor is on already")
	// ErrNoKey tells that there is no key to encrypt secrets with.
	ErrNoKey = errors.New("credentials.key isn't set")
)

// WaitError is returned after too many wrong codes. Recovery codes still work.
type WaitError struct{ For time.Duration }

func (e *WaitError) Error() string { return "too many wrong codes" }

// Store keeps the second factors in the database.
type Store struct {
	Database *gorm.DB
	// Box encrypts the secrets. It is nil without credentials.key.
	Box *credentials.Box
	// Now is the clock, for tests.
	Now func() time.Time
}

// Clock returns the time that the store goes by.
func (s Store) Clock() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Required tells whether the policy, which is auth.require_two_factor, asks this user for a second
// factor. The exemption is for service accounts, so it doesn't count for those who see everything.
func Required(policy string, user model.AuthUser) bool {
	powerful := user.IsSuperuser || user.IsStaff
	switch policy {
	case config.TwoFactorAll:
		return powerful || !user.TwoFactorExempt
	case config.TwoFactorSuperusers:
		return powerful
	}
	return false
}

// Get returns the second factor of a user, or nil if it is off.
func (s Store) Get(ctx context.Context, userID uint) (*model.TwoFactor, error) {
	var row model.TwoFactor
	err := s.Database.WithContext(ctx).Where("user_id = ? AND enabled_at IS NOT NULL", userID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Setup is what someone needs to add Agartha to their authenticator app.
type Setup struct {
	// Secret is for typing in.
	Secret string `json:"secret" example:"JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"`
	// Address is what the QR code holds.
	Address string `json:"address" example:"otpauth://totp/Agartha:jdoe?issuer=Agartha&secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"`
}

// Begin makes a new secret, which counts once Enable gets a code made with it.
func (s Store) Begin(ctx context.Context, user model.AuthUser) (Setup, error) {
	if s.Box == nil {
		return Setup{}, ErrNoKey
	}
	secret := make([]byte, secretSize)
	if _, err := rand.Read(secret); err != nil {
		return Setup{}, err
	}
	text := base32Text.EncodeToString(secret)
	sealed, err := s.Box.Seal(Kind, credentials.Secret{Token: text})
	if err != nil {
		return Setup{}, fmt.Errorf("encrypt the secret: %w", err)
	}
	row := model.TwoFactor{UserID: user.ID, Secret: sealed, RecoveryCodes: []string{}}
	// Only a second factor that isn't on yet may be replaced.
	result := s.Database.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"secret"}),
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "user_two_factor.enabled_at IS NULL"}}},
	}).Omit("User").Create(&row)
	if result.Error != nil {
		return Setup{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Setup{}, ErrOn
	}
	return Setup{Secret: text, Address: address(secret, user.Username)}, nil
}

// Enable turns the second factor on if the code fits, and ends all sessions of the user. It returns
// the recovery codes, of which only hashes are stored.
func (s Store) Enable(ctx context.Context, userID uint, code string) (codes []string, err error) {
	err = s.locked(ctx, userID, func(tx *gorm.DB, row *model.TwoFactor) error {
		if row.EnabledAt != nil {
			return ErrOn
		}
		secret, err := s.open(row)
		if err != nil {
			return err
		}
		step, ok := match(secret, normalize(code), s.Clock(), 0)
		if !ok {
			return ErrWrong
		}
		now := s.Clock()
		row.EnabledAt, row.LastStep, row.Failures, row.BlockedUntil = &now, step, 0, nil
		codes, row.RecoveryCodes = newRecoveryCodes()
		if err := tx.Omit("User").Save(row).Error; err != nil {
			return err
		}
		return EndSessions(tx, userID, now)
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// Check takes a code of the app or a recovery code, each of which works once. It returns ErrOff if
// the account has no second factor.
func (s Store) Check(ctx context.Context, userID uint, code string) (recovery bool, err error) {
	return s.check(ctx, userID, code, func(*gorm.DB, *model.TwoFactor) error { return nil })
}

// Disable turns the second factor off with a last code, and ends all sessions of the user.
func (s Store) Disable(ctx context.Context, userID uint, code string) error {
	_, err := s.check(ctx, userID, code, func(tx *gorm.DB, row *model.TwoFactor) error {
		if err := tx.Delete(&model.TwoFactor{}, "user_id = ?", row.UserID).Error; err != nil {
			return err
		}
		return EndSessions(tx, userID, s.Clock())
	})
	return err
}

// Renew replaces the recovery codes.
func (s Store) Renew(ctx context.Context, userID uint, code string) (codes []string, err error) {
	_, err = s.check(ctx, userID, code, func(tx *gorm.DB, row *model.TwoFactor) error {
		codes, row.RecoveryCodes = newRecoveryCodes()
		return tx.Omit("User").Save(row).Error
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// Reset turns the second factor of someone off who lost it, and ends all their sessions. It tells
// whether there was one.
func (s Store) Reset(tx *gorm.DB, userID uint) (bool, error) {
	result := tx.Delete(&model.TwoFactor{}, "user_id = ? AND enabled_at IS NOT NULL", userID)
	if result.Error != nil || result.RowsAffected == 0 {
		return false, result.Error
	}
	return true, EndSessions(tx, userID, s.Clock())
}

// EndSessions makes every session and access token of a user from before now invalid. The hash that
// Salt checks sign-ins against goes too, because it fits the access token.
func EndSessions(tx *gorm.DB, userID uint, now time.Time) error {
	// The database would round up, and sessions count in milliseconds.
	now = now.Truncate(time.Millisecond)
	if err := tx.Model(&model.AuthUser{}).Where("id = ?", userID).Update("sessions_from", now).Error; err != nil {
		return fmt.Errorf("end the sessions: %w", err)
	}
	err := tx.Exec("UPDATE user_settings SET token = crypt(?, gen_salt('bf', 8)) WHERE user_id = ?", rand.Text(), userID).Error
	if err != nil {
		return fmt.Errorf("end the sign-in to Salt: %w", err)
	}
	return nil
}

// locked runs work on the row of a user, which nobody else can use meanwhile.
func (s Store) locked(ctx context.Context, userID uint, work func(*gorm.DB, *model.TwoFactor) error) error {
	return s.Database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.TwoFactor
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOff
		}
		if err != nil {
			return err
		}
		return work(tx, &row)
	})
}

// check runs work if the code is right. The answer to a wrong one must be stored, so it isn't an
// error of the transaction.
func (s Store) check(ctx context.Context, userID uint, code string, work func(*gorm.DB, *model.TwoFactor) error) (recovery bool, err error) {
	var refused error
	err = s.locked(ctx, userID, func(tx *gorm.DB, row *model.TwoFactor) error {
		if row.EnabledAt == nil {
			return ErrOff
		}
		now, code := s.Clock(), normalize(code)
		if len(code) != digits {
			// Recovery codes can't be guessed, so they neither count nor wait. Otherwise someone who
			// knows the password could keep the owner out.
			index := slices.Index(row.RecoveryCodes, hash(code))
			if index < 0 {
				refused = ErrWrong
				return nil
			}
			recovery = true
			row.RecoveryCodes = slices.Delete(row.RecoveryCodes, index, index+1)
		} else {
			if row.BlockedUntil != nil && now.Before(*row.BlockedUntil) {
				refused = &WaitError{row.BlockedUntil.Sub(now)}
				return nil
			}
			secret, err := s.open(row)
			if err != nil {
				return err
			}
			step, ok := match(secret, code, now, row.LastStep)
			if !ok {
				refused = ErrWrong
				row.Failures++
				if row.Failures > allowed {
					until := now.Add(waitAfter(row.Failures))
					row.BlockedUntil = &until
				}
				return tx.Omit("User").Save(row).Error
			}
			row.LastStep = step
		}
		row.Failures, row.BlockedUntil = 0, nil
		if err := tx.Omit("User").Save(row).Error; err != nil {
			return err
		}
		return work(tx, row)
	})
	if err == nil {
		err = refused
	}
	return recovery && err == nil, err
}

// waitAfter doubles from a minute to an hour.
func waitAfter(failures int) time.Duration {
	return min(longWait, time.Minute<<min(failures-allowed-1, 10))
}

func (s Store) open(row *model.TwoFactor) ([]byte, error) {
	if s.Box == nil {
		return nil, ErrNoKey
	}
	secret, err := s.Box.Open(Kind, row.Secret)
	if err != nil {
		return nil, err
	}
	return base32Text.DecodeString(secret.Token)
}

// newRecoveryCodes returns codes to show once, and their hashes. They have 80 random bits, so that
// a fast hash is enough.
func newRecoveryCodes() (codes, hashes []string) {
	for range recoveryCount {
		random := make([]byte, recoverySize)
		_, _ = rand.Read(random) // It never fails.
		code := strings.ToLower(base32Text.EncodeToString(random))
		codes = append(codes, code[:4]+"-"+code[4:8]+"-"+code[8:12]+"-"+code[12:])
		hashes = append(hashes, hash(code))
	}
	return codes, hashes
}

func hash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// normalize takes codes as people type them.
func normalize(code string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "", "\t", "").Replace(strings.TrimSpace(code)))
}
