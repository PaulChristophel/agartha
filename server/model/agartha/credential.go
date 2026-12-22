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
	// These sign in to a store that holds the secrets of other credentials.
	CredentialHashiCorpVault = "hashicorp_vault"
	CredentialOnePassword    = "onepassword"
	CredentialAWSSecrets     = "aws_secrets_manager"
	CredentialAzureKeyVault  = "azure_key_vault"
)

// StoreSettings say how to reach a store. None of them is secret.
type StoreSettings struct {
	// Address starts with https://. 1Password needs one only for a Connect server, AWS only for another
	// endpoint than its own, and Azure Key Vault the address of the vault.
	Address string `json:"address" example:"https://vault.example.com:8200"`
	// Namespace is for HashiCorp Vault Enterprise.
	Namespace string `json:"namespace"`
	// Auth is token or approle, for HashiCorp Vault.
	Auth string `json:"auth" enums:"token,approle"`
	// RoleID and Mount are for AppRole. Mount is approle by default.
	RoleID string `json:"role_id"`
	Mount  string `json:"mount"`
	// Region and AccessKeyID are for AWS. The secret access key is the secret of the credential.
	Region      string `json:"region,omitempty" example:"eu-central-1"`
	AccessKeyID string `json:"access_key_id,omitempty"`
	// TenantID and ClientID are for Azure: a service principal with a client secret.
	TenantID string `json:"tenant_id,omitempty"`
	ClientID string `json:"client_id,omitempty"`
}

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
	// Settings say how to reach a secret store, for the kinds that sign in to one.
	Settings *StoreSettings `gorm:"type:jsonb;serializer:json"`
	// StoreID is the credential of the secret store that holds the secret. Secret is empty then.
	StoreID *uint `gorm:"index"`
	// References tell where each part of the secret is in the store.
	References map[string]string `gorm:"type:jsonb;serializer:json"`
	// TypeID is the type of a custom credential.
	TypeID *uint           `gorm:"index"`
	Type   *CredentialType `gorm:"foreignKey:TypeID;references:ID;constraint:OnDelete:RESTRICT"`
	// Inputs are the values of the fields of a custom credential that aren't secret.
	Inputs map[string]string `gorm:"type:jsonb;serializer:json"`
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
