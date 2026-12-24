package naut

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

// Middleware wraps an http.Handler using the standard library signature.
type Middleware func(http.Handler) http.Handler

// Chain applies middlewares so the first middleware becomes the outermost layer.
// Prefer Chain(handler, Logger(logger), Recover(logger)) so access logs still record requests that panic.
func Chain(h http.Handler, middlewares ...Middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		if middlewares[i] == nil {
			continue
		}
		h = middlewares[i](h)
	}
	return h
}

func resolveLogger(logger *slog.Logger) *slog.Logger {
	if logger != nil {
		return logger
	}
	return slog.Default()
}

// Recover catches panics, logs them, and writes a generic RFC 9457 500 response.
// A panic with http.ErrAbortHandler is re-panicked to preserve net/http semantics.
// Place Recover inside Logger so the access log can still observe the final status.
func Recover(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := wrapStatusWriter(w)

			defer func(ctx context.Context) {
				rec := recover()
				if rec == nil {
					return
				}
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec)
				}

				resolveLogger(logger).ErrorContext(
					ctx,
					"panic recovered",
					"panic", rec,
					"stack", string(debug.Stack()),
					"method", r.Method,
					"path", r.URL.Path,
				)

				if sw.wrote {
					return
				}

				p := Internal(panicCause(rec))
				p.Instance = r.URL.Path
				_ = WriteProblem(sw, p)
			}(r.Context())

			next.ServeHTTP(sw, r)
		})
	}
}

// Logger records one structured access log per request.
// Place Logger outside Recover so panics still produce an access log line.
func Logger(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := wrapStatusWriter(w)

			next.ServeHTTP(sw, r)

			status := sw.status
			if status == 0 {
				status = http.StatusOK
			}

			attrs := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"bytes", sw.bytes,
				"duration", time.Since(start),
			}

			log := resolveLogger(logger)
			switch {
			case status >= 500:
				log.ErrorContext(r.Context(), "request", attrs...)
			case status >= 400:
				log.WarnContext(r.Context(), "request", attrs...)
			default:
				log.InfoContext(r.Context(), "request", attrs...)
			}
		})
	}
}

func panicCause(v any) error {
	switch x := v.(type) {
	case error:
		return x
	case string:
		return errors.New(x)
	default:
		return fmt.Errorf("%v", x)
	}
}

func wrapStatusWriter(w http.ResponseWriter) *statusWriter {
	if sw, ok := w.(*statusWriter); ok {
		return sw
	}
	return &statusWriter{ResponseWriter: w}
}

func isInformational(status int) bool {
	return status >= 100 && status <= 199 && status != http.StatusSwitchingProtocols
}

// statusWriter records whether the response has already started.
type statusWriter struct {
	http.ResponseWriter
	wrote  bool
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}

	w.ResponseWriter.WriteHeader(status)
	if isInformational(status) {
		return
	}

	w.status = status
	w.wrote = true
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

func (w *statusWriter) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if !w.wrote && !errors.Is(err, http.ErrNotSupported) {
		w.status = http.StatusOK
		w.wrote = true
	}
	return err
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
