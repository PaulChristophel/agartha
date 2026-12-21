package db

import (
	agartha "github.com/PaulChristophel/agartha/server/model/agartha"
)

// migrateAgarthaTables creates Agartha's own tables. They don't depend on how Salt's tables store
// JSON, so every kind of migration uses this.
func migrateAgarthaTables() error {
	return DB.AutoMigrate(
		&agartha.AuthUser{},
		&agartha.JobTemplate{},
		&agartha.Inventory{},
		&agartha.InventorySource{},
		&agartha.Playbook{},
		&agartha.PlaybookSource{},
		&agartha.PlaybookVersion{},
		&agartha.UserSettings{},
		&agartha.JobSchedule{},
		&agartha.JobRun{},
		&agartha.APIToken{}, &agartha.Credential{}, &agartha.CredentialDelivery{},
		&agartha.Team{}, &agartha.TeamMember{}, &agartha.TeamGroup{}, &agartha.DirectoryGroup{}, &agartha.TeamShare{},
		&agartha.AuditEntry{},
		&agartha.Session{},
		&agartha.SessionUserMap{},
	)
}
