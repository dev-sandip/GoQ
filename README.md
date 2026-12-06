# GoQ

GoQ is a Go scaffold for building a PostgreSQL-backed job queue. It includes infrastructure, generated query bindings, migration wiring, and an observable HTTP server. The current repository has no queue schema, job endpoints, scheduler, or worker runtime.

The layout follows the Payments project. `cmd/goq` wires dependencies, `internal/platform` hosts reusable infrastructure, `internal/queue` is where queue behavior will live, and `db/queue` holds its handwritten SQL. Observability configuration lives in `deploy/observability`.

## Start locally

Use Go 1.27.2 and Docker Compose on Linux. sqlc v1.31.1 is needed to regenerate queries. Goose is embedded in the Go binary, and the standalone Goose CLI is optional.

```sh
cp .env.example .env
make infra-up
make migrate
make run
```

GoQ loads `.env` from the working directory with godotenv. Existing environment variables take precedence. To select a different file for the Go process, run `make migrate ENV_FILE=./config/dev.env` and `make run ENV_FILE=./config/dev.env`. For direct invocation, use `GOQ_ENV_FILE=./config/dev.env go run ./cmd/goq`.

| Surface    | Address                       |
| ---------- | ----------------------------- |
| Liveness   | http://127.0.0.1:8080/healthz |
| Readiness  | http://127.0.0.1:8080/readyz  |
| Metrics    | http://127.0.0.1:8080/metrics |
| Prometheus | http://127.0.0.1:9090         |
| Grafana    | http://127.0.0.1:3000         |
| Jaeger     | http://127.0.0.1:16686        |

Make a request to `/readyz` to exercise PostgreSQL and configured Redis. Its `X-Request-ID` also appears in the JSON request log and trace. In Jaeger, search service `goq`. Grafana starts with `admin` / `admin` and has a GoQ Overview dashboard plus Prometheus and Jaeger data sources.

- [Start here](docs/GoQ%20Start%20Here.md)
- [Architecture and local runbook](docs/GoQ%20Architecture%20and%20Runbook.md)
- [Implementation guide](docs/GoQ%20Implementation%20Guide.md)
- [Storage and worker design](docs/GoQ%20Storage%20and%20Worker%20Design.md)
- [Verification and references](docs/GoQ%20Verification%20and%20References.md)
- [Backlog](docs/GoQ%20Backlog.md)

Use `make generate` to refresh the sqlc bindings or `make check` to validate the scaffold. The check target requires the standalone Goose CLI.
