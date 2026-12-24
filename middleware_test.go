package naut

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	return logger, &buf
}

func TestChainOrderAndNilSkip(t *testing.T) {
	var order []string
	mark := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}

	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusNoContent)
	}), mark("first"), nil, mark("second"))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)

	got := strings.Join(order, ",")
	if got != "first,second,handler" {
		t.Fatalf("order = %q, want first,second,handler", got)
	}
}

func TestRecoverHandlesPanic(t *testing.T) {
	logger, buf := newTestLogger()
	h := Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("secret panic")
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != ProblemMediaType {
		t.Fatalf("Content-Type = %q, want %q", ct, ProblemMediaType)
	}
	if strings.Contains(rec.Body.String(), "secret panic") {
		t.Fatalf("response leaked panic: %s", rec.Body.String())
	}

	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body.Instance != "/boom" {
		t.Fatalf("instance = %q, want /boom", body.Instance)
	}

	log := buf.String()
	if !strings.Contains(log, "panic recovered") {
		t.Fatalf("log missing panic message: %s", log)
	}
	if !strings.Contains(log, "stack=") {
		t.Fatalf("log missing stack: %s", log)
	}
}

func TestRecoverHandlesNonComparablePanic(t *testing.T) {
	logger, _ := newTestLogger()
	h := Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic([]int{1, 2, 3})
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/slice", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestRecoverRepanicsAbortHandler(t *testing.T) {
	logger, _ := newTestLogger()
	h := Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	var got any
	func() {
		defer func() { got = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	gotErr, ok := got.(error)
	if !ok || !errors.Is(gotErr, http.ErrAbortHandler) {
		t.Fatalf("panic = %v, want ErrAbortHandler", got)
	}
}

func TestRecoverDoesNotOverwriteWrittenResponse(t *testing.T) {
	logger, _ := newTestLogger()
	h := Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("already sent"))
		panic("too late")
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/teapot", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusTeapot {
		t.Fatalf("status = %d, want 418", rec.Code)
	}
	if got := rec.Body.String(); got != "already sent" {
		t.Fatalf("body = %q, want %q", got, "already sent")
	}
}

func TestRecoverWrites500AfterInvalidWriteHeader(t *testing.T) {
	logger, _ := newTestLogger()
	h := Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(42)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/bad-status", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestLoggerLevelsAndDefaultStatus(t *testing.T) {
	logger, buf := newTestLogger()

	info := Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	info.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok", nil))
	if !strings.Contains(buf.String(), "level=INFO") || !strings.Contains(buf.String(), "status=200") {
		t.Fatalf("info log = %s", buf.String())
	}

	buf.Reset()
	warn := Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	warn.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/missing", nil))
	if !strings.Contains(buf.String(), "level=WARN") || !strings.Contains(buf.String(), "status=404") {
		t.Fatalf("warn log = %s", buf.String())
	}

	buf.Reset()
	errh := Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	errh.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/fail", nil))
	if !strings.Contains(buf.String(), "level=ERROR") || !strings.Contains(buf.String(), "status=500") {
		t.Fatalf("error log = %s", buf.String())
	}
}

func TestLoggerRecordsBytes(t *testing.T) {
	logger, buf := newTestLogger()
	h := Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("abcd"))
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/bytes", nil))
	if !strings.Contains(buf.String(), "bytes=4") {
		t.Fatalf("log = %s, want bytes=4", buf.String())
	}
}

type earlyHintsWriter struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (w *earlyHintsWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *earlyHintsWriter) WriteHeader(status int) {
	if status >= 100 && status <= 199 && status != http.StatusSwitchingProtocols {
		return
	}
	if w.code == 0 {
		w.code = status
	}
}

func (w *earlyHintsWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.body.Write(b)
}

func TestLoggerEarlyHintsThenOK(t *testing.T) {
	logger, buf := newTestLogger()
	h := Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusEarlyHints)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	w := &earlyHintsWriter{}
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/hints", nil))

	log := buf.String()
	if !strings.Contains(log, "status=200") {
		t.Fatalf("log = %s, want status=200", log)
	}
	if strings.Contains(log, "status=103") {
		t.Fatalf("log recorded informational status: %s", log)
	}
	if !strings.Contains(log, "bytes=2") {
		t.Fatalf("log = %s, want bytes=2", log)
	}
	if w.code != http.StatusOK {
		t.Fatalf("final status = %d, want 200", w.code)
	}
}

func TestChainLoggerThenRecoverOnPanic(t *testing.T) {
	logger, buf := newTestLogger()
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("chain panic")
	}), Logger(logger), Recover(logger))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/chain", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	log := buf.String()
	if !strings.Contains(log, "panic recovered") {
		t.Fatalf("missing recover log: %s", log)
	}
	if !strings.Contains(log, "status=500") {
		t.Fatalf("missing access log: %s", log)
	}
}

func TestResolveLoggerUsesLatestDefault(t *testing.T) {
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })

	h := Logger(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	logger, buf := newTestLogger()
	slog.SetDefault(logger)

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/default", nil))
	if !strings.Contains(buf.String(), "path=/default") {
		t.Fatalf("latest default logger was not used: %s", buf.String())
	}
}

type plainWriter struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (w *plainWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *plainWriter) WriteHeader(status int) { w.code = status }

func (w *plainWriter) Write(b []byte) (int, error) { return w.body.Write(b) }

func TestFlushErrorUnsupportedWriter(t *testing.T) {
	sw := wrapStatusWriter(&plainWriter{})
	err := http.NewResponseController(sw).Flush()
	if !errors.Is(err, http.ErrNotSupported) {
		t.Fatalf("err = %v, want ErrNotSupported", err)
	}
	if sw.wrote {
		t.Fatal("wrote should stay false")
	}
	if sw.status != 0 {
		t.Fatalf("status = %d, want 0", sw.status)
	}
}

func TestFlushErrorRecorder(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := wrapStatusWriter(rec)

	if err := http.NewResponseController(sw).Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if !sw.wrote || sw.status != http.StatusOK {
		t.Fatalf("wrote=%v status=%d, want true/200", sw.wrote, sw.status)
	}

	rec2 := httptest.NewRecorder()
	sw2 := wrapStatusWriter(rec2)
	sw2.WriteHeader(http.StatusCreated)
	if err := http.NewResponseController(sw2).Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if sw2.status != http.StatusCreated {
		t.Fatalf("status = %d, want 201", sw2.status)
	}
}

func TestStatusWriterIsNotFlusher(t *testing.T) {
	sw := wrapStatusWriter(httptest.NewRecorder())
	if _, ok := any(sw).(http.Flusher); ok {
		t.Fatal("statusWriter should not implement http.Flusher")
	}
}
