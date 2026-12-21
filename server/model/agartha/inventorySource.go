package model

import "time"

// InventorySource is the Git repository that a list of devices follows.
type InventorySource struct {
	InventoryID uint `gorm:"primaryKey;autoIncrement:false"`
	// URL is for HTTPS or SSH.
	URL string `gorm:"type:text;not null"`
	// Ref is a branch or a tag, or empty for the default branch.
	Ref string `gorm:"type:text;not null;default:''"`
	// File is the path of the Ansible inventory in the repository.
	File string `gorm:"type:text;not null"`
	// HostKey is what an SSH server must identify itself with. HTTPS needs none.
	HostKey string `gorm:"type:text;not null;default:''"`
	// CredentialID is the access token or SSH key to use, which UserID must be allowed to use.
	CredentialID *uint
	// KeepKeyFiles keeps the paths of SSH keys, which are files on the runner.
	KeepKeyFiles bool `gorm:"not null;default:false"`
	// Automatic makes Agartha look for new commits on its own.
	Automatic bool `gorm:"not null;default:false"`
	// UserID is who chose the repository. Changes from it count as those of that user.
	UserID uint     `gorm:"not null"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID"`
	// Commit is what the devices come from.
	Commit string `gorm:"type:varchar(64);not null;default:''"`
	// Error is why the last look failed, if it did.
	Error     string    `gorm:"type:text;not null;default:''"`
	CheckedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now();index"`
	UpdatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (InventorySource) TableName() string {
	return "inventory_sources"
}
