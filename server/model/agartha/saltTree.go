package model

import "time"

// What a SaltTree holds.
const (
	TreeStates = "states"
	TreePillar = "pillar"
)

// PillarFile is the only file of a tree with pillar.
const PillarFile = "init.sls"

// SaltTree is a folder of Salt states, or the pillar for some minions, that users write in Agartha. The
// modules in extras/fileserver, extras/tops and extras/pillar read these tables on the Salt master. Only its owner
// can see it in Agartha unless it is shared.
type SaltTree struct {
	ID   uint   `gorm:"primaryKey;autoIncrement:true"`
	Kind string `gorm:"type:varchar(16);not null;uniqueIndex:idx_salt_trees_kind_name_saltenv"`
	// Name is part of the names of the states and of the keys in pillar, so it never changes.
	Name string `gorm:"type:varchar(64);not null;uniqueIndex:idx_salt_trees_kind_name_saltenv"`
	// Saltenv is the environment of Salt that has the states, or the pillar (pillarenv). It never changes
	// either, but each environment can have states and pillar with the same name.
	Saltenv     string   `gorm:"type:varchar(64);not null;default:base;uniqueIndex:idx_salt_trees_kind_name_saltenv"`
	Description string   `gorm:"type:text;not null;default:''"`
	UserID      uint     `gorm:"not null;index"`
	User        AuthUser `gorm:"foreignKey:UserID;references:ID"`
	Shared      bool     `gorm:"not null;default:false"`
	// Served offers the latest version to the Salt master.
	Served bool `gorm:"not null;default:false"`
	// Minions are the targets of the minions that get the pillar, or the states with each highstate. Each
	// is a compound matcher of Salt, such as an ID, a glob or G@os:Debian.
	Minions []string `gorm:"type:jsonb;not null;default:'[]';serializer:json"`
	// Inventories are saved inventories whose minions get it too.
	Inventories []TreeInventory `gorm:"type:jsonb;not null;default:'[]';serializer:json"`
	Version     int             `gorm:"not null"`
	// Checksum is the SHA-256 of the latest archive in hex. The master only gets archives that it doesn't
	// have yet.
	Checksum  string    `gorm:"type:varchar(64);not null"`
	CreatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (SaltTree) TableName() string { return "salt_trees" }

// TreeInventory is an inventory with the target that it had when someone whose permissions cover that
// target saved the tree or the inventory. The Salt master uses this target.
type TreeInventory struct {
	ID      uint   `json:"id"`
	Name    string `json:"name"`
	Tgt     string `json:"tgt"`
	TgtType string `json:"tgt_type"`
}

// SaltTreeVersion holds the files that a tree had at one time. Versions never change.
type SaltTreeVersion struct {
	TreeID  uint     `gorm:"primaryKey;autoIncrement:false"`
	Tree    SaltTree `gorm:"foreignKey:TreeID;references:ID;constraint:OnDelete:CASCADE"`
	Version int      `gorm:"primaryKey;autoIncrement:false"`
	// Archive is a zip file.
	Archive   []byte    `gorm:"type:bytea;not null"`
	UserID    uint      `gorm:"not null"`
	User      AuthUser  `gorm:"foreignKey:UserID;references:ID"`
	CreatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (SaltTreeVersion) TableName() string { return "salt_tree_versions" }

// SaltTreeName remembers who used a name, also after the tree was deleted. Top files and other states
// can still refer to it, so nobody else may put other states there.
type SaltTreeName struct {
	Kind   string `gorm:"primaryKey;type:varchar(16)"`
	Name   string `gorm:"primaryKey;type:varchar(64)"`
	UserID uint   `gorm:"not null"`
}

func (SaltTreeName) TableName() string { return "salt_tree_names" }
