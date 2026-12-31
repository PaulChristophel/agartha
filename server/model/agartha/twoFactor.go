package model

import "time"

// SecretTwoFactor is what the secrets of authenticator apps are bound to when they are encrypted, as
// credentials are to their kind.
const SecretTwoFactor = "two_factor"

// TwoFactor is the authenticator app of a user. While EnabledAt is empty, it is being set up and
// doesn't count.
type TwoFactor struct {
	UserID uint     `gorm:"primaryKey;autoIncrement:false"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE"`
	// Secret is encrypted with credentials.key.
	Secret    []byte     `gorm:"type:bytea;not null"`
	EnabledAt *time.Time `gorm:"type:timestamp with time zone"`
	// LastStep is the time step of the last code that was used. Only later ones count.
	LastStep int64 `gorm:"not null;default:0"`
	// RecoveryCodes holds the SHA-256 hashes of those that weren't used yet.
	RecoveryCodes []string `gorm:"type:jsonb;serializer:json;not null"`
	// Failures counts wrong codes since the last right one.
	Failures     int        `gorm:"not null;default:0"`
	BlockedUntil *time.Time `gorm:"type:timestamp with time zone"`
}

func (TwoFactor) TableName() string {
	return "user_two_factor"
}
