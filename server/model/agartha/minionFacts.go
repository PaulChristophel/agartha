package model

import "time"

// MinionFacts are the facts that Ansible last gathered on a minion, when a playbook ran on the minion
// itself or reached it from the Salt master. They leave out the environment of the shell.
type MinionFacts struct {
	Minion string `gorm:"primaryKey;type:varchar(255)"`
	// RunID is the run that gathered the facts. The run may be gone.
	RunID   uint           `gorm:"not null"`
	RunName string         `gorm:"type:varchar(255);not null"`
	Facts   map[string]any `gorm:"type:jsonb;not null;serializer:json"`
	FactsAt time.Time      `gorm:"type:timestamp with time zone;not null"`
}

func (MinionFacts) TableName() string {
	return "minion_facts"
}
