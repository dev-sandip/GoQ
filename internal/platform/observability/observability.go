package observability

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/dev-sandip/GoQ/internal/platform/httpx"
	"github.com/felixge/httpsnoop"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Telemetry owns this application's trace provider and Prometheus registry.
type Telemetry struct {
	logger   *slog.Logger
	traces   *sdktrace.TracerProvider
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// New configures OTLP trace export and registers HTTP, Go, and process metrics.
func New(ctx context.Context, service string, logger *slog.Logger) (*Telemetry, error) {
	exportOptions := []otlptracehttp.Option{otlptracehttp.WithTimeout(4 * time.Second)}
	if os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		exportOptions = append(exportOptions, otlptracehttp.WithEndpointURL("http://127.0.0.1:4318/v1/traces"))
	}
	exporter, err := otlptracehttp.New(ctx, exportOptions...)
	if err != nil {
		return nil, err
	}
	traces := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))),
		sdktrace.WithBatcher(exporter),
	)
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "goq_http_requests_total", Help: "HTTP requests by registered route and response code.",
	}, []string{"route", "code"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "goq_http_request_duration_seconds", Help: "HTTP request latency in seconds.",
	}, []string{"route"})
	registry := prometheus.NewRegistry()
	registry.MustRegister(requests, duration, collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return &Telemetry{logger: logger, traces: traces, registry: registry, requests: requests, duration: duration}, nil
}

// Tracer supplies the tracer used for spans inside handlers.
func (t *Telemetry) Tracer() trace.Tracer {
	return t.traces.Tracer("github.com/dev-sandip/GoQ")
}

// Shutdown flushes queued spans and releases exporter resources.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	return t.traces.Shutdown(ctx)
}

// Metrics exposes this application's registry for Prometheus scraping.
func (t *Telemetry) Metrics() http.Handler {
	return promhttp.HandlerFor(t.registry, promhttp.HandlerOpts{MaxRequestsInFlight: 2})
}

// Route adds tracing, logging, and metrics using the registered route as the label.
func (t *Telemetry) Route(route string, next http.Handler) http.Handler {
	observed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := httpx.RequestID(ctx).String()
		span := trace.SpanFromContext(ctx)
		// Keep request IDs in logs and traces to avoid unbounded Prometheus labels.
		span.SetAttributes(attribute.String("goq.request_id", id))

		recorded := httpsnoop.CaptureMetrics(next, w, r)
		t.requests.WithLabelValues(route, strconv.Itoa(recorded.Code)).Inc()
		t.duration.WithLabelValues(route).Observe(recorded.Duration.Seconds())
		t.logger.InfoContext(ctx, "http request",
			"route", route, "method", r.Method, "status", recorded.Code,
			"duration_ms", float64(recorded.Duration)/float64(time.Millisecond),
			"request_id", id, "trace_id", span.SpanContext().TraceID().String())
	})
	return otelhttp.NewHandler(observed, route,
		otelhttp.WithTracerProvider(t.traces),
		otelhttp.WithPropagators(propagation.TraceContext{}))
}
