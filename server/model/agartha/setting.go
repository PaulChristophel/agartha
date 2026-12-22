package model

import "time"

// Setting is a value that a superuser chose on the administration page. It wins over the default,
// but the configuration file and the environment variables win over it.
type Setting struct {
	Key string `gorm:"primaryKey;type:varchar(255)"`
	// Value is the setting in JSON.
	Value     any       `gorm:"type:jsonb;not null;serializer:json"`
	UpdatedAt time.Time `gorm:"type:timestamp with time zone;not null"`
	// UpdatedBy is the username of the superuser who chose the value.
	UpdatedBy string `gorm:"type:varchar(150);not null;default:''"`
}

// TableName returns the table name for the Setting struct.
func (Setting) TableName() string {
	return "agartha_settings"
}
