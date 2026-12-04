// Package core holds the protocol-agnostic rule matching types. It must not
// import net/http or any other protocol package.
package core

import (
	"strings"
	"time"
)

// Request is a protocol-agnostic view of an incoming request, built by the
// protocol adapter.
type Request struct {
	Method  string
	Path    string
	Query   map[string][]string
	Headers map[string][]string
	Body    []byte
}

// Header returns the values of the named header, looked up case-insensitively.
func (r Request) Header(name string) ([]string, bool) {
	for k, v := range r.Headers {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return nil, false
}

// Op is the operator of a query or header Condition.
type Op string

const (
	OpEquals   Op = "equals"
	OpContains Op = "contains"
	OpExists   Op = "exists"
	OpRegex    Op = "regex"
)

// BodyOp is the operator of a BodyCondition.
type BodyOp string

const (
	BodyOpContains         BodyOp = "contains"
	BodyOpJSONPathEquals   BodyOp = "json_path_equals"
	BodyOpRegex            BodyOp = "regex"
)

// Condition is a query or header condition. Name is the query parameter or
// header name; Value is ignored for OpExists.
type Condition struct {
	Name  string
	Op    Op
	Value string
}

// BodyCondition validates the request body of a matched rule. Path is only
// used by BodyOpJSONPathEquals.
type BodyCondition struct {
	Op    BodyOp
	Path  string
	Value string
}

// Rule is a mock rule. PathPattern matches segment by segment; ":param"
// matches one segment and is extracted into MatchResult.PathParams.
type Rule struct {
	ID               string
	Method           string
	PathPattern      string
	Priority         int
	CreatedAt        time.Time
	QueryConditions  []Condition
	HeaderConditions []Condition
	BodyConditions   []BodyCondition
}

// MatchStatus is the outcome category of a match attempt.
type MatchStatus int

const (
	// NoMatch means no rule matched the request (or the rule set was empty).
	NoMatch MatchStatus = iota
	// Matched means a rule was selected and its body conditions passed.
	Matched
	// ValidationFailed means a rule was selected but the request body failed
	// its body conditions. The protocol adapter maps this to HTTP 400. It is
	// distinct from NoMatch (no rule selected) and from an error (invalid
	// regex or invalid JSON body, reported via ErrInvalidRegex /
	// ErrInvalidJSONBody).
	ValidationFailed
)

func (s MatchStatus) String() string {
	switch s {
	case NoMatch:
		return "NoMatch"
	case Matched:
		return "Matched"
	case ValidationFailed:
		return "ValidationFailed"
	default:
		return "Unknown"
	}
}

// ValidationFailure describes which body condition failed and why.
type ValidationFailure struct {
	// Index is the position of the failed condition in Rule.BodyConditions.
	Index     int
	Condition BodyCondition
	Reason    string
}

// MatchResult is the result of matching a Request against a rule set.
// Rule and PathParams are set for Matched and ValidationFailed; Failure is set
// only for ValidationFailed.
type MatchResult struct {
	Status     MatchStatus
	Rule       *Rule
	PathParams map[string]string
	Failure    *ValidationFailure
}
