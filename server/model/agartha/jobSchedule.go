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

// The kinds of Git servers that commits can be marked on. Forgejo has the API of Gitea.
const (
	GitHub = "github"
	GitLab = "gitlab"
	Gitea  = "gitea"
)

// GitReport tells where to mark the commit that a webhook told about with the result of the job.
type GitReport struct {
	Server string `json:"server" example:"github" enums:"github,gitlab,gitea"`
	// URL is the address of the repository. Results of other repositories aren't reported.
	URL string `json:"url" example:"https://github.com/team/plays"`
	// CredentialID is a Git access token that may write commit statuses.
	CredentialID uint `json:"credential_id" example:"4"`
	// Label tells the mark apart from those of others. Empty means agartha/ and the name of the job.
	Label string `json:"label" example:"agartha/deploy"`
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
	// Report is set to mark the commits of the webhook with the results.
	Report *GitReport `gorm:"type:jsonb;serializer:json"`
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
