package jsonPathFilter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildJSONPathSelect(t *testing.T) {
	for _, test := range []struct {
		name  string
		paths []string
		sql   string
		vars  []any
	}{
		{
			name:  "single path",
			paths: []string{"grains.os"},
			sql:   "jsonb_build_object(?::text, jsonb_path_query_first(data, ?::jsonpath)) AS data",
			vars:  []any{"os", `$."grains"."os"`},
		},
		{
			name:  "multiple paths",
			paths: []string{"os", `store."book.author"`},
			sql: "jsonb_build_object(?::text, jsonb_path_query_first(data, ?::jsonpath), " +
				"?::text, jsonb_path_query_first(data, ?::jsonpath)) AS data",
			vars: []any{"os", `$."os"`, "book.author", `$."store"."book.author"`},
		},
		{
			name:  "special characters stay in the bound parameters",
			paths: []string{`config.it's`, `config.a"b?`},
			sql: "jsonb_build_object(?::text, jsonb_path_query_first(data, ?::jsonpath), " +
				"?::text, jsonb_path_query_first(data, ?::jsonpath)) AS data",
			vars: []any{"it's", `$."config"."it's"`, `a"b?`, `$."config"."a\"b?"`},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			expr, err := BuildJSONPathSelect(test.paths, "data")
			require.NoError(t, err)
			require.Equal(t, test.sql, expr.SQL)
			require.Equal(t, test.vars, expr.Vars)
		})
	}

	_, err := BuildJSONPathSelect([]string{"os", ""}, "data")
	require.Error(t, err)
}
