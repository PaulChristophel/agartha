package jsonPathFilter

import (
	"strings"

	"gorm.io/gorm/clause"
)

// BuildJSONPathSelect builds a select expression that collects the values at jsonPaths into one
// JSON object named after the column. Each value is keyed by the last part of its path, and is null
// when the row doesn't have it.
//
// Paths are dotted, and a key that contains a period must be double-quoted. They come from the
// request, so they are only ever passed as bound parameters. The column is written into the SQL
// as it is and must never come from the request.
func BuildJSONPathSelect(jsonPaths []string, column string) (clause.Expr, error) {
	parts := make([]string, 0, len(jsonPaths))
	vars := make([]any, 0, len(jsonPaths)*2)
	for _, path := range jsonPaths {
		keys, err := splitPath(path)
		if err != nil {
			return clause.Expr{}, err
		}
		jsonPath, err := toJSONPath(keys)
		if err != nil {
			return clause.Expr{}, err
		}
		parts = append(parts, "?::text, jsonb_path_query_first("+column+", ?::jsonpath)")
		vars = append(vars, keys[len(keys)-1], jsonPath)
	}

	return clause.Expr{
		SQL:  "jsonb_build_object(" + strings.Join(parts, ", ") + ") AS " + column,
		Vars: vars,
	}, nil
}

// BuildJSONPathOrder builds the expression that sorts by the value at path. It keeps the JSON type,
// so numbers sort as numbers, and treats a JSON null like a missing value. The path is bound, as in
// BuildJSONPathSelect. It also returns the last key of the path, which names the field.
func BuildJSONPathOrder(path string, column string) (string, clause.Expr, error) {
	keys, err := splitPath(path)
	if err != nil {
		return "", clause.Expr{}, err
	}
	jsonPath, err := toJSONPath(keys)
	if err != nil {
		return "", clause.Expr{}, err
	}
	return keys[len(keys)-1], clause.Expr{
		SQL:  "NULLIF(jsonb_path_query_first(" + column + ", ?::jsonpath), 'null'::jsonb)",
		Vars: []any{jsonPath},
	}, nil
}

// textAccessor reads the value at keys as text.
func textAccessor(column string, keys []string) clause.Expr {
	vars := make([]any, len(keys))
	for i, key := range keys {
		vars[i] = key
	}
	return clause.Expr{
		SQL:  "jsonb_extract_path_text(" + column + strings.Repeat(", ?", len(keys)) + ")",
		Vars: vars,
	}
}
