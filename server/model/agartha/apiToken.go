package model

import "time"

// APIToken lets scripts start and follow jobs as a user. Only the SHA-256 hash of the token is
// stored. The token shows once, when it is created.
type APIToken struct {
	ID     uint     `gorm:"primaryKey;autoIncrement:true"`
	UserID uint     `gorm:"not null;index"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE"`
	Name   string   `gorm:"type:varchar(100);not null"`
	// Prefix is the start of the token, so that users can tell their tokens apart.
	Prefix string `gorm:"type:varchar(16);not null"`
	// bpchar is what PostgreSQL calls char. Gorm would change the column at every start otherwise.
	Hash       string     `gorm:"type:bpchar(64);not null;uniqueIndex"`
	CreatedAt  time.Time  `gorm:"type:timestamp with time zone;not null;default:now()"`
	LastUsedAt *time.Time `gorm:"type:timestamp with time zone"`
	// ExpiresAt is empty for a token that doesn't expire.
	ExpiresAt *time.Time `gorm:"type:timestamp with time zone"`
}

func (APIToken) TableName() string {
	return "api_tokens"
}
