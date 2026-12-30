// Package httpapi contains the HTTP routes of the service.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// The Kubernetes probe waits 1 second.
const readyTimeout = 800 * time.Millisecond

// Pinger is the part of the database pool that the readiness check uses.
type Pinger interface {
	Ping(ctx context.Context) error
}

type status struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// New returns the handler with all routes. Each request gets a log line and a trace.
func New(db Pinger, version string) http.Handler {
	mux := http.NewServeMux()

	// The process runs. This check does not use the database, so a database
	// fault does not restart the pods.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(r.Context(), w, http.StatusOK, status{Status: "ok", Version: version})
	})

	// The database answers. The migrations and the settings are complete,
	// because main starts the server only after them.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			slog.WarnContext(ctx, "the database does not answer", "error", err)
			writeJSON(ctx, w, http.StatusServiceUnavailable, status{Status: "not ready", Version: version})
			return
		}
		writeJSON(ctx, w, http.StatusOK, status{Status: "ok", Version: version})
	})

	return observe(mux)
}

func writeJSON(ctx context.Context, w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.WarnContext(ctx, "write the response", "error", err)
	}
}
