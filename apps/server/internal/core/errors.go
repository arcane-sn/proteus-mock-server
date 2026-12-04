package core

import "errors"

var (
	// ErrInvalidRegex is returned when a rule contains a regex that does not
	// compile. Wrap with %w so callers can use errors.Is.
	ErrInvalidRegex = errors.New("invalid regex")

	// ErrInvalidJSONBody is returned when a json_path_equals body condition is
	// evaluated against a body that is not valid JSON. Wrap with %w so callers
	// can use errors.Is.
	ErrInvalidJSONBody = errors.New("invalid JSON body")
)
