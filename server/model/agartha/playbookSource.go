package model

import "time"

// PlaybookSource is the Git repository that a playbook follows. New commits become new versions.
type PlaybookSource struct {
	PlaybookID uint   `gorm:"primaryKey;autoIncrement:false"`
	URL        string `gorm:"type:text;not null"`
	// Ref is a branch or a tag, or empty for the default branch.
	Ref string `gorm:"type:text;not null;default:''"`
	// Folder is the part of the repository that the project consists of, or empty for all of it.
	Folder string `gorm:"type:text;not null;default:''"`
	// Entry is the path of the playbook in the folder.
	Entry string `gorm:"type:text;not null"`
	// HostKey is what an SSH server must identify itself with. HTTPS needs none.
	HostKey string `gorm:"type:text;not null;default:''"`
	// CredentialID is the access token or SSH key to use, which UserID must be allowed to use.
	CredentialID *uint
	// Automatic makes Agartha look for new commits on its own.
	Automatic bool `gorm:"not null;default:false"`
	// UserID is who chose the repository. That user is the author of the versions from it.
	UserID uint     `gorm:"not null"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID"`
	// Commit is what the latest version comes from.
	Commit string `gorm:"type:varchar(64);not null;default:''"`
	// Error is why the last look failed, if it did.
	Error     string    `gorm:"type:text;not null;default:''"`
	CheckedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now();index"`
	UpdatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (PlaybookSource) TableName() string {
	return "playbook_sources"
}
