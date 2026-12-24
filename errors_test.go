package naut

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotFoundImplementsError(t *testing.T) {
	err := NotFound("user not found")
	if err.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusNotFound)
	}
	if err.Error() != "Not Found: user not found" {
		t.Fatalf("Error() = %q", err.Error())
	}
}

func TestInternalHidesCauseFromJSON(t *testing.T) {
	cause := errors.New("pq: password authentication failed")
	p := Internal(cause)

	if !errors.Is(p, cause) {
		t.Fatal("Internal should wrap the original cause")
	}
	if p.Detail != defaultInternalDetail {
		t.Fatalf("detail = %q, want generic message", p.Detail)
	}

	rec := httptest.NewRecorder()
	if err := WriteProblem(rec, p); err != nil {
		t.Fatalf("WriteProblem: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != ProblemMediaType {
		t.Fatalf("Content-Type = %q, want %q", ct, ProblemMediaType)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("response leaked cause: %s", rec.Body.String())
	}
}

func TestAsProblemWrapsUnknownError(t *testing.T) {
	p := AsProblem(io.EOF)
	if p.Status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", p.Status)
	}
	if !errors.Is(p, io.EOF) {
		t.Fatal("AsProblem should keep io.EOF as the cause")
	}
	if p.Detail != defaultInternalDetail {
		t.Fatalf("detail = %q, want generic message", p.Detail)
	}
}

func TestAsProblemKeepsProblem(t *testing.T) {
	orig := NotFound("missing")
	got := AsProblem(orig)
	if got.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", got.Status)
	}
	if got.Detail != "missing" {
		t.Fatalf("detail = %q", got.Detail)
	}
}

func TestAsProblemTypedNil(t *testing.T) {
	var p *Problem
	var err error = p

	got := AsProblem(err)
	if got == nil {
		t.Fatal("typed nil *Problem should become a 500 problem")
	}
	if got.Status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", got.Status)
	}
}

func TestWriteProblemSanitizesInvalidStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	p := &Problem{Status: 42, Detail: "broken"}

	if err := WriteProblem(rec, p); err != nil {
		t.Fatalf("WriteProblem: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestUnknownStatusGetsFallbackTitle(t *testing.T) {
	p := NewProblem(499, "", "client closed request")
	if p.Title != "HTTP 499" {
		t.Fatalf("title = %q, want %q", p.Title, "HTTP 499")
	}
}

func TestValidationFailedIncludesFieldErrors(t *testing.T) {
	p := ValidationFailed("One or more fields are invalid.", []FieldError{
		{Field: "email", Message: "must be a valid email", Rule: "email"},
	})

	rec := httptest.NewRecorder()
	if err := WriteProblem(rec, p); err != nil {
		t.Fatalf("WriteProblem: %v", err)
	}
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}

	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(body.Errors) != 1 || body.Errors[0].Field != "email" {
		t.Fatalf("errors = %#v", body.Errors)
	}
}

func TestAsProblemNil(t *testing.T) {
	if got := AsProblem(nil); got != nil {
		t.Fatalf("AsProblem(nil) = %#v, want nil", got)
	}
}

func TestWriteProblemNil(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := WriteProblem(rec, nil); err != nil {
		t.Fatalf("WriteProblem: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestAsProblemUnwrapsWrappedProblem(t *testing.T) {
	err := fmt.Errorf("service: %w", NotFound("x"))
	got := AsProblem(err)
	if got.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", got.Status)
	}
	if got.Detail != "x" {
		t.Fatalf("detail = %q, want %q", got.Detail, "x")
	}
}
