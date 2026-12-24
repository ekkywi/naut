package naut

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

const (
	// ProblemMediaType is the RFC 9457 media type for problem details.
	ProblemMediaType = "application/problem+json"

	problemTypeBlank      = "about:blank"
	defaultInternalDetail = "An unexpected error occurred."
)

// FieldError describes one input field that failed validation.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Rule    string `json:"rule,omitempty"`
}

// Problem is an RFC 9457 Problem Details object.
// It implements error so handlers can return it directly.
type Problem struct {
	Type     string       `json:"type"`
	Title    string       `json:"title"`
	Status   int          `json:"status"`
	Detail   string       `json:"detail,omitempty"`
	Instance string       `json:"instance,omitempty"`
	Errors   []FieldError `json:"errors,omitempty"`

	cause error
}

// Error implements the error interface.
func (p *Problem) Error() string {
	if p == nil {
		return "naut: nil problem"
	}
	if p.Title != "" && p.Detail != "" {
		return p.Title + ": " + p.Detail
	}
	if p.Title != "" {
		return p.Title
	}
	if p.Detail != "" {
		return p.Detail
	}
	return fmt.Sprintf("naut: problem status %d", p.Status)
}

// Unwrap exposes the underlying cause for logging and errors.Is/As.
func (p *Problem) Unwrap() error {
	if p == nil {
		return nil
	}
	return p.cause
}

// sanitizeStatus ensures a status code is valid.
func sanitizeStatus(status int) int {
	if status < 100 || status > 599 {
		return http.StatusInternalServerError
	}
	return status
}

// problemTitle returns a title for a status code and title.
func problemTitle(status int, title string) string {
	if title != "" {
		return title
	}
	if text := http.StatusText(status); text != "" {
		return text
	}
	return fmt.Sprintf("HTTP %d", status)
}

// normalize returns a copy with RFC 9457 defaults filled in.
func (p *Problem) normalize() Problem {
	cp := *p
	if cp.Type == "" {
		cp.Type = problemTypeBlank
	}
	cp.Status = sanitizeStatus(cp.Status)
	cp.Title = problemTitle(cp.Status, cp.Title)
	return cp
}

// NewProblem builds a Problem with type "about:blank".
func NewProblem(status int, title, detail string) *Problem {
	status = sanitizeStatus(status)
	title = problemTitle(status, title)
	return &Problem{
		Type:   problemTypeBlank,
		Title:  title,
		Status: status,
		Detail: detail,
	}
}

// WrapProblem attaches an internal cause without exposing it in JSON.
func WrapProblem(status int, title, detail string, cause error) *Problem {
	p := NewProblem(status, title, detail)
	p.cause = cause
	return p
}

// BadRequest reports a malformed client request.
func BadRequest(detail string) *Problem {
	return NewProblem(http.StatusBadRequest, http.StatusText(http.StatusBadRequest), detail)
}

// Unauthorized reports missing or invalid authentication.
func Unauthorized(detail string) *Problem {
	return NewProblem(http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized), detail)
}

// Forbidden reports an authenticated caller who may not perform the action.
func Forbidden(detail string) *Problem {
	return NewProblem(http.StatusForbidden, http.StatusText(http.StatusForbidden), detail)
}

// NotFound reports a missing resource or unmatched route.
func NotFound(detail string) *Problem {
	return NewProblem(http.StatusNotFound, http.StatusText(http.StatusNotFound), detail)
}

// MethodNotAllowed reports a known path with an unsupported method.
func MethodNotAllowed(detail string) *Problem {
	return NewProblem(http.StatusMethodNotAllowed, http.StatusText(http.StatusMethodNotAllowed), detail)
}

// ValidationFailed reports semantic input errors.
// JSON that cannot be parsed should use BadRequest, and field rule failures use 422.
func ValidationFailed(detail string, fieldErrors []FieldError) *Problem {
	p := NewProblem(http.StatusUnprocessableEntity, http.StatusText(http.StatusUnprocessableEntity), detail)
	p.Errors = fieldErrors
	return p
}

// Internal reports an unexpected server failure.
// The client always sees a generic detail, cause stays available for logging.
func Internal(cause error) *Problem {
	return WrapProblem(
		http.StatusInternalServerError,
		http.StatusText(http.StatusInternalServerError),
		defaultInternalDetail,
		cause,
	)
}

// AsProblem maps any error to an RFC 9457 Problem.
// Unknown errors become a generic 500 that still wraps the original cause.
func AsProblem(err error) *Problem {
	if err == nil {
		return nil
	}

	var p *Problem
	if errors.As(err, &p) {
		if p == nil {
			return Internal(err)
		}
		cp := p.normalize()
		return &cp
	}

	return Internal(err)
}

// WriteProblem serializes p as application/problem+json.
func WriteProblem(w http.ResponseWriter, p *Problem) error {
	if p == nil {
		p = Internal(nil)
	}

	cp := p.normalize()
	w.Header().Set("Content-Type", ProblemMediaType)
	w.WriteHeader(cp.Status)
	return json.NewEncoder(w).Encode(cp)
}
