package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// record keeps the spans and the log lines of the test in memory.
func record(t *testing.T) (*tracetest.SpanRecorder, *bytes.Buffer) {
	t.Helper()
	spans, out := tracetest.NewSpanRecorder(), &bytes.Buffer{}
	oldProvider, oldLog := otel.GetTracerProvider(), slog.Default()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	slog.SetDefault(slog.New(slog.NewJSONHandler(out, nil)))
	t.Cleanup(func() { otel.SetTracerProvider(oldProvider); slog.SetDefault(oldLog) })
	return spans, out
}

func TestObserve(t *testing.T) {
	spans, out := record(t)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /events/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("test") })
	handler := observe(mux)

	tests := map[string]struct {
		path, agent string
		wantSpan    string // empty: no trace and no log line
		wantStatus  float64
	}{
		"probe":        {"/readyz", "kube-probe/1.37", "", 0},
		"person":       {"/readyz", "curl", "GET /readyz", 200},
		"false probe":  {"/events/7", "kube-probe/1.37", "GET /events/{id}", 502},
		"error":        {"/events/7", "", "GET /events/{id}", 502},
		"unknown path": {"/x?token=secret-value", "", "GET", 404},
		"panic":        {"/panic", "", "GET /panic", 500},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			spans.Reset()
			out.Reset()
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			req.Header.Set("User-Agent", tt.agent)
			req.Header.Set("Traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
			func() {
				defer func() {
					if (recover() != nil) != (tt.path == "/panic") {
						t.Error("observe must not stop a panic")
					}
				}()
				handler.ServeHTTP(httptest.NewRecorder(), req)
			}()

			if tt.wantSpan == "" {
				if len(spans.Ended()) != 0 || out.Len() != 0 {
					t.Fatal("a probe made a trace or a log line")
				}
				return
			}
			if len(spans.Ended()) != 1 {
				t.Fatalf("%d spans, want 1", len(spans.Ended()))
			}
			span := spans.Ended()[0]
			if span.Name() != tt.wantSpan {
				t.Errorf("span %q, want %q", span.Name(), tt.wantSpan)
			}
			if isError := span.Status().Code == codes.Error; isError != (tt.wantStatus >= 500) {
				t.Errorf("span status is error: %v", isError)
			}
			if strings.HasPrefix(span.SpanContext().TraceID().String(), "0123456789") {
				t.Error("the trace uses the trace ID of the client")
			}
			if strings.Contains(out.String(), "secret-value") {
				t.Error("the log contains the query string")
			}
			var line map[string]any
			if err := json.Unmarshal(out.Bytes(), &line); err != nil {
				t.Fatal(err)
			}
			if line["status"] != tt.wantStatus {
				t.Errorf("status %v, want %v", line["status"], tt.wantStatus)
			}
		})
	}
}

// A person without an account can send these values, and the spans wait in memory.
func TestObserveShortensLongValues(t *testing.T) {
	spans, out := record(t)
	req := httptest.NewRequest(strings.Repeat("M", 100_000), "/"+strings.Repeat("a", 100_000), nil)
	observe(http.NewServeMux()).ServeHTTP(httptest.NewRecorder(), req)

	if len(spans.Ended()) != 1 {
		t.Fatalf("%d spans, want 1", len(spans.Ended()))
	}
	span := spans.Ended()[0]
	size := len(span.Name())
	for _, attr := range span.Attributes() {
		size += len(attr.Value.String())
	}
	if size > 1000 {
		t.Errorf("the span has %d bytes of text", size)
	}
	if out.Len() > 2000 {
		t.Errorf("the log line has %d bytes", out.Len())
	}
}
