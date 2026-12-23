// Package saltargs writes the arguments of Salt commands on one line, for lists of jobs.
package saltargs

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/PaulChristophel/agartha/server/audit"
)

// maxLength is in characters. The pages of a job show its arguments in full.
const maxLength = 200

// Text joins arguments like on Salt's command line, such as "webserver test=True". It hides what
// looks like a secret and the content of objects, such as pillar data. A command that ran several
// functions has a list of arguments for each.
func Text(functions []string, arguments any) string {
	given, ok := arguments.([]any)
	if !ok || len(given) == 0 {
		return ""
	}
	if len(functions) < 2 {
		return shorten(line(functions, given))
	}
	parts := []string{}
	for i, item := range given {
		own, isList := item.([]any)
		if !isList || i >= len(functions) {
			// Without knowing which function they belong to, a secret one could go unnoticed.
			return shorten(line(functions, given))
		}
		if text := line(functions[i:i+1], own); text != "" {
			parts = append(parts, functions[i]+": "+text)
		}
	}
	return shorten(strings.Join(parts, "; "))
}

// Functions reads what a job ran: one function, a list of them, or the text {a,b} that Salt stores
// with returns.
func Functions(value any) []string {
	switch value := value.(type) {
	case string:
		if inner, found := strings.CutPrefix(value, "{"); found {
			return strings.Split(strings.TrimSuffix(inner, "}"), ",")
		}
		return []string{value}
	case []any:
		names := make([]string, len(value))
		for i, item := range value {
			names[i], _ = item.(string)
		}
		return names
	}
	return nil
}

func line(functions []string, arguments []any) string {
	if len(arguments) == 0 {
		return ""
	}
	if slices.ContainsFunc(functions, audit.IsSecret) {
		return audit.Hidden
	}
	words := []string{}
	for _, argument := range arguments {
		named, ok := argument.(map[string]any)
		if !ok {
			words = append(words, write(audit.HideSecrets(argument)))
			continue
		}
		safe, _ := audit.HideSecrets(named).(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(safe)) {
			if !strings.HasPrefix(name, "__") {
				words = append(words, name+"="+write(safe[name]))
			}
		}
	}
	// A secret can also follow its name as an argument of its own.
	text, _ := audit.HideSecrets(strings.Join(words, " ")).(string)
	return text
}

func write(value any) string {
	switch value := value.(type) {
	case nil:
		return "None"
	case bool:
		if value {
			return "True"
		}
		return "False"
	case string:
		first, rest, _ := strings.Cut(strings.TrimSpace(value), "\n")
		if rest != "" {
			first = strings.TrimSpace(first) + " …"
		}
		return first
	case map[string]any:
		if len(value) == 0 {
			return "{}"
		}
		return "{…}"
	case []any:
		items := make([]string, len(value))
		for i, item := range value {
			items[i] = write(item)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

func shorten(text string) string {
	characters := []rune(text)
	if len(characters) <= maxLength {
		return text
	}
	return string(characters[:maxLength-1]) + "…"
}
