package model

import "time"

// CredentialCustom is a credential of a type that a superuser defined.
const CredentialCustom = "custom"

// CredentialType is a kind of credential that a superuser defined: the fields that it asks for, and how
// their values reach Ansible.
type CredentialType struct {
	ID          uint                `gorm:"primaryKey;autoIncrement:true"`
	Name        string              `gorm:"type:varchar(100);not null;uniqueIndex"`
	Description string              `gorm:"type:text;not null;default:''"`
	Fields      []CredentialField   `gorm:"type:jsonb;not null;serializer:json"`
	Injectors   CredentialInjectors `gorm:"type:jsonb;not null;serializer:json"`
	CreatedAt   time.Time           `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt   time.Time           `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (CredentialType) TableName() string {
	return "credential_types"
}

// CredentialField is one value that a credential of a type holds.
type CredentialField struct {
	// ID names the value in the templates of the injectors, between double braces.
	ID    string `json:"id" example:"token"`
	Label string `json:"label" example:"API token"`
	Help  string `json:"help"`
	// Secret values are encrypted and never shown again. Others are shown to those who may edit.
	Secret    bool `json:"secret"`
	Multiline bool `json:"multiline"`
	Optional  bool `json:"optional"`
}

// CredentialInjectors tell where the values go. Each value is a template, in which the ID of a field
// between double braces stands for its value.
type CredentialInjectors struct {
	// Variables are extra variables of the playbook.
	Variables map[string]string `json:"variables"`
	// Environment holds environment variables of ansible-playbook, for runs from the master or a runner.
	Environment map[string]string `json:"environment"`
	// Files are written for the run. The key is the variable that gets the path of the file.
	Files map[string]string `json:"files"`
}
