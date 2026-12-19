package jsonPathFilter

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm/clause"
)

// BuildJSONPathWhere builds one condition that requires every filter to match.
//
// Each filter has the form "path:value::type" or "path:value::type::operator". The type is int,
// float, bool, array, null or string, and the operator is eq (the default), not, like or not_like.
//
// Paths and values come from the request, so they are only ever passed as bound parameters. The
// column is written into the SQL as it is and must never come from the request.
func BuildJSONPathWhere(jsonPathFilters []string, column string) (clause.Expr, error) {
	if len(jsonPathFilters) == 0 {
		return clause.Expr{}, fmt.Errorf("no filters provided")
	}

	var expressions []string
	var vars []any

	for _, filter := range jsonPathFilters {
		keyPart, value, typ, operator, err := parseFilterParts(filter)
		if err != nil {
			return clause.Expr{}, err
		}

		keys, err := splitPath(keyPart)
		if err != nil {
			return clause.Expr{}, err
		}

		parsedValue, err := parseTypedValue(value, typ)
		if err != nil {
			return clause.Expr{}, err
		}

		expr, err := buildExpression(column, keys, value, parsedValue, operator)
		if err != nil {
			return clause.Expr{}, err
		}

		expressions = append(expressions, expr.SQL)
		vars = append(vars, expr.Vars...)
	}

	return clause.Expr{SQL: strings.Join(expressions, " AND "), Vars: vars}, nil
}

func parseFilterParts(filter string) (keyPart string, value string, typ string, operator string, err error) {
	parts := strings.Split(filter, "::")
	if len(parts) < 2 {
		return "", "", "", "", fmt.Errorf("invalid filter format")
	}

	pathAndValue := parts[0]
	lastColonIndex := strings.LastIndex(pathAndValue, ":")
	if lastColonIndex == -1 {
		return "", "", "", "", fmt.Errorf("invalid key/value format")
	}

	keyPart = pathAndValue[:lastColonIndex]
	value = strings.Trim(pathAndValue[lastColonIndex+1:], `"`)
	typ = parts[1]
	operator = "eq"
	if len(parts) > 2 && parts[2] != "" {
		operator = strings.ToLower(parts[2])
	}

	return keyPart, value, typ, operator, nil
}

func parseTypedValue(value string, typ string) (any, error) {
	var (
		parsedValue any
		parseErr    error
	)

	switch typ {
	case "int":
		parsedValue, parseErr = strconv.Atoi(value)
	case "float":
		parsedValue, parseErr = strconv.ParseFloat(value, 64)
	case "bool", "boolean":
		parsedValue, parseErr = strconv.ParseBool(value)
	case "array":
		parsedValue, parseErr = parseArray(value)
	case "null":
		parsedValue = nil
	default:
		parsedValue = value
	}

	if parseErr != nil {
		return nil, fmt.Errorf("error parsing value '%s' as %s: %v", value, typ, parseErr)
	}

	return parsedValue, nil
}

func buildExpression(column string, keys []string, rawValue string, parsedValue any, operator string) (clause.Expr, error) {
	switch operator {
	case "eq":
		return buildContainmentExpr(column, keys, parsedValue)
	case "not", "neq":
		expr, err := buildContainmentExpr(column, keys, parsedValue)
		expr.SQL = "NOT (" + expr.SQL + ")"
		return expr, err
	case "like", "not_like":
		return buildLikeExpr(column, keys, rawValue, operator == "not_like"), nil
	default:
		return clause.Expr{}, fmt.Errorf("unsupported operator: %s", operator)
	}
}

func buildContainmentExpr(column string, keys []string, value any) (clause.Expr, error) {
	for _, key := range slices.Backward(keys) {
		value = map[string]any{key: value}
	}
	filterJSON, err := json.Marshal(value)
	if err != nil {
		return clause.Expr{}, err
	}
	return clause.Expr{SQL: column + " @> ?::jsonb", Vars: []any{string(filterJSON)}}, nil
}

func buildLikeExpr(column string, keys []string, rawValue string, negate bool) clause.Expr {
	expr := textAccessor(column, keys)
	if negate {
		expr.SQL += " NOT"
	}
	expr.SQL += " LIKE ?"
	expr.Vars = append(expr.Vars, rawValue)
	return expr
}

// parseArray parses a string representation of an array into an actual array.
func parseArray(value string) ([]any, error) {
	trimmedValue := strings.Trim(value, "[]")
	if trimmedValue == "" {
		return []any{}, nil
	}

	items := strings.Split(trimmedValue, ",")
	var array []any
	for _, item := range items {
		item = strings.TrimSpace(item)
		if intValue, err := strconv.Atoi(item); err == nil {
			array = append(array, intValue)
		} else if floatValue, err := strconv.ParseFloat(item, 64); err == nil {
			array = append(array, floatValue)
		} else if boolValue, err := strconv.ParseBool(item); err == nil {
			array = append(array, boolValue)
		} else {
			array = append(array, strings.Trim(item, `"`))
		}
	}
	return array, nil
}
