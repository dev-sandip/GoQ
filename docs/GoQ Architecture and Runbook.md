# GoQ Architecture and Runbook

Start at [[GoQ Start Here]], then use [[GoQ Implementation Guide]] for the delivery sequence and [[GoQ Backlog]] for the synced Linear and GitHub issues.

## Application boundaries

GoQ follows the Payments repository's division between a command, reusable platform code, and a feature directory with its own SQL. GoQ uses Goose and keeps its own health probes, telemetry, Redis wiring, and queue roadmap.

| Path | Responsibility |
| --- | --- |
| `cmd/goq/main.go` | Composition root. Chooses serve or migrate, constructs clients and telemetry, injects dependencies, and owns shutdown. |
| `cmd/goq/config.go` | Loads dotenv defaults and reads GoQ-specific settings through an injected lookup. |
| `internal/platform/postgres` | Constructs pgx pools and runs Goose with the pgx `database/sql` adapter. |
| `internal/platform/redis` | Builds the go-redis client and supplies an optional readiness probe. |
| `internal/platform/health` | Registers the health and metrics routes and uses injected operations to probe dependencies. |
| `internal/platform/httpx` | Owns the HTTP server lifecycle, request ID context, and responses through `encoding/json/v2`. For raw JSON values, use `encoding/json/jsontext.Value`. |
| `internal/platform/apperror` | Defines the public JSON error shape with a stable machine-readable code. |
| `internal/platform/observability` | Owns request logs, Prometheus metrics, OpenTelemetry HTTP instrumentation, and OTLP span export. |
| `internal/auth`, `internal/auth/authdb` | Implement accounts, opaque bearer sessions, and role checks with an isolated sqlc query set. |
| `internal/queue/queuedb` | Holds sqlc-generated bindings. Their `DBTX` interface accepts a pgx pool or a transaction. |
| `db/migrations`, `db/queue/queries`, `db/auth/queries` | Hold handwritten SQL. `db/migrations.go` embeds only migrations in the Go binary. |
| `deploy/observability` | Holds the Prometheus and Grafana configuration mounted by Compose. |

Put your first queue use case in `internal/queue`. Follow Payments' feature layout where it fits. Start with `service.go` for queue rules, `store.go` for the PostgreSQL adapter, and `http.go` for the producer transport. Add files as their use cases arrive and register the handler in the command's wiring. The generated bindings stay in `queuedb`.

Handlers and application services can receive constructor arguments or small interfaces defined where they are consumed. Keep domain-level job objects independent of pgx and Redis client types. Add PostgreSQL adapters once the domain has its first use case. Keep reusable serialization concerns behind a consumer-owned interface once a second format is needed.

Use `github.com/google/uuid.UUID` for Go resource IDs, `*uuid.UUID` for nullable IDs, and PostgreSQL `uuid` columns. sqlc applies those bindings globally. Use `uuid.New()` or `uuid.NewV7()` according to the ordering requirement of the feature. OpenTelemetry uses its own W3C-standard trace and span identifiers.

## Local setup

1. Install Go 1.27.2, Docker Engine and Compose. Install sqlc v1.31.1 for code generation.
2. Copy `.env.example` to `.env`. Run `docker compose up -d --wait` from the repository root.
3. Run `make migrate`, then `make run`. Both commands load `.env` automatically.
4. Call `curl -i http://127.0.0.1:8080/readyz`. Expect status 200, a JSON body and an `X-Request-ID` header. A caller can supply a nonzero UUID header to get that same ID back in canonical form. Missing, malformed and zero IDs are replaced.
5. Run `docker compose ps` for infrastructure status. Stop the app with Ctrl+C and infrastructure with `docker compose down`. Named volumes retain Postgres, Redis, Prometheus and Grafana data.

Run `make migrate ENV_FILE=./config/dev.env` or `make run ENV_FILE=./config/dev.env` to use a different file for the Go process. Set `GOQ_ENV_FILE` directly if you run the Go command yourself. Relative paths resolve from the process working directory. Values already in the process environment take precedence. A missing default `.env` is allowed for deployments configured through environment variables. A missing explicit file or malformed file fails startup. Docker Compose uses its own environment-file handling.

PostgreSQL and Redis publish loopback-only ports. Prometheus and Grafana use Linux host networking and bind to loopback. To adapt to a host that lacks host networking, publish the observability services through a bridge and configure an address that Prometheus can reach for the host Go process. If you change `HTTP_ADDR`, update the scrape target in `deploy/observability/prometheus.yml`. PostgreSQL and Redis host port overrides in Compose must match their URLs. Jaeger uses in-memory trace storage.

| Variable | Meaning |
| --- | --- |
| `DATABASE_URL` | Required pgx URL. The example credentials and disabled TLS are for local development. |
| `REDIS_URL` | Optional Redis URL. If supplied, readiness pings Redis. |
| `HTTP_ADDR` | Go listen address. Defaults to `127.0.0.1:8080`. |
| `OTEL_SERVICE_NAME` | Trace service name, default `goq`. |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | Full HTTP endpoint, including `/v1/traces`. Defaults to local Jaeger when neither OTLP endpoint variable is set. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Base OTLP URL. The exporter adds the trace path when using this variable. |

`make infra-up` starts the Compose services. `make generate` refreshes sqlc output. `make check` runs Go tests and vet, Goose validation, sqlc compilation, and Compose validation. The standalone Goose CLI is needed for that validation target.

## Schema and migration workflow

Migration `00001` establishes Goose history. Migration `00002` adds authentication accounts and sessions. Create the first job table in migration `00003`. Keep applied migrations immutable. Put the change under `-- +goose Up` and write a deliberate rollback under `-- +goose Down`. For local rollback drills, use the optional Goose CLI on a disposable database.

Write named SQL in `queries/`, run `sqlc generate`, and review and commit the generated changes alongside the migration. Apply pending migrations from a single release step before starting application instances that require the new schema. `GET /readyz` currently probes a UUID round trip through sqlc and also checks for the two auth tables. Add a queue schema compatibility check when the first queue migration exists.

Redis runs with AOF persistence for development. Start with PostgreSQL transactions for jobs, retries, leases, and DLQ state. Redis can support a distributed rate limiter or ephemeral cache after the workload calls for it. Keep Redis keys namespaced and define failure behavior before putting Redis on a job execution path.

## Authentication

Run `make migrate` before serving auth requests. Register a regular user with `POST /v1/auth/register` using `name`, `email`, and `password`. GoQ generates a UUID, normalizes the email, stores a salted Argon2id hash, and assigns the `user` role.

Provision an admin with `make create-admin ENV_FILE=/path/to/admin.env`. The env file must supply `DATABASE_URL`, `GOQ_ADMIN_NAME`, `GOQ_ADMIN_EMAIL`, and `GOQ_ADMIN_PASSWORD`. Use a new email for the admin account. A conflicting email leaves the existing account unchanged.

Send `email` and `password` to `POST /v1/auth/login` and use the returned token in an `Authorization: Bearer <token>` header. Read your profile at `GET /v1/auth/me` and revoke the current token at `POST /v1/auth/logout`. Only admins can read another profile through `GET /v1/admin/users/{id}`. Tokens expire after 24 hours. Use HTTPS when serving outside localhost.

## Logs, metrics and traces

- HTTP requests entering the mux receive a request ID. The instrumented health routes log their route, method, response status, latency, request ID and trace ID as JSON. Logs go to standard output.
- `GET /healthz` measures process liveness. `GET /readyz` returns 503 when a configured dependency fails its probe. Redis is checked only when configured. Readiness failures log the dependency name, along with correlation IDs.
- `GET /metrics` exposes `goq_http_requests_total`, `goq_http_request_duration_seconds`, and Go and process runtime metrics. Prometheus scrapes every 10 seconds. Use route patterns and bounded metric labels. Put identifiers and payload details outside metric labels.
- OpenTelemetry exports spans to Jaeger using OTLP/HTTP and handles W3C `traceparent`. Find the `/readyz` span in Jaeger and inspect its PostgreSQL and Redis children. Filter by the `goq.request_id` span attribute or search by the trace ID in the structured log. A flush runs after HTTP shutdown.
- Grafana has Prometheus and Jaeger data sources. Use the GoQ Overview dashboard for request rates, p95 request latency, and scrape availability. Use Explore with the Jaeger source for traces. Job metrics and alert thresholds belong to the worker milestone.

When metrics have gaps, generate requests and inspect Prometheus Targets for the API. For missing traces, verify the OTLP URL and Jaeger health, allow a few seconds for batching, and check the service name. Monitor log output during dependency outages. Add a log backend only if you need centralized retention and search.

## CI and troubleshooting

The GitHub Actions workflow runs `make check` on pushes and pull requests. It runs Go tests and vet, validates Goose annotations, compiles sqlc queries and validates the Compose file. A second step regenerates SQL bindings and checks that the committed output matches. Use [[GoQ Verification and References]] for database and worker checks beyond the scaffold.

| Symptom | Check |
| --- | --- |
| Migration succeeds but no jobs table appears | The current migrations create authentication tables. Implement the first queue schema in DEV-25. |
| Readiness returns 503 | Check the request ID in logs, the effective database and Redis URLs, and whether local ports match the Compose mappings. |
| Generated bindings differ in CI | Use sqlc v1.31.1, run `make generate`, and include the generated diff with the handwritten SQL change. |
| Grafana shows a missing API target | Start the Go process on the host and check the scrape target in `deploy/observability/prometheus.yml`. |
| Jaeger has no traces | Make a request to an instrumented health route and check the OTLP URL, service name, and batch export interval. |
