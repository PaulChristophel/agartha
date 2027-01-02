package saltaccess

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"gorm.io/gorm"
)

// target is a minion matcher of a Salt permission. It can be evaluated here and in the database.
type target interface {
	match(id string) bool
	// sql returns a condition on the given column, which must be a trusted name.
	sql(column string) (string, []any)
}

type (
	// names matches exact minion IDs.
	names []string
	// pattern holds an expression that Go and PostgreSQL read the same way.
	pattern struct{ expression *regexp.Regexp }
	not     struct{ operand target }
	anyOf   []target
	allOf   []target
)

func (n names) match(id string) bool { return slices.Contains(n, id) }

func (n names) sql(column string) (string, []any) {
	return column + " IN ?", []any{[]string(n)}
}

func (p pattern) match(id string) bool { return p.expression.MatchString(id) }

func (p pattern) sql(column string) (string, []any) {
	return column + " ~ ?", []any{p.expression.String()}
}

func (n not) match(id string) bool { return !n.operand.match(id) }

func (n not) sql(column string) (string, []any) {
	sql, args := n.operand.sql(column)
	return "NOT (" + sql + ")", args
}

func (t anyOf) match(id string) bool {
	return slices.ContainsFunc(t, func(operand target) bool { return operand.match(id) })
}

func (t anyOf) sql(column string) (string, []any) {
	// No operands match nothing.
	return join(t, column, " OR ", "FALSE")
}

func (t allOf) match(id string) bool {
	return !slices.ContainsFunc(t, func(operand target) bool { return !operand.match(id) })
}

func (t allOf) sql(column string) (string, []any) {
	return join(t, column, " AND ", "TRUE")
}

func join(operands []target, column, operator, empty string) (string, []any) {
	if len(operands) == 0 {
		return empty, nil
	}
	parts := make([]string, len(operands))
	var args []any
	for i, operand := range operands {
		sql, operandArgs := operand.sql(column)
		parts[i] = sql
		args = append(args, operandArgs...)
	}
	return "(" + strings.Join(parts, operator) + ")", args
}

// parseTarget reads a target the way Salt does for permissions, which is as a compound matcher.
// It fails for everything that it can't translate exactly, so that nobody sees too much.
func parseTarget(expression string) (target, error) {
	p := parser{words: strings.Fields(expression), read: parseMatcher}
	return p.all()
}

func (p *parser) all() (target, error) {
	result, err := p.or()
	if err != nil {
		return nil, err
	}
	if len(p.words) > 0 {
		return nil, fmt.Errorf("unexpected %q", p.words[0])
	}
	return result, nil
}

// Targeted limits a query to the minions that a command with the target reaches, as far as Agartha's
// data tells. It fails for targets that only Salt itself can resolve.
func Targeted(expression, kind, column, grains string) (func(*gorm.DB) *gorm.DB, error) {
	var (
		result target
		err    error
	)
	switch kind {
	case "glob", "":
		result, err = parseGlob(expression)
	case "pcre":
		result, err = parseExpression(expression)
	case "list":
		result, err = parseMatcher("L@" + strings.Join(strings.Fields(expression), ""))
	case "compound":
		result, err = parseTarget(expression)
	case "grain":
		return grainTarget(expression, grains)
	default:
		return nil, fmt.Errorf("the target type %q is not supported", kind)
	}
	if err != nil {
		return nil, err
	}
	return limit(false, anyOf{result}, "split_part("+column+", ':', 1)"), nil
}

// grainTarget reads os:Debian* or a:b:value. Any colon can separate the name from the value, and a
// list matches with any of its values, as for Salt.
func grainTarget(expression, column string) (func(*gorm.DB) *gorm.DB, error) {
	parts := strings.Split(expression, ":")
	if len(parts) < 2 || parts[0] == "" {
		return nil, errors.New("a grain and its value are missing")
	}
	var conditions []string
	var args []any
	for i := 1; i < len(parts); i++ {
		value, err := parseGlob(strings.ToLower(strings.Join(parts[i:], ":")))
		if err != nil {
			return nil, err
		}
		sql, valueArgs := value.sql("lower(item)")
		path := column + strings.Repeat(" -> ?", i)
		conditions = append(conditions, "EXISTS (SELECT 1 FROM (SELECT "+path+" AS found) AS grain, "+
			"jsonb_array_elements_text(CASE jsonb_typeof(found) WHEN 'array' THEN found "+
			"WHEN 'object' THEN (SELECT COALESCE(jsonb_agg(name), '[]'::jsonb) FROM jsonb_object_keys(found) AS name) "+
			"ELSE jsonb_build_array(found) END) AS item WHERE "+sql+")")
		for _, name := range parts[:i] {
			args = append(args, name)
		}
		args = append(args, valueArgs...)
	}
	return func(query *gorm.DB) *gorm.DB {
		return query.Where("("+strings.Join(conditions, " OR ")+")", args...)
	}, nil
}

type parser struct {
	words []string
	// read translates a single matcher.
	read func(word string) (target, error)
}

func (p *parser) peek() string {
	if len(p.words) == 0 {
		return ""
	}
	return p.words[0]
}

func (p *parser) next() string {
	word := p.peek()
	if word != "" {
		p.words = p.words[1:]
	}
	return word
}

func (p *parser) or() (target, error) {
	var operands anyOf
	for {
		operand, err := p.and()
		if err != nil {
			return nil, err
		}
		operands = append(operands, operand)
		if p.peek() != "or" {
			break
		}
		p.next()
	}
	if len(operands) == 1 {
		return operands[0], nil
	}
	return operands, nil
}

func (p *parser) and() (target, error) {
	var operands allOf
	for {
		operand, err := p.operand()
		if err != nil {
			return nil, err
		}
		operands = append(operands, operand)
		// "a not b" means "a and not b" to Salt.
		if p.peek() == "and" {
			p.next()
		} else if p.peek() != "not" {
			break
		}
	}
	if len(operands) == 1 {
		return operands[0], nil
	}
	return operands, nil
}

func (p *parser) operand() (target, error) {
	if p.peek() != "not" {
		return p.atom()
	}
	p.next()
	operand, err := p.atom()
	if err != nil {
		return nil, err
	}
	return not{operand}, nil
}

func (p *parser) atom() (target, error) {
	switch word := p.next(); word {
	case "", "and", "or", "not", ")":
		return nil, errors.New("a minion matcher is missing")
	case "(":
		result, err := p.or()
		if err != nil {
			return nil, err
		}
		if p.next() != ")" {
			return nil, errors.New("a closing parenthesis is missing")
		}
		return result, nil
	default:
		return p.read(word)
	}
}

var engine = regexp.MustCompile(`^([GPIJLNSERTM]|[GPIJ].)@(.+)$`)

func parseMatcher(word string) (target, error) {
	found := engine.FindStringSubmatch(word)
	if found == nil {
		return parseGlob(word)
	}
	switch found[1] {
	case "L":
		ids := slices.DeleteFunc(strings.Split(found[2], ","), func(id string) bool { return id == "" })
		if len(ids) == 0 {
			return nil, errors.New("the list of minions is empty")
		}
		return names(ids), nil
	case "E":
		return parseExpression(found[2])
	}
	return nil, fmt.Errorf("the matcher %s@ is not supported", found[1])
}

// Expressions may only use what Python, Go and PostgreSQL agree on.
var foreignSyntax = regexp.MustCompile(`\\[^\\dswDSW.+*?()|{}\[\]^$/-]|\(\?[^:]|\[\[|\[[.=:]`)

func parseExpression(expression string) (target, error) {
	if foreignSyntax.MatchString(expression) {
		return nil, fmt.Errorf("the regular expression %q is not supported", expression)
	}
	// Salt only ties the start, so "web" also matches "web1".
	return compile("^(?:" + expression + ")")
}

func parseGlob(glob string) (target, error) {
	if !strings.ContainsAny(glob, "*?[") {
		return names{glob}, nil
	}
	var expression strings.Builder
	expression.WriteString("^")
	for i := 0; i < len(glob); i++ {
		switch char := glob[i]; char {
		case '*':
			expression.WriteString(".*")
		case '?':
			expression.WriteString(".")
		case '[':
			class, length, err := parseClass(glob[i:])
			if err != nil {
				return nil, err
			}
			expression.WriteString(class)
			i += length - 1
		default:
			expression.WriteString(regexp.QuoteMeta(string(rune(char))))
		}
	}
	expression.WriteString("$")
	return compile(expression.String())
}

var globClass = regexp.MustCompile(`^\[(!?)([A-Za-z0-9_.-]+)\]`)

func parseClass(glob string) (string, int, error) {
	found := globClass.FindStringSubmatch(glob)
	if found == nil {
		return "", 0, fmt.Errorf("the character class in %q is not supported", glob)
	}
	class := "[" + found[2] + "]"
	if found[1] != "" {
		class = "[^" + found[2] + "]"
	}
	return class, len(found[0]), nil
}

func compile(expression string) (target, error) {
	compiled, err := regexp.Compile(expression)
	if err != nil {
		return nil, err
	}
	return pattern{compiled}, nil
}
