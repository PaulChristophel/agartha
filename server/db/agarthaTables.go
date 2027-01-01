package db

import (
	agartha "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

// lockTimeout is how long changing a table may wait for others to finish with it. Queries on the table
// wait meanwhile, so it must stay short.
const lockTimeout = "5s"

// statementTimeout is how long a single change may take. Waiting for a lock counts too, so it must be
// longer than lockTimeout.
const statementTimeout = "60s"

// migrateAgarthaTables creates Agartha's own tables. They don't depend on how Salt's tables store
// JSON, so every kind of migration uses this. The database or a connection pooler may set timeouts that
// are too short for this, so the transaction has its own, which don't outlast it.
func migrateAgarthaTables() error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL lock_timeout = '" + lockTimeout + "'").Error; err != nil {
			return err
		}
		if err := tx.Exec("SET LOCAL statement_timeout = '" + statementTimeout + "'").Error; err != nil {
			return err
		}
		if err := tx.AutoMigrate(agarthaTables()...); err != nil {
			return err
		}
		// From when states had no environment. Their names were unique in all of them.
		return tx.Exec("DROP INDEX IF EXISTS idx_salt_trees_kind_name").Error
	})
}

func agarthaTables() []any {
	return []any{
		&agartha.AuthUser{},
		&agartha.TwoFactor{},
		&agartha.JobTemplate{},
		&agartha.Inventory{},
		&agartha.DeviceStatus{},
		&agartha.MinionFacts{},
		&agartha.InventorySource{},
		&agartha.Playbook{},
		&agartha.PlaybookSource{},
		&agartha.PlaybookVersion{},
		&agartha.SaltTree{},
		&agartha.SaltTreeVersion{},
		&agartha.SaltTreeName{},
		&agartha.UserSettings{},
		&agartha.JobSchedule{},
		&agartha.JobRun{},
		&agartha.ChangeFreeze{},
		&agartha.APIToken{}, &agartha.CredentialType{}, &agartha.Credential{}, &agartha.CredentialDelivery{},
		&agartha.Team{}, &agartha.TeamMember{}, &agartha.TeamGroup{}, &agartha.TeamSaltGroup{}, &agartha.DirectoryGroup{}, &agartha.TeamShare{},
		&agartha.AuditEntry{}, &agartha.Setting{}, &agartha.ConformityDay{}, &agartha.FunctionDay{}, &agartha.Alert{}, &agartha.SavedFilter{},
		&agartha.Session{},
		&agartha.SessionUserMap{},
	}
}
