// Package config reads the settings of the service from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/caarlos0/env/v11"
)

// Config holds the settings of the service.
type Config struct {
	App    App
	DB     DB
	Traces Traces
}

type App struct {
	Env string `env:"APP_ENV"` // from Doppler. validate also refuses an empty value
}

type DB struct {
	URL string `env:"DATABASE_URL,notEmpty"` // from the Secret that CloudNativePG makes
}

type Traces struct {
	URL string `env:"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"` // from the Deployment. Empty means that traces are off
}

// Load reads the settings from environ, which has the form of os.Environ, and
// returns all problems together. The errors contain names only, never values.
func Load(environ []string) (Config, error) {
	cfg, err := env.ParseAsWithOptions[Config](env.Options{Environment: env.ToMap(environ)})
	return cfg, errors.Join(withoutValues(err), cfg.App.validate(), cfg.Traces.validate())
}

func (a App) validate() error {
	switch a.Env {
	case "local", "test", "prod":
		return nil
	}
	return errors.New("APP_ENV must be local, test or prod")
}

func (t Traces) validate() error {
	if t.URL != "" && !isHTTPURL(t.URL) {
		return errors.New("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT must be an http or https URL")
	}
	return nil
}

// withoutValues replaces the errors of caarlos0/env, because the library puts
// the value of a variable in its error text.
func withoutValues(err error) error {
	if err == nil {
		return nil
	}
	var all env.AggregateError
	if !errors.As(err, &all) {
		return fmt.Errorf("read the environment: %T", err)
	}
	errs := make([]error, 0, len(all.Errors))
	for _, e := range all.Errors {
		switch e := e.(type) {
		case env.EmptyVarError, env.VarIsNotSetError: // they contain only the name
			errs = append(errs, e)
		case env.ParseError:
			errs = append(errs, fmt.Errorf("the field %s of type %s has a wrong value", e.Name, e.Type))
		default:
			errs = append(errs, fmt.Errorf("read the environment: %T", e))
		}
	}
	return errors.Join(errs...)
}

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
