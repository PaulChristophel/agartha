package model

import "time"

// Team is a group of users to share things with.
type Team struct {
	ID          uint      `gorm:"primaryKey;autoIncrement:true"`
	Name        string    `gorm:"type:varchar(100);not null;uniqueIndex:idx_teams_lower_name,expression:lower(name)"`
	Description string    `gorm:"type:text;not null;default:''"`
	CreatedAt   time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
	UpdatedAt   time.Time `gorm:"type:timestamp with time zone;not null;default:now()"`
}

func (Team) TableName() string { return "teams" }

// TeamMember is a user who was added to a team by hand. Users in one of its LDAP groups are members
// too, without a row here.
type TeamMember struct {
	TeamID uint     `gorm:"primaryKey;autoIncrement:false"`
	Team   Team     `gorm:"foreignKey:TeamID;references:ID;constraint:OnDelete:CASCADE"`
	UserID uint     `gorm:"primaryKey;autoIncrement:false;index"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE"`
	// Admin may change the team and its members.
	Admin bool `gorm:"not null;default:false"`
}

func (TeamMember) TableName() string { return "team_members" }

// TeamGroup makes everyone in an LDAP group a member of a team.
type TeamGroup struct {
	TeamID uint `gorm:"primaryKey;autoIncrement:false"`
	Team   Team `gorm:"foreignKey:TeamID;references:ID;constraint:OnDelete:CASCADE"`
	// Match is the common name or the distinguished name of the group as DirectoryGroup holds it.
	Match string `gorm:"primaryKey;type:varchar(1000);index"`
	// Name is the group as it was typed.
	Name string `gorm:"type:varchar(1000);not null"`
}

func (TeamGroup) TableName() string { return "team_groups" }

// TeamSaltGroup gives the members of a team what Salt's external_auth allows a group of Agartha. The
// agartha module on the Salt master reads this table.
type TeamSaltGroup struct {
	TeamID uint `gorm:"primaryKey;autoIncrement:false"`
	Team   Team `gorm:"foreignKey:TeamID;references:ID;constraint:OnDelete:CASCADE"`
	// Name is the group as external_auth has it, without the % at the end.
	Name string `gorm:"primaryKey;type:varchar(255)"`
}

func (TeamSaltGroup) TableName() string { return "team_salt_groups" }

// DirectoryGroup is an LDAP group that a user was in at the last sign-in.
type DirectoryGroup struct {
	UserID uint     `gorm:"primaryKey;autoIncrement:false"`
	User   AuthUser `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE"`
	DN     string   `gorm:"column:dn;primaryKey;type:varchar(1000);index"`
	CN     string   `gorm:"column:cn;type:varchar(1000);not null;index"`
}

func (DirectoryGroup) TableName() string { return "directory_groups" }

// What can be shared with teams.
const (
	SharedJob        = "saved_job"
	SharedPlaybook   = "playbook"
	SharedCredential = "credential"
	SharedInventory  = "inventory"
	SharedFilter     = "saved_filter"
	SharedSaltTree   = "salt_tree"
)

// What the members of a team may do with something that is shared with them.
const (
	RoleUse  = "use"
	RoleEdit = "edit"
)

// TeamShare lets a team use or edit something. ObjectID is the ID of a saved job, playbook,
// inventory, credential, saved filter or Salt tree, depending on Kind.
type TeamShare struct {
	Kind     string `gorm:"primaryKey;type:varchar(16)"`
	ObjectID uint   `gorm:"primaryKey;autoIncrement:false"`
	TeamID   uint   `gorm:"primaryKey;autoIncrement:false;index"`
	Team     Team   `gorm:"foreignKey:TeamID;references:ID;constraint:OnDelete:CASCADE"`
	Role     string `gorm:"type:varchar(16);not null"`
}

func (TeamShare) TableName() string { return "team_shares" }
