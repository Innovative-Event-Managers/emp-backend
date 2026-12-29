// Package config reads the settings of the service from the environment.
package config

import (
	"errors"
)

// Config holds the settings of the service.
type Config struct {
	AppEnv      string // from Doppler
	DatabaseURL string // from the Secret that CloudNativePG makes
}

// Load reads the settings with getenv and returns all problems together.
// The errors contain names only, never values.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		AppEnv:      getenv("APP_ENV"),
		DatabaseURL: getenv("DATABASE_URL"),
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
	return cfg, errors.Join(errs...)
}
