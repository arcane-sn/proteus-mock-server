package core

import (
	"fmt"
	"regexp"
	"strings"
)

// evalCondition evaluates a single query or header condition against the
// values found for its key. present reports whether the key exists at all.
//
// Multiple values: for equals, contains and regex the condition passes if ANY
// value matches. A missing key (no values) never passes those ops. exists only
// looks at present. Regex is unanchored (regexp.MatchString semantics).
//
// An uncompilable regex returns an error wrapping ErrInvalidRegex, even when no
// value is present, so a broken rule is never a silent no-match.
func evalCondition(cond Condition, values []string, present bool) (bool, error) {
	switch cond.Op {
	case OpExists:
		return present, nil
	case OpEquals:
		for _, v := range values {
			if v == cond.Value {
				return true, nil
			}
		}
		return false, nil
	case OpContains:
		for _, v := range values {
			if strings.Contains(v, cond.Value) {
				return true, nil
			}
		}
		return false, nil
	case OpRegex:
		re, err := regexp.Compile(cond.Value)
		if err != nil {
			return false, fmt.Errorf("%w: condition %q pattern %q: %v", ErrInvalidRegex, cond.Name, cond.Value, err)
		}
		for _, v := range values {
			if re.MatchString(v) {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, fmt.Errorf("unknown condition op %q for %q", cond.Op, cond.Name)
	}
}

// evalQueryConditions ANDs all conditions against the request query. Keys are
// matched case-sensitively. Any false result drops the rule.
func evalQueryConditions(conds []Condition, query map[string][]string) (bool, error) {
	for _, c := range conds {
		values, present := query[c.Name]
		ok, err := evalCondition(c, values, present)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// evalHeaderConditions ANDs all conditions against the request headers. Header
// names are matched case-insensitively. Any false result drops the rule.
func evalHeaderConditions(conds []Condition, req Request) (bool, error) {
	for _, c := range conds {
		values, present := req.Header(c.Name)
		ok, err := evalCondition(c, values, present)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}
