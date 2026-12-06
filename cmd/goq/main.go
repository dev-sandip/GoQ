package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dev-sandip/GoQ/db"
	"github.com/dev-sandip/GoQ/internal/auth"
	"github.com/dev-sandip/GoQ/internal/platform/health"
	"github.com/dev-sandip/GoQ/internal/platform/httpx"
	"github.com/dev-sandip/GoQ/internal/platform/observability"
	"github.com/dev-sandip/GoQ/internal/platform/postgres"
	"github.com/dev-sandip/GoQ/internal/platform/redis"
	"github.com/dev-sandip/GoQ/internal/queue/queuedb"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace/noop"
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
		files, err := schema.Migrations()
		if err != nil {
			return err
		}
		applied, err := postgres.Migrate(ctx, cfg.DatabaseURL, files)
		if err == nil {
			logger.Info("migrations complete", "applied", applied)
		}
		return err
	}
	createAdmin := len(args) == 1 && args[0] == "create-admin"
	if len(args) != 0 && !createAdmin {
		return errors.New("usage: goq [migrate|create-admin]")
	}

	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	authStore := auth.NewStore(pool)
	if createAdmin {
		authService := auth.NewService(authStore, noop.NewTracerProvider().Tracer("auth"))
		user, err := authService.CreateAdmin(ctx, auth.NewUser{
			Name: os.Getenv("GOQ_ADMIN_NAME"), Email: os.Getenv("GOQ_ADMIN_EMAIL"), Password: os.Getenv("GOQ_ADMIN_PASSWORD"),
		})
		if err == nil {
			logger.Info("admin created", "user_id", user.ID)
		}
		return err
	}

	// Check connectivity and the auth schema before advertising readiness.
	queueQueries := queuedb.New(pool)
	deps := health.Dependencies{
		Logger: logger,
		Postgres: func(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
			got, err := queueQueries.CheckConnection(ctx, id)
			if err != nil {
				return uuid.Nil, err
			}
			return got, authStore.CheckSchema(ctx)
		},
	}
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
	mux := http.NewServeMux()
	deps.Register(mux)
	authService := auth.NewService(authStore, telemetry.Tracer())
	auth.NewHandler(authService, logger).Register(mux, telemetry.Route)
	if err := httpx.Serve(ctx, cfg.HTTPAddr, httpx.WithRequestID(mux)); err != nil {
		return err
	}
	logger.Info("http server drained")
	return nil
}
