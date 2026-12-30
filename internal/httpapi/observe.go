package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "github.com/Innovative-Event-Managers/emp-backend/internal/httpapi"

// A client can send approximately 1 MB, and each span stays in memory until it is sent.
const (
	maxMethodLen = 16
	maxPathLen   = 512
)

// observe writes one log line and one trace for each request.
//
// It does not save the client address, the query string or the headers, because they can contain
// personal data or secrets. It does not use a trace ID from the client, because each person on the
// internet can send one.
func observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isProbe(r) {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		method, path := shorten(r.Method, maxMethodLen), shorten(r.URL.Path, maxPathLen)
		ctx, span := otel.Tracer(tracerName).Start(r.Context(), method,
			trace.WithNewRoot(),
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(semconv.HTTPRequestMethodKey.String(method), semconv.URLPath(path)))
		r = r.WithContext(ctx)
		rec := &statusRecorder{ResponseWriter: w}

		// A panic also gets a log line and a trace. After that, net/http stops the request as usual.
		completed := false
		defer func() {
			if !completed {
				rec.status = http.StatusInternalServerError
			} else if rec.status == 0 {
				rec.status = http.StatusOK
			}
			level := slog.LevelInfo
			if rec.status >= http.StatusInternalServerError {
				level = slog.LevelError
				span.SetStatus(codes.Error, http.StatusText(rec.status))
			}
			// The mux sets the pattern, for example "GET /readyz". It is empty for an unknown path.
			_, route, ok := strings.Cut(r.Pattern, " ")
			if ok {
				span.SetName(r.Pattern)
				span.SetAttributes(semconv.HTTPRoute(route))
			}
			span.SetAttributes(semconv.HTTPResponseStatusCode(rec.status))
			span.End()
			// The message is readable in the list of the log page. The fields are for searches.
			slog.Log(ctx, level, fmt.Sprintf("%s %s %d", method, path, rec.status),
				"method", method, "path", path, "route", route,
				"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
		completed = true
	})
}

// isProbe tells if the request is a health check of Kubernetes. There are thousands each day.
// A client can copy the User-Agent, but it can hide only requests to these two paths.
func isProbe(r *http.Request) bool {
	return (r.URL.Path == "/healthz" || r.URL.Path == "/readyz") &&
		strings.HasPrefix(r.UserAgent(), "kube-probe/")
}

// shorten makes a copy, because a substring keeps the full request line in memory.
func shorten(s string, limit int) string {
	return strings.Clone(s[:min(len(s), limit)])
}

// statusRecorder keeps the status code of the response.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	// 1xx codes are not the final answer.
	if w.status == 0 && code >= http.StatusOK {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController find the functions of the original writer.
func (w *statusRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
