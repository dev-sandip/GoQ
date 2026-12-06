package health

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/dev-sandip/GoQ/internal/platform/httpx"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Dependencies holds the operations the router needs. Redis is optional.
type Dependencies struct {
	Postgres func(context.Context, uuid.UUID) (uuid.UUID, error)
	Redis    func(context.Context) error
	Route    func(string, http.Handler) http.Handler
	Metrics  http.Handler
	Tracer   trace.Tracer
	Logger   *slog.Logger
}

// New registers infrastructure endpoints and attaches request IDs to all responses.
func New(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", deps.Route("/healthz", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})))
	mux.Handle("GET /readyz", deps.Route("/readyz", http.HandlerFunc(deps.ready)))
	mux.Handle("GET /metrics", deps.Metrics)
	return httpx.WithRequestID(mux)
}

func (d Dependencies) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	// Round-trip the request ID to check both PostgreSQL connectivity and UUID encoding.
	postgresErr := d.check(ctx, "postgres", func(ctx context.Context) error {
		probe := httpx.RequestID(ctx)
		got, err := d.Postgres(ctx, probe)
		if err == nil && got != probe {
			return errors.New("PostgreSQL UUID round trip returned a different value")
		}
		return err
	})

	var redisErr error
	if d.Redis != nil {
		redisErr = d.check(ctx, "redis", d.Redis)
	}
	if postgresErr != nil || redisErr != nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "dependency_unavailable", "A configured dependency is unavailable.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (d Dependencies) check(ctx context.Context, name string, probe func(context.Context) error) error {
	ctx, span := d.Tracer.Start(ctx, name+".readiness")
	defer span.End()
	err := probe(ctx)
	if err != nil {
		span.SetStatus(codes.Error, "dependency unavailable")
		d.Logger.WarnContext(ctx, "readiness check failed", "dependency", name,
			"request_id", httpx.RequestID(ctx).String(), "trace_id", span.SpanContext().TraceID().String())
	}
	return err
}
