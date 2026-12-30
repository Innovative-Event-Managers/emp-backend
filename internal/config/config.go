// Package config reads the settings of the service from the environment.
package config

import (
	"errors"
	"net/url"
)

// Config holds the settings of the service.
type Config struct {
	AppEnv      string // from Doppler
	DatabaseURL string // from the Secret that CloudNativePG makes
	TracesURL   string // from the Deployment. Empty means that traces are off
}

// Load reads the settings with getenv and returns all problems together.
// The errors contain names only, never values.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		AppEnv:      getenv("APP_ENV"),
		DatabaseURL: getenv("DATABASE_URL"),
		TracesURL:   getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"),
	}

	var errs []error
	switch cfg.AppEnv {
	case "local", "test", "prod":
	default:
		errs = append(errs, errors.New("APP_ENV must be local, test or prod"))
	}
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is empty"))
	}
	if cfg.TracesURL != "" && !isHTTPURL(cfg.TracesURL) {
		errs = append(errs, errors.New("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT must be an http or https URL"))
	}
	return cfg, errors.Join(errs...)
}

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
