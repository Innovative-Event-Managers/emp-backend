package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestChecks(t *testing.T) {
	down := fakeDB{err: errors.New("internal host name")}
	tests := map[string]struct {
		db   fakeDB
		path string
		want int
	}{
		"alive":                      {fakeDB{}, "/healthz", http.StatusOK},
		"alive without database":     {down, "/healthz", http.StatusOK},
		"ready":                      {fakeDB{}, "/readyz", http.StatusOK},
		"not ready without database": {down, "/readyz", http.StatusServiceUnavailable},
		"unknown path":               {fakeDB{}, "/", http.StatusNotFound},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			New(tt.db, "v1").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
			if strings.Contains(rec.Body.String(), "internal host name") {
				t.Error("the response contains an internal error")
			}
		})
	}
}
