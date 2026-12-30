// Package config reads the settings of the service from the environment.
package config

import (
	"errors"
	"fmt"
	"maps"
	"net/url"

	"github.com/caarlos0/env/v11"
)

// Config holds the settings of the service.
type Config struct {
	App    App
	DB     DB
	Traces Traces
}

// App holds the settings of the service as a whole.
type App struct {
	Env string `env:"APP_ENV"` // from Doppler. validate also refuses an empty value
}

// DB holds the settings of the database.
type DB struct {
	URL string `env:"DATABASE_URL,notEmpty"` // from the Secret that CloudNativePG makes
}

// Traces holds the settings of the trace export.
type Traces struct {
	URL string `env:"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"` // from the Deployment. Empty means that traces are off
}

// Load reads the settings from environ, which has the form of os.Environ, and
// returns all problems together. The errors contain names only, never values.
func Load(environ []string) (Config, error) {
	vars := env.ToMap(environ)
	cfg, err := env.ParseAsWithOptions[Config](env.Options{Environment: vars})
	return cfg, errors.Join(withoutValues[Config](err, vars), cfg.App.validate(), cfg.Traces.validate())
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
// the value of a variable in its error text. T and vars are the ones that caused err.
func withoutValues[T any](err error, vars map[string]string) error {
	if err == nil {
		return nil
	}
	var all env.AggregateError
	if !errors.As(err, &all) {
		return fmt.Errorf("read the environment: %T", err)
	}
	var errs []error
	for _, e := range all.Errors {
		switch e := e.(type) {
		case env.EmptyVarError, env.VarIsNotSetError: // they contain only the name
			errs = append(errs, e)
		case env.ParseError:
			// wrongTypes finds the variable below, because e has only the name of the field.
		default:
			errs = append(errs, fmt.Errorf("read the environment: %T", e))
		}
	}
	names := wrongTypes[T](err, vars)
	if len(names) < countParseErrors(err) { // for example, a wrong default in a tag
		names = append(names, "a variable")
	}
	for _, name := range names {
		errs = append(errs, fmt.Errorf("%s has a wrong value", name))
	}
	return errors.Join(errs...)
}

// wrongTypes returns the names of the variables that do not agree with the type of their field.
// It removes one variable at a time: if there are fewer type errors, that variable is wrong.
// shortcut: it names only the first wrong item of a list, change this if Config gets a list.
func wrongTypes[T any](err error, vars map[string]string) []string {
	total := countParseErrors(err)
	if total == 0 {
		return nil
	}
	params, err := env.GetFieldParamsWithOptions(new(T), env.Options{Environment: vars})
	if err != nil {
		return nil
	}
	var names []string
	for _, p := range params {
		rest := maps.Clone(vars)
		delete(rest, p.Key)
		_, err := env.ParseAsWithOptions[T](env.Options{Environment: rest})
		if countParseErrors(err) < total {
			names = append(names, p.Key)
		}
	}
	return names
}

func countParseErrors(err error) int {
	var all env.AggregateError
	if !errors.As(err, &all) {
		return 0
	}
	n := 0
	for _, e := range all.Errors {
		if _, ok := e.(env.ParseError); ok {
			n++
		}
	}
	return n
}

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
