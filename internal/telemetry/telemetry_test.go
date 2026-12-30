package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestStartTraces(t *testing.T) {
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	paths := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
	}))
	defer server.Close()

	stop, err := StartTraces(t.Context(), server.URL+"/insert/opentelemetry/v1/traces", "test", "v1")
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(t.Context(), "span")
	span.End()

	// The stop function sends the trace that waits in memory.
	if err := stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-paths:
		if got != "/insert/opentelemetry/v1/traces" {
			t.Errorf("the traces went to %q", got)
		}
	default:
		t.Error("the server got no trace")
	}
}

func TestStartTracesOff(t *testing.T) {
	stop, err := StartTraces(t.Context(), "", "test", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := stop(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestLogHandler(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(LogHandler(slog.NewJSONHandler(&out, nil))).With("a", 1)
	traceID := trace.TraceID{1}
	ctx := trace.ContextWithSpanContext(context.Background(),
		trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: trace.SpanID{1}}))

	for name, tt := range map[string]struct {
		ctx  context.Context
		want any
	}{
		"with a trace":    {ctx, traceID.String()},
		"without a trace": {context.Background(), nil},
	} {
		t.Run(name, func(t *testing.T) {
			out.Reset()
			log.InfoContext(tt.ctx, "text")
			var line map[string]any
			if err := json.Unmarshal(out.Bytes(), &line); err != nil {
				t.Fatal(err)
			}
			if line["trace_id"] != tt.want {
				t.Errorf("trace_id is %v, want %v", line["trace_id"], tt.want)
			}
		})
	}
}
