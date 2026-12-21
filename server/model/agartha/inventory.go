package model

import "time"

// TargetInventory is the target type of commands, playbooks and steps that run on an inventory. The
// target is then its ID. Salt never sees this type: Agartha replaces it when the job starts.
const TargetInventory = "inventory"

// Inventory is a named target. Jobs that use it follow its changes.
type Inventory struct {
	ID          uint   `gorm:"primaryKey;autoIncrement:true"`
	Name        string `gorm:"type:varchar(255);not null;index"`
	Description string `gorm:"type:text;not null;default:''"`
	Tgt         string `gorm:"type:text;not null"`
	// TgtType is one of Salt's target types.
	TgtType string   `gorm:"type:varchar(32);not null"`
	UserID  uint     `gorm:"not null;index"`
	User    AuthUser `gorm:"foreignKey:UserID;references:ID"`
	Shared  bool     `gorm:"not null;index"`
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
