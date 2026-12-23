package db

import (
	agartha "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

// lockTimeout is how long changing a table may wait for others to finish with it. Queries on the table
// wait meanwhile, so it must stay short.
const lockTimeout = "5s"

// migrateAgarthaTables creates Agartha's own tables. They don't depend on how Salt's tables store
// JSON, so every kind of migration uses this. The database or a connection pooler may set a lock timeout
// that is too short for this, so the transaction has its own, which doesn't outlast it.
func migrateAgarthaTables() error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL lock_timeout = '" + lockTimeout + "'").Error; err != nil {
			return err
		}
		return tx.AutoMigrate(agarthaTables()...)
	})
}

func agarthaTables() []any {
	return []any{
		&agartha.AuthUser{},
		&agartha.JobTemplate{},
		&agartha.Inventory{},
		&agartha.DeviceStatus{},
		&agartha.MinionFacts{},
		&agartha.InventorySource{},
		&agartha.Playbook{},
		&agartha.PlaybookSource{},
		&agartha.PlaybookVersion{},
		&agartha.UserSettings{},
		&agartha.JobSchedule{},
		&agartha.JobRun{},
		&agartha.APIToken{}, &agartha.CredentialType{}, &agartha.Credential{}, &agartha.CredentialDelivery{},
		&agartha.Team{}, &agartha.TeamMember{}, &agartha.TeamGroup{}, &agartha.DirectoryGroup{}, &agartha.TeamShare{},
		&agartha.AuditEntry{}, &agartha.Setting{}, &agartha.ConformityDay{}, &agartha.FunctionDay{}, &agartha.Alert{}, &agartha.SavedFilter{},
		&agartha.Session{},
		&agartha.SessionUserMap{},
	}
}
