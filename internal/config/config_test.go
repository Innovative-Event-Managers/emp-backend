package config

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/caarlos0/env/v11"
)

const tracesKey = "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"

func TestLoad(t *testing.T) {
	const (
		url    = "postgres://user:secret-password$HOME,x@db/app?sslmode=disable&a=b"
		traces = "http://traces:10428/insert"
	)
	tests := map[string]struct {
		env        []string
		wantTraces string
		wantErr    []string
	}{
		"complete": {
			env:        []string{"APP_ENV=test", "DATABASE_URL=" + url, tracesKey + "=" + traces},
			wantTraces: traces,
		},
		"without traces": {env: []string{"APP_ENV=test", "DATABASE_URL=" + url}},
		"empty traces":   {env: []string{"APP_ENV=test", "DATABASE_URL=" + url, tracesKey + "="}},
		"traces without a scheme": {
			env:     []string{"APP_ENV=test", "DATABASE_URL=" + url, tracesKey + "=traces:10428/secret-password"},
			wantErr: []string{tracesKey},
		},
		"traces without a host": {
			env:     []string{"APP_ENV=test", "DATABASE_URL=" + url, tracesKey + "=http:///insert"},
			wantErr: []string{tracesKey},
		},
		"traces with a wrong escape": {
			env:     []string{"APP_ENV=test", "DATABASE_URL=" + url, tracesKey + "=http://traces/%zz-secret-password"},
			wantErr: []string{tracesKey},
		},
		"empty":         {env: nil, wantErr: []string{"APP_ENV", "DATABASE_URL"}},
		"wrong APP_ENV": {env: []string{"APP_ENV=staging", "DATABASE_URL=" + url}, wantErr: []string{"APP_ENV"}},
		"all wrong": {
			env:     []string{"APP_ENV=secret-password", "DATABASE_URL=", tracesKey + "=secret-password"},
			wantErr: []string{"APP_ENV", "DATABASE_URL", tracesKey},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			// Load must use only tt.env, never the variables of the process.
			t.Setenv("APP_ENV", "prod")
			t.Setenv("DATABASE_URL", "from-the-process")

			cfg, err := Load(tt.env)
			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if cfg.App.Env != "test" || cfg.DB.URL != url || cfg.Traces.URL != tt.wantTraces {
					t.Fatalf("unexpected config for %q", cfg.App.Env)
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

// No field of Config can cause a type error, so this test has its own struct.
func TestWithoutValues(t *testing.T) {
	type typed struct {
		Timeout time.Duration `env:"TIMEOUT"`
	}
	_, typeErr := env.ParseAsWithOptions[typed](env.Options{
		Environment: map[string]string{"TIMEOUT": "secret-password"},
	})
	secret := errors.New("secret-password")

	tests := map[string]struct {
		err  error
		want string
	}{
		"wrong type":             {err: typeErr, want: "Timeout"},
		"unknown error in a set": {err: env.AggregateError{Errors: []error{secret}}, want: "*errors.errorString"},
		"unknown error":          {err: secret, want: "*errors.errorString"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := withoutValues(tt.err)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %s", err, tt.want)
			}
			if strings.Contains(err.Error(), "secret-password") {
				t.Error("the error contains a secret value")
			}
		})
	}
	if err := withoutValues(nil); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
