package model

import "time"

// HostRecap counts the tasks of a playbook on one host, as Ansible's recap at the end does.
type HostRecap struct {
	Host string `json:"host" example:"pi-lobby"`
	// Minion is where Ansible ran for this host.
	Minion      string `json:"minion,omitempty" example:"runner1"`
	Ok          int    `json:"ok"`
	Changed     int    `json:"changed"`
	Failures    int    `json:"failures"`
	Unreachable int    `json:"unreachable"`
	Skipped     int    `json:"skipped"`
	Rescued     int    `json:"rescued"`
	Ignored     int    `json:"ignored"`
}

// Failed tells whether the playbook failed on the host or couldn't reach it.
func (r HostRecap) Failed() bool { return r.Failures > 0 || r.Unreachable > 0 }

// DeviceStatus is what Agartha last learned about a device of an inventory from a playbook: how the
// playbook went there, and the facts that Ansible gathered, if it did.
type DeviceStatus struct {
	InventoryID uint      `gorm:"primaryKey;autoIncrement:false"`
	Inventory   Inventory `gorm:"foreignKey:InventoryID;references:ID;constraint:OnDelete:CASCADE"`
	Host        string    `gorm:"primaryKey;type:varchar(255)"`
	// RunID is the last run of a playbook on the device. The run may be gone.
	RunID   uint      `gorm:"not null"`
	RunName string    `gorm:"type:varchar(255);not null"`
	Recap   HostRecap `gorm:"type:jsonb;not null;serializer:json"`
	// Facts are from the last run that gathered them, without the environment of the shell.
	Facts     map[string]any `gorm:"type:jsonb;serializer:json"`
	FactsAt   *time.Time     `gorm:"type:timestamp with time zone"`
	UpdatedAt time.Time      `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (DeviceStatus) TableName() string {
	return "device_statuses"
}
