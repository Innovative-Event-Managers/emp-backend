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
	"github.com/Innovative-Event-Managers/emp-backend/internal/migrator"
	"github.com/Innovative-Event-Managers/emp-backend/internal/telemetry"
)

// version is the image tag. The Dockerfile sets it.
var version = "dev"

const (
	listenAddr      = ":8080"
	shutdownTimeout = 20 * time.Second
	maxHeaderBytes  = 16 << 10 // with the URL. The default of 1 MB is too much for the small pods
	// Kubernetes stops the process after 30 seconds: 5 for preStop, 20 for the requests, 3 for the traces.
	tracesTimeout = 3 * time.Second
)

func main() {
	slog.SetDefault(slog.New(telemetry.LogHandler(slog.NewJSONHandler(os.Stdout, nil))))
	if err := run(); err != nil {
		slog.Error("the service stopped", "version", version, "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(os.Environ())
	if err != nil {
		return fmt.Errorf("read the configuration: %w", err)
	}

	stopTraces, err := telemetry.StartTraces(ctx, cfg.Traces.URL, cfg.App.Env, version)
	if err != nil {
		return fmt.Errorf("start the traces: %w", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), tracesTimeout)
		defer cancel()
		if err := stopTraces(ctx); err != nil {
			slog.WarnContext(ctx, "some traces are lost", "error", err)
		}
	}()

	pool, err := database.Open(ctx, cfg.DB.URL)
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer pool.Close()

	// The server starts after the migrations. Until then the startup probe
	// gets no answer, so the pod receives no traffic.
	if err := migrator.New(pool).Up(ctx); err != nil {
		return fmt.Errorf("run the migrations: %w", err)
	}

	server := &http.Server{
		Addr:              listenAddr,
		Handler:           httpapi.New(pool, version),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    maxHeaderBytes,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()
	slog.InfoContext(ctx, "the service is ready",
		"version", version, "env", cfg.App.Env, "addr", listenAddr, "traces", cfg.Traces.URL != "")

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
