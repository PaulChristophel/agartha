package model

import "time"

// ChangeFreeze is a time in which Agartha starts nothing on its own. It is either a single time, from
// StartsAt to EndsAt, or comes back with Cron and then lasts Duration minutes.
type ChangeFreeze struct {
	ID     uint   `gorm:"primaryKey;autoIncrement:true"`
	Name   string `gorm:"type:varchar(100);not null"`
	Reason string `gorm:"type:text;not null;default:''"`
	// Enabled is false for a freeze that is kept for later.
	Enabled  bool       `gorm:"not null"`
	StartsAt *time.Time `gorm:"type:timestamp with time zone"`
	EndsAt   *time.Time `gorm:"type:timestamp with time zone"`
	Cron     string     `gorm:"type:varchar(255);not null;default:''"`
	Duration int        `gorm:"not null;default:0"`
	TimeZone string     `gorm:"type:varchar(64);not null"`
	// Skip tells that runs don't start at all rather than wait for the end.
	Skip bool `gorm:"not null;default:false"`
	// ExemptJobs are the saved jobs that go on as usual. A rollout that is among them takes its steps
	// along.
	ExemptJobs []uint    `gorm:"type:jsonb;not null;serializer:json"`
	CreatedAt  time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt  time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (ChangeFreeze) TableName() string {
	return "change_freezes"
}
