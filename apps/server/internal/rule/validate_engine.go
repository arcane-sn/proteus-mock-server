package rule

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/proteus/proteus-mock-server/apps/server/internal/template"
)

const maxDelayMs = 60000

// Fault and response mode values.
const (
	FaultTimeout         = "timeout"
	FaultConnectionReset = "connection_reset"
	FaultEmptyResponse   = "empty_response"

	ModeSingle   = "single"
	ModeSequence = "sequence"
	ModeCycle    = "cycle"
	ModeDataset  = "dataset"
)

var stateKey = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func validateConditions(kind string, conds []Condition) error {
	for i, c := range conds {
		if strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("%s_conditions[%d]: name is required", kind, i)
		}
		switch c.Op {
		case "equals", "contains", "exists":
		case "regex":
			if _, err := regexp.Compile(c.Value); err != nil {
				return fmt.Errorf("%s_conditions[%d]: invalid regex: %v", kind, i, err)
			}
		default:
			return fmt.Errorf("%s_conditions[%d]: op must be equals, contains, exists or regex", kind, i)
		}
	}
	return nil
}

func validateParseable(what, tmpl string) error {
	if _, err := template.Parse(tmpl); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// validateEngine checks the rule-engine fields of r and fills defaults.
func validateEngine(r *Rule) error {
	if err := validateConditions("query", r.QueryConditions); err != nil {
		return err
	}
	if err := validateConditions("header", r.HeaderConditions); err != nil {
		return err
	}
	for i, c := range r.BodyConditions {
		switch c.Op {
		case "contains":
		case "json_path_equals":
			if strings.TrimSpace(c.Path) == "" {
				return fmt.Errorf("body_conditions[%d]: path is required for json_path_equals", i)
			}
		case "regex":
			if _, err := regexp.Compile(c.Value); err != nil {
				return fmt.Errorf("body_conditions[%d]: invalid regex: %v", i, err)
			}
		default:
			return fmt.Errorf("body_conditions[%d]: op must be contains, json_path_equals or regex", i)
		}
	}
	if r.DelayMs < 0 || r.DelayMs > maxDelayMs {
		return fmt.Errorf("delay_ms must be between 0 and %d", maxDelayMs)
	}
	switch r.Fault {
	case "", FaultTimeout, FaultConnectionReset, FaultEmptyResponse:
	default:
		return errors.New("fault must be empty, timeout, connection_reset or empty_response")
	}
	switch r.ResponseMode {
	case "":
		r.ResponseMode = ModeSingle
	case ModeSingle:
	case ModeSequence, ModeCycle:
		if len(r.Responses) == 0 {
			return errors.New("responses must have at least one step when response_mode is sequence or cycle")
		}
	case ModeDataset:
	default:
		return errors.New("response_mode must be single, sequence, cycle or dataset")
	}
	if err := validateDataset(r); err != nil {
		return err
	}
	for i, s := range r.Responses {
		if s.Status < 100 || s.Status > 599 {
			return fmt.Errorf("responses[%d]: status must be between 100 and 599", i)
		}
		if s.DelayMs < 0 || s.DelayMs > maxDelayMs {
			return fmt.Errorf("responses[%d]: delay_ms must be between 0 and %d", i, maxDelayMs)
		}
		if err := validateParseable(fmt.Sprintf("responses[%d].body", i), s.Body); err != nil {
			return err
		}
		for name, v := range s.Headers {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("responses[%d]: header names must not be empty", i)
			}
			if err := validateParseable(fmt.Sprintf("responses[%d] header %q", i, name), v); err != nil {
				return err
			}
		}
	}
	for k, v := range r.StateSet {
		if !stateKey.MatchString(k) {
			return fmt.Errorf("state_set key %q must use letters, digits, _, - or .", k)
		}
		if err := validateParseable(fmt.Sprintf("state_set %q", k), v); err != nil {
			return err
		}
	}
	return nil
}
