package model

import "time"

// When a schedule or a saved job tells about its runs.
const (
	NotifyNever   = "never"
	NotifyFailure = "failure"
	NotifyAlways  = "always"
)

// What a webhook tells about.
const (
	WebhookPush = "push"
	WebhookTag  = "tag"
)

// Webhook starts the job of a schedule when a Git server tells about a push or a new tag.
type Webhook struct {
	Event string `json:"event" example:"push" enums:"push,tag"`
	// Pattern limits the branches or tags, such as release/*. Empty means all.
	Pattern string `json:"pattern" example:"main"`
}

// JobSchedule runs a saved job of its owner, with the rights that the owner has at that time.
type JobSchedule struct {
	ID     uint        `gorm:"primaryKey;autoIncrement:true"`
	JobID  uint        `gorm:"not null;index"`
	Job    JobTemplate `gorm:"foreignKey:JobID;references:ID;constraint:OnDelete:CASCADE"`
	UserID uint        `gorm:"not null;index"`
	User   AuthUser    `gorm:"foreignKey:UserID;references:ID"`
	// Webhook is set for a schedule without times. WebhookID is the random part of its address.
	Webhook   *Webhook `gorm:"type:jsonb;serializer:json"`
	WebhookID *string  `gorm:"type:varchar(64);uniqueIndex"`
	// Cron is empty for a schedule that runs once, at RunAt.
	Cron     string     `gorm:"type:varchar(255);not null;default:''"`
	RunAt    *time.Time `gorm:"type:timestamp with time zone"`
	TimeZone string     `gorm:"type:varchar(64);not null"`
	Enabled  bool       `gorm:"not null"`
	// NextRun is empty if nothing is left to run.
	NextRun *time.Time `gorm:"type:timestamp with time zone;index"`
	// TimeLimit is how many minutes a run may take before it counts as failed.
	TimeLimit int `gorm:"not null"`
	// Notify is one of never, failure and always.
	Notify   string   `gorm:"type:varchar(16);not null"`
	Channels []string `gorm:"type:jsonb;not null;serializer:json"`
	// Answers answer the survey of the job.
	Answers   map[string]any `gorm:"type:jsonb;serializer:json"`
	CreatedAt time.Time      `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt time.Time      `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (JobSchedule) TableName() string {
	return "job_schedules"
}
