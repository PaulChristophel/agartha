package model

import "time"

// ConformityDay counts all minions by conformity, as they were at the last refresh of a day.
type ConformityDay struct {
	Day           string    `gorm:"primaryKey;type:date"`
	Total         int64     `gorm:"not null"`
	Conforming    int64     `gorm:"not null"`
	NonConforming int64     `gorm:"not null"`
	FailedToRun   int64     `gorm:"not null"`
	NoHighstate   int64     `gorm:"not null"`
	RefreshedAt   time.Time `gorm:"type:timestamp with time zone;not null"`
}

// TableName returns the table name for the ConformityDay struct.
func (ConformityDay) TableName() string { return "conformity_days" }
