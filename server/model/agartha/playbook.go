package model

import "time"

// Playbook is a stored Ansible playbook. Only its owner can see it unless it is shared.
type Playbook struct {
	ID          uint     `gorm:"primaryKey;autoIncrement:true"`
	Name        string   `gorm:"type:varchar(255);not null"`
	Description string   `gorm:"type:text;not null;default:''"`
	UserID      uint     `gorm:"not null;index"`
	User        AuthUser `gorm:"foreignKey:UserID;references:ID"`
	Shared      bool     `gorm:"not null;default:false"`
	Version     int      `gorm:"not null"`
	// Source is the Git repository that it follows, if any.
	Source    *PlaybookSource `gorm:"foreignKey:PlaybookID;references:ID;constraint:OnDelete:CASCADE"`
	CreatedAt time.Time       `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt time.Time       `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (Playbook) TableName() string {
	return "playbooks"
}

// PlaybookVersion holds the contents that a playbook had at one time. Versions never change.
type PlaybookVersion struct {
	PlaybookID uint     `gorm:"primaryKey;autoIncrement:false"`
	Playbook   Playbook `gorm:"foreignKey:PlaybookID;references:ID;constraint:OnDelete:CASCADE"`
	Version    int      `gorm:"primaryKey;autoIncrement:false"`
	Content    string   `gorm:"type:text;not null"`
	// Archive is a zip file with a whole project, in which Entry is the path of the playbook. Both
	// are empty for a playbook in a single file.
	Archive []byte `gorm:"type:bytea"`
	Entry   string `gorm:"type:text;not null;default:''"`
	// Commit is where the contents come from, if the playbook follows a Git repository.
	Commit    string    `gorm:"type:varchar(64);not null;default:''"`
	UserID    uint      `gorm:"not null"`
	User      AuthUser  `gorm:"foreignKey:UserID;references:ID"`
	CreatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (PlaybookVersion) TableName() string {
	return "playbook_versions"
}
