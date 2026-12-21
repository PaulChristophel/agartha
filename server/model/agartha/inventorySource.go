package model

import "time"

// InventorySource is what a list of devices follows: an Ansible inventory in a Git repository, or, if
// Plugin is set, whatever an inventory plugin of Ansible finds, such as the machines in NetBox.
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
	// Plugin is the inventory plugin that Config names. A repository has none.
	Plugin string `gorm:"type:text;not null;default:''"`
	Config string `gorm:"type:text;not null;default:''"`
	// Runner is the minion that runs the plugin. It isn't the runner of the list, because others may
	// change that one, and this one gets the credentials of UserID.
	Runner string `gorm:"type:text;not null;default:''"`
	// Credentials hold the environment variables of the plugin. UserID must be allowed to use them.
	Credentials []uint `gorm:"type:jsonb;serializer:json"`
	// Keep has patterns for the names of variables to keep, besides those of Ansible.
	Keep []string `gorm:"type:jsonb;serializer:json"`
	// Minutes is how often to run the plugin.
	Minutes int `gorm:"not null;default:0"`
	// Automatic makes Agartha look for changes on its own.
	Automatic bool `gorm:"not null;default:false"`
	// UserID is who chose the source. Changes from it count as those of that user.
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
