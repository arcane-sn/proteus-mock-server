package template

import "fmt"

// ParseError describes a placeholder that could not be parsed. Placeholder
// holds the offending placeholder text (as written, e.g. "{{ foo }}") and
// Reason says what is wrong with it.
type ParseError struct {
	Placeholder string
	Reason      string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("template: %s: %q", e.Reason, e.Placeholder)
}
