# GoQ Architecture and Runbook

Start at [[GoQ Implementation Guide]] for the delivery sequence and [[GoQ Backlog]] for issue-level work. This folder can live inside an Obsidian vault. The Markdown links in the repository README provide normal navigation on GitHub.

## Application boundaries

GoQ follows the Payments repository's division between a command, reusable platform code, and a feature directory with its own SQL. GoQ uses Goose and keeps its own health probes, telemetry, Redis wiring, and queue roadmap.

| Path | Responsibility |
| --- | --- |
| `cmd/goq/main.go` | Composition root. Chooses serve or migrate, constructs clients and telemetry, injects dependencies, and owns shutdown. |
| `cmd/goq/config.go` | Reads GoQ-specific environment settings through an injected lookup. |
| `internal/platform/postgres` | Constructs pgx pools and runs Goose with the pgx `database/sql` adapter. |
| `internal/platform/redis` | Builds the go-redis client and supplies an optional readiness probe. |
| `internal/platform/health` | Registers the health and metrics routes and uses injected operations to probe dependencies. |
| `internal/platform/httpx` | Owns the HTTP server lifecycle, request ID context, and responses through `encoding/json/v2`. For raw JSON values, use `encoding/json/jsontext.Value`. |
| `internal/platform/apperror` | Defines the public JSON error shape with a stable machine-readable code. |
| `internal/platform/observability` | Owns request logs, Prometheus metrics, OpenTelemetry HTTP instrumentation, and OTLP span export. |
| `internal/queue/queuedb` | Holds sqlc-generated bindings. Their `DBTX` interface accepts a pgx pool or a transaction. |
| `db/queue/migrations`, `db/queue/queries` | Hold handwritten SQL. `db/queue/migrations.go` embeds only migrations in the Go binary. |
| `deploy/observability` | Holds the Prometheus and Grafana configuration mounted by Compose. |

Put your first queue use case in `internal/queue`. Follow Payments' feature layout where it fits. Start with `service.go` for queue rules, `store.go` for the PostgreSQL adapter, and `http.go` for the producer transport. Add files as their use cases arrive and register the handler in the command's wiring. The generated bindings stay in `queuedb`.

Handlers and application services can receive constructor arguments or small interfaces defined where they are consumed. Keep domain-level job objects independent of pgx and Redis client types. Add PostgreSQL adapters once the domain has its first use case. Keep reusable serialization concerns behind a consumer-owned interface once a second format is needed.

Use `github.com/google/uuid.UUID` for Go resource IDs, `*uuid.UUID` for nullable IDs, and PostgreSQL `uuid` columns. sqlc applies those bindings globally. Use `uuid.New()` or `uuid.NewV7()` according to the ordering requirement of the feature. OpenTelemetry uses its own W3C-standard trace and span identifiers.

## Local setup

1. Install Go 1.27.2, Docker Engine and Compose. Install sqlc v1.31.1 for code generation.
2. Copy `.env.example` to `.env`. Run `docker compose up -d --wait` from the repository root.
3. Export the environment with `set -a; . ./.env; set +a` in Bash.
4. Run `go run ./cmd/goq migrate`, then `go run ./cmd/goq`.
5. Call `curl -i http://127.0.0.1:8080/readyz`. Expect status 200, a JSON body and an `X-Request-ID` header. A caller can supply a nonzero UUID header to get that same ID back in canonical form. Missing, malformed and zero IDs are replaced.
6. Run `docker compose ps` for infrastructure status. Stop the app with Ctrl+C and infrastructure with `docker compose down`. Named volumes retain Postgres, Redis, Prometheus and Grafana data.

PostgreSQL and Redis publish loopback-only ports. Prometheus and Grafana use Linux host networking and bind to loopback. To adapt to a host that lacks host networking, publish the observability services through a bridge and configure an address that Prometheus can reach for the host Go process. If you change `HTTP_ADDR`, update the scrape target in `deploy/observability/prometheus.yml`. PostgreSQL and Redis host port overrides in Compose must match their URLs. Jaeger uses in-memory trace storage.

| Variable | Meaning |
| --- | --- |
| `DATABASE_URL` | Required pgx URL. The example credentials and disabled TLS are for local development. |
| `REDIS_URL` | Optional Redis URL. If supplied, readiness pings Redis. |
| `HTTP_ADDR` | Go listen address. Defaults to `127.0.0.1:8080`. |
| `OTEL_SERVICE_NAME` | Trace service name, default `goq`. |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | Full HTTP endpoint, including `/v1/traces`. Defaults to local Jaeger when neither OTLP endpoint variable is set. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Base OTLP URL. The exporter adds the trace path when using this variable. |

After exporting `.env`, you can use `make infra-up`, `make migrate`, and `make run` for local startup. `make generate` refreshes sqlc output. `make check` runs Go tests and vet, Goose validation, sqlc compilation, and Compose validation. The standalone Goose CLI is needed for that validation target.

## Schema and migration workflow

The baseline migration establishes Goose history and has no application tables. Create the first job table in migration `00002`. Keep applied migrations immutable. Put the change under `-- +goose Up` and write a deliberate rollback under `-- +goose Down`. For local rollback drills, use the optional Goose CLI on a disposable database.

Write named SQL in `queries/`, run `sqlc generate`, and review and commit the generated changes alongside the migration. Apply pending migrations from a single release step before starting application instances that require the new schema. `GET /readyz` currently probes a UUID round trip through sqlc and therefore checks connectivity and type mappings. Add a schema compatibility check when the first application schema exists.

Redis runs with AOF persistence for development. Start with PostgreSQL transactions for jobs, retries, leases, and DLQ state. Redis can support a distributed rate limiter or ephemeral cache after the workload calls for it. Keep Redis keys namespaced and define failure behavior before putting Redis on a job execution path.

## Logs, metrics and traces

- HTTP requests entering the mux receive a request ID. The instrumented health routes log their route, method, response status, latency, request ID and trace ID as JSON. Logs go to standard output.
- `GET /healthz` measures process liveness. `GET /readyz` returns 503 when a configured dependency fails its probe. Redis is checked only when configured. Readiness failures log the dependency name, along with correlation IDs.
- `GET /metrics` exposes `goq_http_requests_total`, `goq_http_request_duration_seconds`, and Go and process runtime metrics. Prometheus scrapes every 10 seconds. Use route patterns and bounded metric labels. Put identifiers and payload details outside metric labels.
- OpenTelemetry exports spans to Jaeger using OTLP/HTTP and handles W3C `traceparent`. Find the `/readyz` span in Jaeger and inspect its PostgreSQL and Redis children. Filter by the `goq.request_id` span attribute or search by the trace ID in the structured log. A flush runs after HTTP shutdown.
- Grafana has Prometheus and Jaeger data sources. Use the GoQ Overview dashboard for request rates, p95 request latency, and scrape availability. Use Explore with the Jaeger source for traces. Job metrics and alert thresholds belong to the worker milestone.

When metrics have gaps, generate requests and inspect Prometheus Targets for the API. For missing traces, verify the OTLP URL and Jaeger health, allow a few seconds for batching, and check the service name. Monitor log output during dependency outages. Add a log backend only if you need centralized retention and search.

## References

- [sqlc with pgx](https://docs.sqlc.dev/en/latest/guides/using-go-and-pgx.html)
- [OpenTelemetry Go exporters](https://opentelemetry.io/docs/languages/go/exporters/)
- [Jaeger configuration](https://www.jaegertracing.io/docs/2.23/deployment/)
