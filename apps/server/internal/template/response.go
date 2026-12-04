package template

import "fmt"

// ResponseTemplate is the part of a mock response that holds placeholders: the
// body and the header values. Header names are never templated.
type ResponseTemplate struct {
	Body    string
	Headers map[string]string
}

// RenderedResponse is a ResponseTemplate with every placeholder resolved.
type RenderedResponse struct {
	Body    string
	Headers map[string]string
}

// RenderResponse resolves the body and every header value of tmpl against
// data. On any error it returns no partial response; the error names the
// target (body or header) and the placeholder.
func RenderResponse(tmpl ResponseTemplate, data RequestData) (RenderedResponse, error) {
	return NewEngine().RenderResponse(tmpl, data)
}

// RenderResponse is like the package-level RenderResponse but uses the
// engine's clock and UUID source.
func (e *Engine) RenderResponse(tmpl ResponseTemplate, data RequestData) (RenderedResponse, error) {
	body, err := e.Render(tmpl.Body, data)
	if err != nil {
		return RenderedResponse{}, fmt.Errorf("response body: %w", err)
	}
	headers := make(map[string]string, len(tmpl.Headers))
	for name, value := range tmpl.Headers {
		out, err := e.Render(value, data)
		if err != nil {
			return RenderedResponse{}, fmt.Errorf("response header %q: %w", name, err)
		}
		headers[name] = out
	}
	return RenderedResponse{Body: body, Headers: headers}, nil
}
