package jsonPathFilter

import (
	"encoding/json"
	"fmt"
	"strings"
)

// splitPath splits a dotted JSON path into its keys. A key that contains a period must be
// wrapped in double quotes, as in grains."id.test". Empty keys are ignored.
func splitPath(path string) ([]string, error) {
	var keys []string
	for rest := strings.TrimSpace(path); rest != ""; {
		var key string
		if end := strings.Index(rest[1:], `"`); rest[0] == '"' && end >= 0 {
			key, rest = rest[1:end+1], rest[end+2:]
			rest = strings.TrimPrefix(rest, ".")
		} else {
			key, rest, _ = strings.Cut(rest, ".")
		}
		if key != "" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("empty JSON path")
	}
	return keys, nil
}

// toJSONPath builds a PostgreSQL jsonpath expression with every key quoted.
func toJSONPath(keys []string) (string, error) {
	var path strings.Builder
	path.WriteString("$")
	for _, key := range keys {
		quoted, err := json.Marshal(key)
		if err != nil {
			return "", err
		}
		path.WriteString(".")
		path.Write(quoted)
	}
	return path.String(), nil
}
