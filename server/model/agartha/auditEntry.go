package model

import "time"

// AuditEntry records a sign-in or something that a user changed or ran. It has no foreign key to the
// user, so that entries outlive the account.
type AuditEntry struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement:true"`
	CreatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now();index"`
	UserID    *uint     `gorm:"index"`
	// Username is what was entered when a sign-in failed.
	Username string `gorm:"type:varchar(255);not null"`
	Action   string `gorm:"type:varchar(64);not null"`
	Summary  string `gorm:"type:text;not null"`
	// Status is the HTTP status of the response, or 0 until the request finishes.
	Status    int          `gorm:"not null"`
	ClientIP  string       `gorm:"type:varchar(64);not null"`
	UserAgent string       `gorm:"type:text;not null"`
	Details   AuditDetails `gorm:"type:jsonb;not null;serializer:json"`
}

func (AuditEntry) TableName() string {
	return "audit_log"
}

// AuditDetails holds what only some entries have.
type AuditDetails struct {
	Request string `json:"request,omitempty" example:"POST /api/v1/netapi/"`
	// Method is how the user signed in.
	Method string `json:"method,omitempty" example:"ldap"`
	// Reason explains a failure.
	Reason string `json:"reason,omitempty"`
	// ForwardedFor is the X-Forwarded-For header. A client can send anything in it.
	ForwardedFor string         `json:"forwarded_for,omitempty"`
	Commands     []AuditCommand `json:"commands,omitempty"`
	JIDs         []string       `json:"jids,omitempty"`
}

// AuditCommand is a Salt command that a user sent.
type AuditCommand struct {
	Client     string `json:"client" example:"local"`
	Function   string `json:"function" example:"state.apply"`
	Target     string `json:"target,omitempty" example:"web*"`
	TargetType string `json:"target_type,omitempty" example:"glob"`
	// Arguments is JSON, shortened and with likely secrets hidden.
	Arguments string `json:"arguments,omitempty"`
}
