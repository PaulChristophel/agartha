package model

// FunctionDay counts the returns of a function on a day. It outlasts the returns themselves.
type FunctionDay struct {
	Day       string `gorm:"primaryKey;type:date"`
	Fun       string `gorm:"primaryKey;type:text"`
	Succeeded int64  `gorm:"not null"`
	Failed    int64  `gorm:"not null"`
}

// TableName returns the table name for the FunctionDay struct.
func (FunctionDay) TableName() string { return "function_days" }
