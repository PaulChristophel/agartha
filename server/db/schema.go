package db

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

const migrationsTable = "schema_migrations"

// SchemaState tells whether the database fits this version of Agartha.
type SchemaState struct {
	// Migration is the version of the SQL migrations in the database, and Needed the one that this
	// version of Agartha comes with.
	Migration int
	Needed    int
	// Dirty tells that a migration stopped halfway.
	Dirty bool
	// Missing are tables of Agartha, and columns such as job_runs.jid, that the database lacks. They
	// have no SQL migrations, so Migration doesn't tell about them.
	Missing []string
}

// Outdated tells whether "agartha migrate" has to run. A database that is newer than this version of
// Agartha isn't outdated, such as while several servers are updated one after another.
func (s SchemaState) Outdated() bool { return s.Migration < s.Needed || len(s.Missing) > 0 }

// CheckSchema compares the database with what this version of Agartha needs. It changes nothing.
func CheckSchema(ctx context.Context, database *gorm.DB) (SchemaState, error) {
	state := SchemaState{Missing: []string{}}
	var err error
	if state.Needed, err = latestMigration(); err != nil {
		return state, err
	}
	database = database.WithContext(ctx)
	var columns []struct{ TableName, ColumnName string }
	err = database.Raw(`SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = ANY (current_schemas(false))`).Scan(&columns).Error
	if err != nil {
		return state, fmt.Errorf("read the columns of the database: %w", err)
	}
	found := map[string]map[string]bool{}
	for _, column := range columns {
		if found[column.TableName] == nil {
			found[column.TableName] = map[string]bool{}
		}
		found[column.TableName][column.ColumnName] = true
	}
	for _, table := range agarthaTables() {
		statement := gorm.Statement{DB: database}
		if err := statement.Parse(table); err != nil {
			return state, fmt.Errorf("read the model %T: %w", table, err)
		}
		if found[statement.Schema.Table] == nil {
			state.Missing = append(state.Missing, statement.Schema.Table)
			continue
		}
		for _, name := range statement.Schema.DBNames {
			if !statement.Schema.FieldsByDBName[name].IgnoreMigration && !found[statement.Schema.Table][name] {
				state.Missing = append(state.Missing, statement.Schema.Table+"."+name)
			}
		}
	}
	slices.Sort(state.Missing)
	if found[migrationsTable] == nil {
		return state, nil
	}
	var migration struct {
		Version int
		Dirty   bool
	}
	if err := database.Raw("SELECT version, dirty FROM " + migrationsTable + " LIMIT 1").Scan(&migration).Error; err != nil {
		return state, fmt.Errorf("read the version of the database: %w", err)
	}
	state.Migration, state.Dirty = migration.Version, migration.Dirty
	return state, nil
}

// latestMigration returns the highest version of the SQL migrations in this program.
func latestMigration() (int, error) {
	files, err := fs.Glob(migrationsFS, "migrations/*.up.sql")
	if err != nil {
		return 0, fmt.Errorf("list the migrations: %w", err)
	}
	latest := 0
	for _, file := range files {
		number, _, _ := strings.Cut(strings.TrimPrefix(file, "migrations/"), "_")
		version, err := strconv.Atoi(number)
		if err != nil {
			return 0, fmt.Errorf("version of the migration %s: %w", file, err)
		}
		latest = max(latest, version)
	}
	return latest, nil
}
