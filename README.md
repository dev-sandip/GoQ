# GoQ

GoQ is a Go scaffold for building a PostgreSQL-backed job queue. It includes infrastructure, authentication, generated query bindings, migration wiring, and an observable HTTP server. The current repository has no queue schema, job endpoints, scheduler, or worker runtime.

The layout follows the Payments project. `cmd/goq` wires dependencies, `internal/platform` hosts reusable infrastructure, `internal/queue` is where queue behavior will live, and `db/queue` holds its handwritten SQL. Auth lives in `internal/auth` with queries in `db/auth`. Both features use the migrations in `db/migrations`. Observability configuration lives in `deploy/observability`.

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

## Commit messages

Enable the repository's commit hook once per clone.

```sh
git config --local core.hooksPath .githooks
```

Use a Conventional Commit subject such as `feat(auth): add session tracing` or `fix: handle expired sessions`. Scope is optional. Add `!` before the colon for a breaking change, as in `feat(api)!: remove the legacy endpoint`. The hook also accepts Git's usual merge, revert, and autosquash subjects.

## Authentication

Apply migrations with `make migrate` before starting the API. Registration takes `name`, `email`, and `password` as JSON and always assigns the `user` role. Email addresses are normalized to lowercase and must be unique. Passwords have a minimum of 15 characters and a maximum of 1,024 bytes.

| Method and route | Behavior |
| --- | --- |
| `POST /v1/auth/register` | Returns the new profile with UUID, name, email, role and creation time. |
| `POST /v1/auth/login` | Accepts email and password. Returns `token`, `expires_at`, and the user profile. |
| `GET /v1/auth/me` | Returns the current profile with an `Authorization: Bearer <token>` header. |
| `POST /v1/auth/logout` | Revokes the current bearer token. |
| `GET /v1/admin/users/{id}` | Returns a profile to an authenticated admin. Regular users receive 403. |

To provision an admin, provide `GOQ_ADMIN_NAME`, `GOQ_ADMIN_EMAIL`, and `GOQ_ADMIN_PASSWORD` in an operator-controlled env file that includes `DATABASE_URL`. Run `make create-admin ENV_FILE=/path/to/admin.env`. Use a fresh email address. The command rejects an existing account and leaves its role intact.

Passwords use salted Argon2id. Sessions expire after 24 hours. PostgreSQL stores session digests and checks the current account role on authenticated requests. Use HTTPS if serving the API beyond localhost.

- [OWASP password storage guidance](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)
- [OWASP session management guidance](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)
