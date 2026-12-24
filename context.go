package naut

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

const defaultMaxBodyBytes = 1 << 20 // 1MB

// ErrResponseWritten is returned when a handler tries to write the response twice.
var ErrResponseWritten = errors.New("naut: response already written")

// Context carries one HTTP request and its response writer.
type Context struct {
	w           http.ResponseWriter
	r           *http.Request
	query       url.Values
	wroteHeader bool
	status      int
}

// NewContext builds a Context for one request.
func NewContext(w http.ResponseWriter, r *http.Request) *Context {
	return &Context{w: w, r: r}
}

// Context returns the request-scoped context.Context.
// Pass this value to business and battery layers, not *Context itself.
func (c *Context) Context() context.Context {
	return c.r.Context()
}

// Request returns the underlying HTTP request.
func (c *Context) Request() *http.Request {
	return c.r
}

// Writer returns the underlying response writer.
func (c *Context) Writer() http.ResponseWriter {
	return c.w
}

// SetRequestContext replaces the request context.
// Middleware uses this to attach deadlines or request-scoped values.
func (c *Context) SetRequestContext(ctx context.Context) {
	if ctx == nil {
		return
	}
	c.r = c.r.WithContext(ctx)
}

// Param returns a path parameter captured by the Go 1.22+ ServeMux.
func (c *Context) Param(name string) string {
	return c.r.PathValue(name)
}

// Query returns a query-string value.
func (c *Context) Query(name string) string {
	if c.query == nil {
		c.query = c.r.URL.Query()
	}
	return c.query.Get(name)
}

// Header returns a request header value.
func (c *Context) Header(name string) string {
	return c.r.Header.Get(name)
}

// SetHeader sets a response header.
func (c *Context) SetHeader(name, value string) {
	c.w.Header().Set(name, value)
}

// Status returns the status code already written, or 0 if none.
func (c *Context) Status() int {
	return c.status
}

// BindJSON decodes a single JSON value from the request body into dst.
func (c *Context) BindJSON(dst any) error {
	if dst == nil {
		return Internal(errors.New("naut: BindJSON destination is nil"))
	}
	if c.r.Body == nil {
		return BadRequest("Request body is empty.")
	}

	body := http.MaxBytesReader(c.w, c.r.Body, defaultMaxBodyBytes)
	dec := json.NewDecoder(body)

	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewProblem(http.StatusRequestEntityTooLarge, "", "Request body is too large.")
		}
		if errors.Is(err, io.EOF) {
			return BadRequest("Request body is empty.")
		}
		return WrapProblem(http.StatusBadRequest, "", "Request body must be valid JSON.", err)
	}

	err := dec.Decode(&struct{}{})
	if errors.Is(err, io.EOF) {
		return nil
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return NewProblem(http.StatusRequestEntityTooLarge, "", "Request body is too large.")
	}
	return BadRequest("Request body must contain a single JSON value.")
}

// JSON writes v as application/json with the given status code.
func (c *Context) JSON(status int, v any) error {
	if c.wroteHeader {
		return ErrResponseWritten
	}

	data, err := json.Marshal(v)
	if err != nil {
		return Internal(err)
	}

	status = sanitizeStatus(status)
	c.w.Header().Set("Content-Type", "application/json")
	c.w.WriteHeader(status)
	c.wroteHeader = true
	c.status = status

	_, err = c.w.Write(data)
	return err
}

// NoContent writes a status code with an empty body.
func (c *Context) NoContent(status int) error {
	if c.wroteHeader {
		return ErrResponseWritten
	}

	status = sanitizeStatus(status)
	c.w.WriteHeader(status)
	c.wroteHeader = true
	c.status = status
	return nil
}

// Error writes err as an RFC 9457 Problem Details response.
func (c *Context) Error(err error) error {
	if err == nil {
		return nil
	}
	if c.wroteHeader {
		return ErrResponseWritten
	}

	p := AsProblem(err)
	if p.Instance == "" {
		p.Instance = c.r.URL.Path
	}

	c.wroteHeader = true
	c.status = p.Status
	return WriteProblem(c.w, p)
}
