package model

import "time"

// Alert is a problem that Agartha told about. It is deleted once the problem is gone, so that it
// tells again if the problem comes back.
type Alert struct {
	// Kind is quiet, conformity, key or failures.
	Kind string `gorm:"primaryKey;type:varchar(16)"`
	// Subject is the ID of the minion, or the function for failures.
	Subject string    `gorm:"primaryKey;type:varchar(255)"`
	Since   time.Time `gorm:"type:timestamp with time zone;not null"`
}

// TableName returns the table name for the Alert struct.
func (Alert) TableName() string { return "agartha_alerts" }
