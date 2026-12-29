// Command api is the HTTP backend of the Events Platform.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Innovative-Event-Managers/emp-backend/internal/config"
	"github.com/Innovative-Event-Managers/emp-backend/internal/database"
	"github.com/Innovative-Event-Managers/emp-backend/internal/httpapi"
)

// version is the image tag. The Dockerfile sets it.
var version = "dev"

const (
	listenAddr      = ":8080"
	shutdownTimeout = 20 * time.Second
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("the service stopped", "version", version, "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("read the configuration: %w", err)
	}

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer pool.Close()

	// The server starts after the migrations. Until then the startup probe
	// gets no answer, so the pod receives no traffic.
	if err := database.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("run the migrations: %w", err)
	}

	server := &http.Server{
		Addr:              listenAddr,
		Handler:           httpapi.New(pool, version),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()
	slog.Info("the service is ready", "version", version, "env", cfg.AppEnv, "addr", listenAddr)

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}

	slog.Info("the service stops")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("stop the HTTP server: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	return nil
}
