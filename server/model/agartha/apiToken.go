package model

import "time"

// What an API token can be used for.
const (
	// TokenRuns is for starting saved jobs and schedules, and following them.
	TokenRuns = "run"
	// TokenReads is for reading minions, returns, conformity, jobs and runs. It can't start anything.
	TokenReads = "read"
)

// APIToken lets scripts use a part of the API as a user. Only the SHA-256 hash of the token is
// stored. The token shows once, when it is created.
type APIToken struct {
	ID     uint     `gorm:"primaryKey;autoIncrement:true"`
	UserID uint     `gorm:"not null;index"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE"`
	Name   string   `gorm:"type:varchar(100);not null"`
	// Prefix is the start of the token, so that users can tell their tokens apart.
	Prefix string `gorm:"type:varchar(16);not null"`
	// bpchar is what PostgreSQL calls char. Gorm would change the column at every start otherwise.
	Hash string `gorm:"type:bpchar(64);not null;uniqueIndex"`
	// Access is TokenRuns or TokenReads. Tokens from before there was a choice are for runs.
	Access string `gorm:"type:varchar(8);not null;default:run"`
	// SavedJobIDs limits a token for runs to these saved jobs. Without any, it has no such limit.
	SavedJobIDs []uint `gorm:"type:jsonb;serializer:json"`
	// Pillar lets a token that reads also read the pillar of minions, which often holds secrets.
	Pillar     bool       `gorm:"not null;default:false"`
	CreatedAt  time.Time  `gorm:"type:timestamp with time zone;not null;default:now()"`
	LastUsedAt *time.Time `gorm:"type:timestamp with time zone"`
	// ExpiresAt is empty for a token that doesn't expire.
	ExpiresAt *time.Time `gorm:"type:timestamp with time zone"`
}

func (APIToken) TableName() string {
	return "api_tokens"
}
