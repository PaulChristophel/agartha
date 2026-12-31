package saltaccess

import (
	"regexp/syntax"
	"slices"
	"strings"
)

// harmlessModules only have functions that try the connection or show Salt's documentation. They
// are often granted on all minions, so they shouldn't open the data of these.
var harmlessModules = []string{"test.", "sys."}

// enoughText tells harmless modules from others. maxStarts keeps odd rules from taking long.
const (
	enoughText = 5
	maxStarts  = 1000
)

// RestrictMinions limits the minions and jobs that the scope opens to where the permissions allow
// more than the harmless functions. The rest of the scope stays the same.
//
//   - "test.ping", "test.*" and {"*": ["sys.doc"]} open nothing.
//   - "state.apply", ".*" and "test.ping|state.apply" open all minions.
//   - {"web*": ["test.ping", "state.apply"]} opens the matching minions.
//
// Runners count as before, because only those that show data do.
func (s Scope) RestrictMinions(permissions any) Scope {
	reading := parseReading(entriesOf(permissions), grantsMore)
	s.AllMinions, s.AllJobs, s.Targets, s.minions = reading.AllMinions, reading.AllJobs, reading.Targets, reading.minions
	return s
}

// grantsMore is grantsAnything without the harmless functions.
func grantsMore(functions any) bool {
	switch functions := functions.(type) {
	case string:
		return grantsAnything(functions) && !isHarmless(functions)
	case []any:
		return slices.ContainsFunc(functions, grantsMore)
	case map[string]any:
		// A function with limits on its arguments.
		if len(functions) == 1 {
			for function := range functions {
				return grantsMore(function)
			}
		}
	}
	return false
}

// isHarmless reports whether everything that a rule allows is in a harmless module. Rules are regular
// expressions, but people write "test.*" and "test.ping", so an unescaped dot counts as one. Rules
// that only Python can read are not harmless.
func isHarmless(rule string) bool {
	expression, err := syntax.Parse(rule, syntax.Perl)
	if err != nil {
		return false
	}
	starts, ok := extend([]start{{}}, expression)
	return ok && len(starts) > 0 && !slices.ContainsFunc(starts, func(found start) bool {
		// Salt doesn't tie the end, so "test" allows "test.ping" too.
		text := found.text + "."
		return !slices.ContainsFunc(harmlessModules, func(module string) bool { return strings.HasPrefix(text, module) })
	})
}

// start is how a match can begin. Nothing is known about what follows if it is closed.
type start struct {
	text   string
	closed bool
}

// extend adds what an expression matches to the starts. It gives up on too many.
func extend(starts []start, expression *syntax.Regexp) ([]start, bool) {
	add := func(text string, closed bool) ([]start, bool) {
		extended := make([]start, 0, len(starts))
		for _, begun := range starts {
			if !begun.closed {
				begun = start{text: begun.text + text, closed: closed || len(begun.text)+len(text) >= enoughText}
			}
			if !slices.Contains(extended, begun) {
				extended = append(extended, begun)
			}
		}
		return extended, true
	}
	switch expression.Op {
	case syntax.OpEmptyMatch, syntax.OpBeginText, syntax.OpBeginLine:
		return starts, true
	case syntax.OpLiteral:
		if expression.Flags&syntax.FoldCase != 0 {
			return add("?", true)
		}
		return add(string(expression.Rune), false)
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return add(".", false)
	case syntax.OpStar, syntax.OpPlus:
		// The usual end of a rule, as in "test.*".
		if any := expression.Sub[0].Op; any == syntax.OpAnyChar || any == syntax.OpAnyCharNotNL {
			return add(".", true)
		}
	case syntax.OpCapture:
		return extend(starts, expression.Sub[0])
	case syntax.OpConcat:
		for _, part := range expression.Sub {
			extended, ok := extend(starts, part)
			if !ok {
				return nil, false
			}
			starts = extended
		}
		return starts, true
	case syntax.OpAlternate:
		var extended []start
		for _, choice := range expression.Sub {
			found, ok := extend(starts, choice)
			if extended = append(extended, found...); !ok || len(extended) > maxStarts {
				return nil, false
			}
		}
		return extended, true
	}
	// Anything can follow here, such as a class of characters.
	return add("?", true)
}
