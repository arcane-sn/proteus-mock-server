package core

import (
	"sort"
	"strings"
)

// candidate is a rule that passed method, path, query and header checks.
type candidate struct {
	rule   *Rule
	params map[string]string
	spec   int
}

// Match selects the rule that answers req. A rule is a candidate when method,
// path pattern, query conditions and header conditions all match (AND); body
// conditions are not used for selection. Candidates are ordered by priority
// desc, then specificity desc, then CreatedAt asc, then ID asc, and the winner's
// body conditions are validated.
//
// It returns NoMatch when there are no candidates (including an empty rule
// set), ValidationFailed (with Failure) when the winner's body fails
// validation, and Matched otherwise. An invalid regex or invalid JSON body is
// returned as an error.
func Match(rules []Rule, req Request) (MatchResult, error) {
	var cands []candidate
	for i := range rules {
		r := &rules[i]
		if !strings.EqualFold(r.Method, req.Method) {
			continue
		}
		params, ok := matchPath(r.PathPattern, req.Path)
		if !ok {
			continue
		}
		ok, err := evalQueryConditions(r.QueryConditions, req.Query)
		if err != nil {
			return MatchResult{}, err
		}
		if !ok {
			continue
		}
		ok, err = evalHeaderConditions(r.HeaderConditions, req)
		if err != nil {
			return MatchResult{}, err
		}
		if !ok {
			continue
		}
		cands = append(cands, candidate{rule: r, params: params, spec: specificity(r.PathPattern)})
	}
	if len(cands) == 0 {
		return MatchResult{Status: NoMatch}, nil
	}

	// Tie-break order (to be confirmed with the business): priority desc, then
	// more specific pattern (more literal segments), then older rule
	// (CreatedAt asc), then ID asc as a final deterministic fallback.
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.rule.Priority != b.rule.Priority {
			return a.rule.Priority > b.rule.Priority
		}
		if a.spec != b.spec {
			return a.spec > b.spec
		}
		if !a.rule.CreatedAt.Equal(b.rule.CreatedAt) {
			return a.rule.CreatedAt.Before(b.rule.CreatedAt)
		}
		return a.rule.ID < b.rule.ID
	})

	winner := cands[0]
	ok, failure, err := validateBody(winner.rule.BodyConditions, req.Body)
	if err != nil {
		return MatchResult{}, err
	}
	res := MatchResult{Rule: winner.rule, PathParams: winner.params}
	if !ok {
		res.Status = ValidationFailed
		res.Failure = failure
		return res, nil
	}
	res.Status = Matched
	return res, nil
}
