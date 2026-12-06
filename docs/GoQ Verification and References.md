# GoQ Verification and References

Start at [[GoQ Start Here]]. Use [[GoQ Architecture and Runbook]] for setup and [[GoQ Storage and Worker Design]] for invariants.

## Checks you can run now

```sh
make check
make generate
git diff --exit-code -- internal/queue/queuedb internal/auth/authdb

curl --fail-with-body -i http://127.0.0.1:8080/healthz
curl --fail-with-body -i \
  -H 'X-Request-ID: d9041910-d65a-4aba-bc64-a2a4a54dec01' \
  http://127.0.0.1:8080/readyz
curl --fail-with-body -sS http://127.0.0.1:8080/metrics
```

Run the generated-code diff on a clean baseline or after staging the intended generated changes. Check that readiness returns the supplied request ID, then find it in the JSON logs and Jaeger. Grafana should show the API scrape and the request once Prometheus has collected it. The existing CI workflow runs `make check` and verifies generated bindings on pushes and pull requests.

## Add coverage alongside each slice

| Behavior | Test shape | Expected result |
| --- | --- | --- |
| Input validation, priority, retry limits | Go unit tests with table-driven cases | Defaults are deterministic and invalid fields get stable errors. |
| HTTP contracts | `httptest` with a fake queue service | Status, JSON shape, and request ID match the contract. |
| Migration | Run Goose against an empty PostgreSQL database and an upgraded disposable one | New and existing databases reach the same target schema. |
| Idempotency | Two clients enqueue the same key concurrently with real PostgreSQL | One row, deterministic replay response, conflict for a different payload. |
| Delayed execution | Insert a future job and an already-due job | Only the due job can be claimed. |
| Claim competition | Run independent claims with two pool connections and a synchronization barrier | One active lease; other eligible rows remain claimable. |
| Heartbeat and recovery | Let one lease expire, claim it with another worker, then send the first token | A stale heartbeat and acknowledgment update zero rows. Test retry/dead handling in the recovery path. |
| Timeout and shutdown | Use a context-aware test handler and a controlled drain deadline | The handler sees cancellation; new claims stop; remaining leases recover. |
| Cancellation race | Run completion and cancellation in distinct connections | One durable outcome and consistent attempt history. |
| Retries and DLQ | Inject deterministic time and jitter and test concurrent manual requeue | Attempt limits and delay bounds hold. One runnable job is requeued and history remains. |
| At-least-once effects | Terminate a worker after its effect but before acknowledgment | Recovery repeats the attempt. The downstream idempotency mechanism prevents a duplicate effect. |
| Observability | Run success, failure, and scheduled work in the local stack | Logs carry identifiers, spans show attempts, and metrics reflect committed outcomes. |

For database concurrency tests, use a disposable database and explicit synchronization instead of arbitrary sleeps. Use deterministic timestamps or an injectable clock for timing logic. Check the final rows and attempt history as well as the result a function returns.

## Recovery demo after DEV-37

1. Run the API and two worker processes against the same database. Enqueue a successful job, a future job, a transient failure and a permanent failure.
2. Show that the future job is untouched until it becomes due. Record job and attempt IDs.
3. Stop one worker abruptly while it owns a lease. After expiry, confirm that the second worker starts a fresh attempt and the old lease token cannot write.
4. Observe the transient failure reschedule with a future due timestamp. Observe the permanent failure appear in the DLQ.
5. Requeue the dead job once. Show that the ID is the same, history is intact, and there is only one new runnable job.
6. Correlate events with request and attempt logs, Grafana worker panels, and Jaeger spans. Capture enough output to reproduce the demo without publishing payloads or secrets.

## Reference shelf

| Topic | Read while implementing |
| --- | --- |
| PostgreSQL row locking | [SELECT locking clauses and SKIP LOCKED](https://www.postgresql.org/docs/17/sql-select.html#SQL-FOR-UPDATE-SHARE) |
| PostgreSQL idempotency and transaction visibility | [INSERT and ON CONFLICT](https://www.postgresql.org/docs/17/sql-insert.html), [Read Committed](https://www.postgresql.org/docs/17/transaction-iso.html#XACT-READ-COMMITTED) |
| Claim and lease indexes | [Partial indexes](https://www.postgresql.org/docs/17/indexes-partial.html), [Using EXPLAIN](https://www.postgresql.org/docs/17/using-explain.html) |
| Query generation and driver types | [sqlc with pgx](https://docs.sqlc.dev/en/latest/guides/using-go-and-pgx.html), [Google UUID](https://pkg.go.dev/github.com/google/uuid) |
| Embedded migrations | [Goose SQL annotations](https://pressly.github.io/goose/documentation/annotations/), [Goose CLI commands](https://pressly.github.io/goose/documentation/cli-commands/) |
| HTTP decoding and handler cancellation | [encoding/json/v2](https://pkg.go.dev/encoding/json/v2), [net/http](https://pkg.go.dev/net/http), [context](https://pkg.go.dev/context) |
| Tracing and service debugging | [OpenTelemetry Go exporters](https://opentelemetry.io/docs/languages/go/exporters/), [Jaeger deployment](https://www.jaegertracing.io/docs/2.23/deployment/) |
| Metrics | [Prometheus instrumentation practices](https://prometheus.io/docs/practices/instrumentation/), [Histograms and summaries](https://prometheus.io/docs/practices/histograms/) |
| Pull request and issue links | [Linear GitHub integration](https://linear.app/docs/github#linking-linear-issues-to-github-prs), [GoQ GitHub Actions](https://github.com/dev-sandip/GoQ/actions/workflows/ci.yml) |
