package naut

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestContext(method, target, body string) (*Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	return NewContext(rec, req), rec
}

func TestQueryAndHeader(t *testing.T) {
	ctx, _ := newTestContext(http.MethodGet, "/users?page=2&limit=10", "")
	ctx.Request().Header.Set("X-Request-ID", "abc")

	if got := ctx.Query("page"); got != "2" {
		t.Fatalf("page = %q, want 2", got)
	}
	if got := ctx.Query("limit"); got != "10" {
		t.Fatalf("limit = %q, want 10", got)
	}
	if got := ctx.Header("X-Request-ID"); got != "abc" {
		t.Fatalf("header = %q, want abc", got)
	}
}

func TestBindJSONSuccess(t *testing.T) {
	ctx, _ := newTestContext(http.MethodPost, "/users", `{"name":"Naut"}`)

	var dst struct {
		Name string `json:"name"`
	}
	if err := ctx.BindJSON(&dst); err != nil {
		t.Fatalf("BindJSON: %v", err)
	}
	if dst.Name != "Naut" {
		t.Fatalf("name = %q, want Naut", dst.Name)
	}
}

func TestBindJSONEmptyBody(t *testing.T) {
	ctx, _ := newTestContext(http.MethodPost, "/users", "")

	var dst map[string]any
	err := ctx.BindJSON(&dst)
	p := AsProblem(err)
	if p.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", p.Status)
	}
}

func TestBindJSONInvalidJSON(t *testing.T) {
	ctx, _ := newTestContext(http.MethodPost, "/users", `{"name":`)

	var dst map[string]any
	err := ctx.BindJSON(&dst)
	p := AsProblem(err)
	if p.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", p.Status)
	}
}

func TestBindJSONRejectsTrailingValue(t *testing.T) {
	ctx, _ := newTestContext(http.MethodPost, "/users", `{"a":1}{"b":2}`)

	var dst map[string]any
	err := ctx.BindJSON(&dst)
	p := AsProblem(err)
	if p.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", p.Status)
	}
}

func TestBindJSONNilBody(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/users", nil)
	req.Body = nil
	ctx := NewContext(rec, req)

	var dst map[string]any
	err := ctx.BindJSON(&dst)
	p := AsProblem(err)
	if p.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", p.Status)
	}
}

func TestJSONWritesBody(t *testing.T) {
	ctx, rec := newTestContext(http.MethodGet, "/health", "")

	if err := ctx.JSON(http.StatusOK, map[string]string{"status": "ok"}); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("body = %#v", body)
	}
}

func TestJSONMarshalFailureDoesNotWriteHeader(t *testing.T) {
	ctx, rec := newTestContext(http.MethodGet, "/broken", "")

	err := ctx.JSON(http.StatusOK, math.NaN())
	if err == nil {
		t.Fatal("expected marshal error")
	}
	if ctx.Status() != 0 {
		t.Fatalf("status = %d, want 0", ctx.Status())
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", rec.Body.String())
	}

	p := AsProblem(err)
	if p.Status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", p.Status)
	}
}

func TestErrorWritesProblemDetails(t *testing.T) {
	ctx, rec := newTestContext(http.MethodGet, "/users/42", "")

	if err := ctx.Error(NotFound("user not found")); err != nil {
		t.Fatalf("Error: %v", err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != ProblemMediaType {
		t.Fatalf("Content-Type = %q, want %q", ct, ProblemMediaType)
	}

	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body.Instance != "/users/42" {
		t.Fatalf("instance = %q, want /users/42", body.Instance)
	}
}

func TestDoubleWriteReturnsErrResponseWritten(t *testing.T) {
	ctx, _ := newTestContext(http.MethodGet, "/users", "")

	if err := ctx.JSON(http.StatusOK, map[string]string{"ok": "true"}); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	err := ctx.Error(NotFound("too late"))
	if !errors.Is(err, ErrResponseWritten) {
		t.Fatalf("err = %v, want ErrResponseWritten", err)
	}
}

func TestBindJSONTooLarge(t *testing.T) {
	body := `{"x":"` + strings.Repeat("a", defaultMaxBodyBytes) + `"}`
	ctx, _ := newTestContext(http.MethodPost, "/users", body)

	var dst map[string]any
	err := ctx.BindJSON(&dst)
	p := AsProblem(err)
	if p.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", p.Status)
	}
}

func TestNoContentWritesEmptyBody(t *testing.T) {
	ctx, rec := newTestContext(http.MethodDelete, "/users/42", "")

	if err := ctx.NoContent(http.StatusNoContent); err != nil {
		t.Fatalf("NoContent: %v", err)
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", rec.Body.String())
	}
	if ctx.Status() != http.StatusNoContent {
		t.Fatalf("Context.Status() = %d, want 204", ctx.Status())
	}
}

func TestSetRequestContextNilDoesNotPanic(t *testing.T) {
	ctx, _ := newTestContext(http.MethodGet, "/users", "")

	//nolint:staticcheck // SA1012: this test verifies the nil guard.
	ctx.SetRequestContext(nil)

	if ctx.Context() == nil {
		t.Fatal("request context should stay non-nil")
	}
}
