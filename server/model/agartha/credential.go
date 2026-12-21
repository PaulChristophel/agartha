package model

import "time"

// The kinds of credentials.
const (
	CredentialVaultPassword = "vault_password"
	CredentialVariables     = "secret_variables"
	CredentialSSHKey        = "ssh_key"
	CredentialGitToken      = "git_token"
	// CredentialDeviceLogin is a user with passwords for devices.
	CredentialDeviceLogin = "device_login"
)

// Credential is a secret for playbooks. Only its owner can see it unless it is shared, and even
// then nobody can read the secret back: Agartha only hands it to Ansible.
type Credential struct {
	ID          uint   `gorm:"primaryKey;autoIncrement:true"`
	Name        string `gorm:"type:varchar(100);not null"`
	Kind        string `gorm:"type:varchar(32);not null"`
	Description string `gorm:"type:text;not null;default:''"`
	// Username goes with SSH keys and Git tokens. It isn't secret.
	Username string `gorm:"type:varchar(255);not null;default:''"`
	// Names are the variables that the credential sets, so that users see them without the values.
	Names []string `gorm:"type:jsonb;not null;serializer:json"`
	// Secret is encrypted with the key from the configuration.
	Secret    []byte    `gorm:"type:bytea;not null"`
	UserID    uint      `gorm:"not null;index"`
	User      AuthUser  `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE"`
	Shared    bool      `gorm:"index"`
	CreatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (Credential) TableName() string {
	return "credentials"
}

// CredentialDelivery hands the credentials of one run to Ansible. The agartha ext_pillar of the
// Salt master gives Payload to Minions as pillar; on the master, the run reads and deletes it.
// Agartha deletes it as soon as the files are written. Payload is encrypted with
// credentials.delivery_key, which the Salt master has too.
type CredentialDelivery struct {
	ID        string            `gorm:"type:char(32);primaryKey"`
	Minions   []string          `gorm:"type:jsonb;not null;serializer:json"`
	Payload   map[string]string `gorm:"type:jsonb;not null;serializer:json"`
	ExpiresAt time.Time         `gorm:"type:timestamp with time zone;not null;index"`
}

func (CredentialDelivery) TableName() string {
	return "credential_deliveries"
}
