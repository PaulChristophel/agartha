package model

import "time"

// JobCommand is a Salt command as the Run page builds it.
type JobCommand struct {
	Client  string         `json:"client" example:"local"`
	Async   bool           `json:"async"`
	Batch   string         `json:"batch" example:"10%"`
	Timeout string         `json:"timeout" example:"30"`
	Tgt     string         `json:"tgt" example:"web*"`
	TgtType string         `json:"tgtType" example:"glob"`
	Fun     string         `json:"fun" example:"state.apply"`
	Args    []any          `json:"args" swaggertype:"array,object"`
	Kwargs  map[string]any `json:"kwargs" swaggertype:"object"`
}

// JobTemplate is a saved job. Only its owner can see it unless it is shared.
type JobTemplate struct {
	ID          uint       `gorm:"primaryKey;autoIncrement:true"`
	Name        string     `gorm:"type:varchar(255);not null;index"`
	Description string     `gorm:"type:text;not null;default:''"`
	Job         JobCommand `gorm:"type:jsonb;not null;serializer:json"`
	UserID      uint       `gorm:"not null;index"`
	User        AuthUser   `gorm:"foreignKey:UserID;references:ID"`
	Shared      bool       `gorm:"index"`
	CreatedAt   time.Time  `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt   time.Time  `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (JobTemplate) TableName() string {
	return "job_templates"
}
