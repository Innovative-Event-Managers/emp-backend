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
// All fields have the name Timeout, because the error must show which variable is wrong.
func TestWithoutValuesNamesTheVariable(t *testing.T) {
	type group struct {
		First struct {
			Timeout time.Duration `env:"FIRST_TIMEOUT" envDefault:"5s"`
		}
		Second struct {
			Timeout time.Duration `env:"SECOND_TIMEOUT"`
		}
		Expanded struct {
			Timeout time.Duration `env:"EXPANDED_TIMEOUT,expand"`
		}
		List []struct {
			Timeout time.Duration `env:"TIMEOUT"`
		} `envPrefix:"LIST"`
	}
	tests := map[string]struct {
		vars map[string]string
		want string
	}{
		"no error": {vars: map[string]string{"FIRST_TIMEOUT": "1s", "SECOND_TIMEOUT": "2s"}},
		"one wrong type": {
			vars: map[string]string{"FIRST_TIMEOUT": "1s", "SECOND_TIMEOUT": "secret-password"},
			want: "SECOND_TIMEOUT has a wrong value",
		},
		"two wrong types": {
			vars: map[string]string{"FIRST_TIMEOUT": "secret-password", "SECOND_TIMEOUT": "secret-password"},
			want: "FIRST_TIMEOUT has a wrong value\nSECOND_TIMEOUT has a wrong value",
		},
		"correct variable that uses a different one": {
			vars: map[string]string{"BASE": "5", "EXPANDED_TIMEOUT": "${BASE}s", "SECOND_TIMEOUT": "secret-password"},
			want: "SECOND_TIMEOUT has a wrong value",
		},
		"wrong type in a list": {
			vars: map[string]string{"SECOND_TIMEOUT": "secret-password", "LIST_0_TIMEOUT": "secret-password"},
			want: "SECOND_TIMEOUT has a wrong value\nLIST_0_TIMEOUT has a wrong value",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := env.ParseAsWithOptions[group](env.Options{Environment: tt.vars})
			checkError(t, withoutValues[group](err, tt.vars), tt.want)
		})
	}
}

// A wrong default is an error in the code. It must not blame the variables that are correct.
func TestWithoutValuesWrongDefault(t *testing.T) {
	type group struct {
		Timeout time.Duration `env:"TIMEOUT" envDefault:"secret-password"`
		Limit   int           `env:"LIMIT"`
	}
	tests := map[string]struct {
		limit string
		want  string
	}{
		"correct variable": {limit: "1", want: "a variable has a wrong value"},
		"wrong variable":   {limit: "secret-password", want: "LIMIT has a wrong value\na variable has a wrong value"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			vars := map[string]string{"LIMIT": tt.limit}
			_, err := env.ParseAsWithOptions[group](env.Options{Environment: vars})
			checkError(t, withoutValues[group](err, vars), tt.want)
		})
	}
}

func TestWithoutValuesOtherErrors(t *testing.T) {
	secret := errors.New("secret-password")
	tests := map[string]struct {
		err  error
		want string
	}{
		"not set": {
			err:  env.AggregateError{Errors: []error{env.VarIsNotSetError{Key: "TOKEN"}}},
			want: `required environment variable "TOKEN" is not set`,
		},
		"unknown error in a set": {
			err:  env.AggregateError{Errors: []error{secret}},
			want: "read the environment: *errors.errorString",
		},
		"unknown error": {err: secret, want: "read the environment: *errors.errorString"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			checkError(t, withoutValues[Config](tt.err, nil), tt.want)
		})
	}
}

// checkError compares the full text of err. An empty want means no error.
func checkError(t *testing.T, err error, want string) {
	t.Helper()
	got := ""
	if err != nil {
		got = err.Error()
	}
	if got != want {
		t.Errorf("got the error %q, want %q", got, want)
	}
}
