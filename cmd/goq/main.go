package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dev-sandip/GoQ/db/queue"
	"github.com/dev-sandip/GoQ/internal/platform/health"
	"github.com/dev-sandip/GoQ/internal/platform/httpx"
	"github.com/dev-sandip/GoQ/internal/platform/observability"
	"github.com/dev-sandip/GoQ/internal/platform/postgres"
	"github.com/dev-sandip/GoQ/internal/platform/redis"
	"github.com/dev-sandip/GoQ/internal/queue/queuedb"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger, os.Args[1:]); err != nil {
		logger.Error("goq stopped", "error", err)
		os.Exit(1)
	}
}

// run wires the application dependencies and owns their lifetime.
func run(ctx context.Context, logger *slog.Logger, args []string) error {
	if err := loadEnvFile(os.Getenv("GOQ_ENV_FILE")); err != nil {
		return err
	}
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}
	// Run schema changes as an explicit command before starting the server.
	if len(args) == 1 && args[0] == "migrate" {
		files, err := queueschema.Migrations()
		if err != nil {
			return err
		}
		applied, err := postgres.Migrate(ctx, cfg.DatabaseURL, files)
		if err == nil {
			logger.Info("migrations complete", "applied", applied)
		}
		return err
	}
	if len(args) != 0 {
		return errors.New("usage: goq [migrate]")
	}

	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Inject the sqlc probe so the HTTP package can work without a database client.
	deps := health.Dependencies{Postgres: queuedb.New(pool).CheckConnection, Logger: logger}
	if cfg.RedisURL != "" {
		client, err := redis.Open(cfg.RedisURL)
		if err != nil {
			return err
		}
		defer client.Close()
		deps.Redis = redis.Check(client)
	}

	telemetry, err := observability.New(ctx, cfg.ServiceName, logger)
	if err != nil {
		return err
	}
	// Flush the last request spans after the HTTP server has drained.
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := telemetry.Shutdown(shutdown); err != nil {
			logger.Warn("trace shutdown failed", "error", err)
		}
	}()
	deps.Route = telemetry.Route
	deps.Metrics = telemetry.Metrics()
	deps.Tracer = telemetry.Tracer()

	logger.Info("http server starting", "addr", cfg.HTTPAddr)
	if err := httpx.Serve(ctx, cfg.HTTPAddr, health.New(deps)); err != nil {
		return err
	}
	logger.Info("http server drained")
	return nil
}
