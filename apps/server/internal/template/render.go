package template

import (
	"fmt"
	"strconv"
	"strings"
)

// RequestData is the request information placeholders resolve against. It is
// plain Go and deliberately has no HTTP framework types.
type RequestData struct {
	// Params holds path parameters by name.
	Params map[string]string
	// Query holds query string values by name; a repeated param has several.
	Query map[string][]string
	// Headers holds request headers. Names are matched case-insensitively.
	Headers map[string][]string
	// Body is the raw request body.
	Body []byte
	// Seq is the 1-based hit number of the matched rule ({{seq}}).
	Seq int
	// State is the project state read by {{state.<key>}}.
	State map[string]string
}

// Render parses tmpl and resolves every placeholder against data.
func Render(tmpl string, data RequestData) (string, error) {
	return NewEngine().Render(tmpl, data)
}

// Render parses tmpl and resolves every placeholder against data, using the
// engine's clock and UUID source for generators.
func (e *Engine) Render(tmpl string, data RequestData) (string, error) {
	segs, err := Parse(tmpl)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	body := newBodyResolver(data.Body)
	for _, seg := range segs {
		if seg.Literal {
			sb.WriteString(seg.Text)
			continue
		}
		val, err := e.resolve(seg, data, body)
		if err != nil {
			return "", err
		}
		sb.WriteString(val)
	}
	return sb.String(), nil
}

// resolve returns the value of a placeholder segment. A missing key gives an
// empty string and no error.
func (e *Engine) resolve(seg Segment, data RequestData, body *bodyResolver) (string, error) {
	if val, ok := e.generate(seg); ok {
		return val, nil
	}
	switch seg.Kind {
	case KindSeq:
		return strconv.Itoa(data.Seq), nil
	case KindState:
		return data.State[seg.Key], nil
	case KindBody:
		return body.resolve(seg)
	case KindParam:
		return data.Params[seg.Key], nil
	case KindQuery:
		if vals := data.Query[seg.Key]; len(vals) > 0 {
			return vals[0], nil
		}
		return "", nil
	case KindHeader:
		for name, vals := range data.Headers {
			if strings.EqualFold(name, seg.Key) && len(vals) > 0 {
				return vals[0], nil
			}
		}
		return "", nil
	}
	return "", fmt.Errorf("template: placeholder not supported yet: %q", seg.Raw)
}
