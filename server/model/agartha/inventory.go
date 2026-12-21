package model

import "time"

// TargetInventory is the target type of commands, playbooks and steps that run on an inventory. The
// target is then its ID. Salt never sees this type: Agartha replaces it when the job starts.
const TargetInventory = "inventory"

// TargetDevices is the target type of inventories that list devices without a minion. Their target is
// the ID of the runner, which is the minion from which Ansible reaches them.
const TargetDevices = "devices"

// Inventory is a named target. Jobs that use it follow its changes.
type Inventory struct {
	ID          uint   `gorm:"primaryKey;autoIncrement:true"`
	Name        string `gorm:"type:varchar(255);not null;index"`
	Description string `gorm:"type:text;not null;default:''"`
	Tgt         string `gorm:"type:text;not null"`
	// TgtType is one of Salt's target types, or TargetDevices.
	TgtType string `gorm:"type:varchar(32);not null"`
	// Devices is set if the inventory lists devices.
	Devices *DeviceList `gorm:"type:jsonb;serializer:json"`
	// Ansible is what playbooks get to know about the minions, if anything. Device lists hold that
	// themselves.
	Ansible *InventoryAnsible `gorm:"type:jsonb;serializer:json"`
	// Source is the Git repository that the devices come from, if any.
	Source *InventorySource `gorm:"foreignKey:InventoryID;references:ID;constraint:OnDelete:CASCADE"`
	UserID uint             `gorm:"not null;index"`
	User   AuthUser         `gorm:"foreignKey:UserID;references:ID"`
	Shared bool             `gorm:"not null;index"`
	// EditedByID is set if someone other than the owner changed the target, until the owner saves it.
	// Such an inventory is never used unattended with the rights of the owner.
	EditedByID *uint     `gorm:"column:edited_by_id"`
	EditedBy   *AuthUser `gorm:"foreignKey:EditedByID;references:ID;constraint:OnDelete:SET NULL"`
	CreatedAt  time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt  time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (Inventory) TableName() string {
	return "inventories"
}
