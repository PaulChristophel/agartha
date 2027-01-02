package saltaccess

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// engines are the prefixes of compound matchers by target type. Resources (T@ and M@) aren't minions.
var engines = map[string]string{
	"pcre": "E", "grain": "G", "grain_pcre": "P", "pillar": "I", "pillar_pcre": "J",
	"range": "R", "nodegroup": "N", "ipcidr": "S",
}

// Target is a target that Salt can evaluate, and about which Agartha can tell whether permissions
// cover it.
type Target struct {
	expression string
	parsed     target
}

// matcher is a part of a target of which only the text is known. It never selects minions here.
type matcher string

func (matcher) match(string) bool { return false }

func (matcher) sql(string) (string, []any) { return "FALSE", nil }

// ReadTarget reads a target of one of Salt's types. It returns an error that users understand if
// Salt couldn't evaluate it.
func ReadTarget(expression, kind string) (Target, error) {
	var (
		parsed target
		err    error
	)
	switch kind {
	case "compound":
		p := parser{words: strings.Fields(expression), read: readMatcher}
		parsed, err = p.all()
		expression = strings.Join(strings.Fields(expression), " ")
	case "glob", "":
		// As a glob it only matches such an ID, unlike in the permissions.
		if engine.MatchString(expression) {
			return Target{}, fmt.Errorf("%s needs the target type compound", expression)
		}
		parsed, err = readMatcher(expression)
	case "list":
		parsed, err = readMatcher("L@" + strings.Join(strings.Fields(expression), ""))
	default:
		prefix, known := engines[kind]
		if !known {
			return Target{}, fmt.Errorf("the target type %q is not supported", kind)
		}
		// In a compound target it could have no spaces, but on its own it can.
		expression = prefix + "@" + expression
		parsed, err = readMatcher(expression)
	}
	return Target{expression: expression, parsed: parsed}, err
}

func readMatcher(word string) (target, error) {
	found := engine.FindStringSubmatch(word)
	if found == nil {
		if strings.ContainsAny(word, "*?[") {
			return matcher(word), nil
		}
		return names{word}, nil
	}
	value := found[2]
	switch found[1][0] {
	case 'L':
		return parseMatcher(word)
	case 'G', 'P', 'I', 'J':
		delimiter := ":"
		if len(found[1]) > 1 {
			delimiter = found[1][1:]
		}
		if !strings.Contains(value, delimiter) {
			return nil, fmt.Errorf("%s needs a name and a value, such as os%sDebian", word, delimiter)
		}
	case 'S':
		prefix, err := netip.ParsePrefix(value)
		if _, single := netip.ParseAddr(value); single != nil && (err != nil || prefix != prefix.Masked()) {
			return nil, fmt.Errorf("%s is not an IP address or a subnet such as 192.168.1.0/24", value)
		}
	case 'T', 'M':
		return nil, errors.New("resources can't be a target here")
	}
	return matcher(word), nil
}

// within reports whether all minions of the target surely match the permissions. Salt evaluates both,
// so a matcher that isn't a list of IDs only counts if a permission has the same one.
func (t Target) within(targets []string, covers func(id string) bool) bool {
	return t.parsed != nil && (slices.Contains(targets, t.expression) || within(t.parsed, targets, covers))
}

func within(part target, targets []string, covers func(id string) bool) bool {
	outside := func(operand target) bool { return !within(operand, targets, covers) }
	switch part := part.(type) {
	case names:
		return !slices.ContainsFunc(part, func(id string) bool { return !covers(id) })
	case matcher:
		return slices.Contains(targets, string(part))
	case anyOf:
		return !slices.ContainsFunc(part, outside)
	case allOf:
		// Each further operand only takes minions away.
		return slices.ContainsFunc(part, func(operand target) bool { return !outside(operand) })
	}
	return false
}

// SeesTarget reports whether the user can read all minions of a target.
func (s Scope) SeesTarget(t Target) bool {
	return s.AllMinions || t.within(s.Targets, s.minions.match)
}

// AppliesStatesToTarget reports whether the user can apply states to all minions of a target.
func (s Scope) AppliesStatesToTarget(t Target) bool {
	return s.AllStates || t.within(s.StateTargets, s.states.match)
}
