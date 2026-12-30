package config

import (
	"strings"
	"testing"
)

const tracesKey = "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"

func TestLoad(t *testing.T) {
	const (
		url    = "postgres://user:secret-password@db/app"
		traces = "http://traces:10428/insert"
	)
	tests := map[string]struct {
		env        map[string]string
		wantTraces string
		wantErr    []string
	}{
		"complete": {
			env:        map[string]string{"APP_ENV": "test", "DATABASE_URL": url, tracesKey: traces},
			wantTraces: traces,
		},
		"without traces": {env: map[string]string{"APP_ENV": "test", "DATABASE_URL": url}},
		"traces without a scheme": {
			env:     map[string]string{"APP_ENV": "test", "DATABASE_URL": url, tracesKey: "traces:10428/secret-password"},
			wantErr: []string{tracesKey},
		},
		"traces without a host": {
			env:     map[string]string{"APP_ENV": "test", "DATABASE_URL": url, tracesKey: "http:///insert"},
			wantErr: []string{tracesKey},
		},
		"traces with a wrong escape": {
			env:     map[string]string{"APP_ENV": "test", "DATABASE_URL": url, tracesKey: "http://traces/%zz-secret-password"},
			wantErr: []string{tracesKey},
		},
		"empty":         {env: nil, wantErr: []string{"APP_ENV", "DATABASE_URL"}},
		"wrong APP_ENV": {env: map[string]string{"APP_ENV": "staging", "DATABASE_URL": url}, wantErr: []string{"APP_ENV"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cfg, err := Load(func(key string) string { return tt.env[key] })
			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if cfg.AppEnv != "test" || cfg.DatabaseURL != url || cfg.TracesURL != tt.wantTraces {
					t.Fatalf("unexpected config for %q", cfg.AppEnv)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %s", err, want)
				}
			}
			if strings.Contains(err.Error(), "secret-password") {
				t.Error("the error contains a secret value")
			}
		})
	}
}
