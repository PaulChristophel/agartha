// Package saltfilter builds the SQL conditions that find Salt's jobs, returns and events by what
// they ran, and by the items of lists in their JSON data.
package saltfilter

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	salt "github.com/PaulChristophel/agartha/server/model/salt"
	"gorm.io/gorm"
)

const maxWords = 20

// errNeedsJSONB is for tables that hold text, which can't be searched for values.
var errNeedsJSONB = errors.New("filtering by function, arguments or client requires JSONB database tables")

// Where Salt keeps what ran. Salt names the arguments arg when it starts a job, and fun_args when a
// minion or runner returns. The load of a runner has its return inside.
const (
	JobFunction  = `COALESCE("load" -> 'fun', "load" -> 'return' -> 'fun')`
	JobArguments = `COALESCE("load" -> 'arg', "load" -> 'fun_args', "load" -> 'return' -> 'fun_args')`

	EventFunction  = `"data" -> 'fun'`
	EventArguments = `COALESCE("data" -> 'arg', "data" -> 'fun_args')`

	ReturnArguments = `"full_ret" -> 'fun_args'`
)

var likePattern = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`, `*`, `%`, `?`, `_`)

// Function keeps the rows that ran a function. The pattern takes * and ?. The column can hold one
// function, or a list of those that ran in one command.
func Function(query *gorm.DB, column, pattern string, jsonb bool) (*gorm.DB, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return query, nil
	}
	if !jsonb {
		return query, errNeedsJSONB
	}
	return query.Where(`EXISTS (SELECT 1 FROM (SELECT `+column+` AS value) AS ran `+
		`CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(ran.value) = 'array' `+
		`THEN ran.value ELSE jsonb_build_array(ran.value) END) AS item(value) `+
		`WHERE item.value #>> '{}' LIKE ?)`, likePattern.Replace(pattern)), nil
}

// Arguments keeps the rows whose arguments contain each of the words, in any order and case.
// Keyword arguments read as name=value.
// Client keeps the jobs that ran through a client of Salt. Only those of salt-ssh can be told apart.
func Client(query *gorm.DB, client string, jsonb bool) (*gorm.DB, error) {
	switch {
	case client == "":
		return query, nil
	case client != "ssh":
		return query, errors.New("client must be ssh")
	case !jsonb:
		return query, errNeedsJSONB
	}
	return query.Where(salt.LoadViaSSH), nil
}

func Arguments(query *gorm.DB, column, words string, jsonb bool) (*gorm.DB, error) {
	wanted := strings.Fields(words)
	if len(wanted) == 0 {
		return query, nil
	}
	if !jsonb {
		return query, errNeedsJSONB
	}
	if len(wanted) > maxWords {
		return query, fmt.Errorf("the filter for arguments takes at most %d words", maxWords)
	}
	for _, word := range wanted {
		query = query.Where(`EXISTS (SELECT 1 FROM (SELECT `+column+` AS value) AS given `+
			`CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(given.value) = 'array' `+
			`THEN given.value ELSE '[]'::jsonb END) AS item(value) `+
			// Functions that ran in one command have a list of arguments each.
			`CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(item.value) = 'array' `+
			`THEN item.value ELSE jsonb_build_array(item.value) END) AS part(value) `+
			`CROSS JOIN LATERAL (SELECT CASE WHEN jsonb_typeof(part.value) = 'object' `+
			`THEN (SELECT string_agg(entry.key || '=' || COALESCE(entry.value #>> '{}', 'None'), ' ') `+
			`FROM jsonb_each(part.value) AS entry(key, value) WHERE entry.key <> '__kwarg__') `+
			`ELSE part.value #>> '{}' END) AS shown(text) `+
			`WHERE strpos(lower(shown.text), lower(?)) > 0)`, word)
	}
	return query, nil
}

// Includes is the condition that a value is a list with an item.
func Includes(value string, item any) (string, []any, error) {
	encoded, err := json.Marshal(item)
	if err != nil {
		return "", nil, fmt.Errorf("encode comparison value: %w", err)
	}
	return `jsonb_typeof(` + value + `) = 'array' AND ` + value + ` @> CAST(? AS jsonb)`, []any{string(encoded)}, nil
}

// Text is the condition that a value is text that matches, or a list with such text. The operator
// is contains, icontains or regex.
func Text(value, operator, wanted string) (string, []any) {
	const text = `(item.value #>> '{}')`
	matches := `strpos(` + text + `, ?) > 0`
	switch operator {
	case "icontains":
		matches = `strpos(lower(` + text + `), lower(?)) > 0`
	case "regex":
		matches = text + ` ~ ?`
	}
	return `EXISTS (SELECT 1 FROM jsonb_array_elements(CASE jsonb_typeof(` + value + `) ` +
		`WHEN 'array' THEN ` + value + ` WHEN 'string' THEN jsonb_build_array(` + value + `) ` +
		`ELSE '[]'::jsonb END) AS item(value) ` +
		`WHERE jsonb_typeof(item.value) = 'string' AND ` + matches + `)`, []any{wanted}
}
