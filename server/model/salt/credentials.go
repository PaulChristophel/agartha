package model

import (
	"maps"
	"slices"
	"strings"

	"gorm.io/gorm"
)

// Salt stores how a job was authorized with it: the user's token in the kwargs, and the key that
// lets programs on the master publish jobs. What users pass to functions is in arg instead.
var (
	loadCredentials = []string{"key", "token", "password"}

	// LoadWithoutCredentials is the SQL expression for the JSONB load of a job as users may see it.
	// Filters must use it, because they could be used to guess what is hidden.
	LoadWithoutCredentials = `(CASE WHEN jsonb_typeof("load") = 'object' THEN ` +
		`(CASE WHEN jsonb_typeof("load" -> 'kwargs') = 'object' ` +
		`THEN jsonb_set("load", '{kwargs}', ("load" -> 'kwargs') - ` + credentialArray + `) ` +
		`ELSE "load" END) - ` + credentialArray + ` ELSE "load" END)`

	credentialArray = `'{` + strings.Join(loadCredentials, ",") + `}'::text[]`
)

// AfterFind takes credentials out of every job that is read.
func (j *JID) AfterFind(*gorm.DB) error {
	switch load := j.Load.Data.(type) {
	case map[string]any:
		withoutCredentials(load)
		if kwargs, ok := load["kwargs"].(map[string]any); ok {
			withoutCredentials(kwargs)
		}
	case string:
		// Text that isn't valid JSON can't be searched for credentials.
		j.Load.Data = "The data of this job isn't valid JSON."
	}
	return nil
}

func withoutCredentials(object map[string]any) {
	maps.DeleteFunc(object, func(name string, _ any) bool { return slices.Contains(loadCredentials, name) })
}
