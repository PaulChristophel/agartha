package model

import "time"

// SavedFilter is a named set of filters for a page with a list. Only its owner can see it unless it
// is shared with everyone or a team.
type SavedFilter struct {
	ID     uint     `gorm:"primaryKey;autoIncrement:true"`
	UserID uint     `gorm:"not null;index"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE"`
	// Page is the list that the filters belong to, such as "returns".
	Page string `gorm:"type:varchar(32);not null;index"`
	Name string `gorm:"type:varchar(100);not null"`
	// Query holds the filters the way the address of the page does.
	Query     string    `gorm:"type:text;not null"`
	Shared    bool      `gorm:"not null;default:false"`
	CreatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (SavedFilter) TableName() string { return "saved_filters" }
