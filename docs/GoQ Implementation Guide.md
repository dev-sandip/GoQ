# GoQ Implementation Guide

Use [[GoQ Start Here]] to begin or [[GoQ Backlog]] to open the actual tasks. The contracts below are proposed starting points for your implementation.

## 1. Ship a producer end to end

**Issues** DEV-25 through DEV-27.

1. Add `db/queue/migrations/00002_create_jobs.sql`. Start with one `jobs` table with a Google UUID-compatible ID, queue name, job kind, JSONB payload, status, priority, idempotency key, `run_at` and creation timestamp. Choose constraints and indexes from [[GoQ Storage and Worker Design]]. Keep the existing baseline migration intact.
2. Add focused sqlc statements under `db/queue/queries` for insertion and lookup. Run `make generate`. Keep generated structs within the PostgreSQL adapter and map them to queue-domain types returning `uuid.UUID`.
3. In `internal/queue/service.go`, validate queue, kind, priority, payload size, retry limit if exposed, and the scheduled time. Apply defaults in one place. Define a small store interface from the service's needs and implement it in `internal/queue/store.go`.
4. Add the HTTP handler in `internal/queue/http.go`. Wire it in `cmd/goq` using constructor arguments and register the routes under the existing HTTP request ID and telemetry middleware. If a handler needs access to the mux, expose an explicit registration point for the queue handler. Decode using `encoding/json/v2`; use `jsontext.Value` to carry raw JSON and bound body size with `http.MaxBytesReader`.
5. Start with `POST /v1/jobs` and `GET /v1/jobs/{id}`. Return `201` for a new job, `200` for a matching replay, `409` for a reused key with a different request, and `404` for an unknown job. Decide and document the response for invalid IDs and inputs.
6. Demonstrate that immediate and delayed jobs can be created and queried, and that two simultaneous calls with the same key result in one row. Compare the normalized semantic request on idempotent replay. When `run_at` is omitted, include an “immediate” marker in that comparison so server timestamps do not turn identical replays into conflicts.

## 2. Make one worker correct before increasing concurrency

**Issues** DEV-28 through DEV-30.

Implement `Claim` and `Acknowledge` against PostgreSQL. In one short transaction, claim a due job and persist a fresh lease token and expiry. Read the job, commit, then run the handler. Apply completion only if the same token still owns an unexpired lease.

Add a handler registry keyed by job kind and one deterministic example handler. Then run two independent workers against the same PostgreSQL instance. Confirm that only one worker holds a valid lease for a job at a time and that a stale token cannot update the job.

Extend this with periodic heartbeats and a reaper for expired leases. Reaping and worker failure should share the failure transition that schedules a retry or dead-letters the job. Keep the worker's transport and persistence dependencies explicit so you can test it with a fake clock, an injected handler, and real PostgreSQL separately.

Build the concurrency loop around available handler slots. Stop polling on shutdown, allow in-flight handlers time to finish, and keep renewing their leases during the drain. If the drain deadline expires, cancel handler contexts and allow unfinished leases to expire.

## 3. Handle unsuccessful attempts

**Issues** DEV-31 through DEV-33.

Add attempt history, capped exponential backoff with jitter, and a durable next-run timestamp. Test zero retries and permanent errors. Treat an expired lease as a failed attempt using the same retry budget. Add dead-letter inspection and a guarded requeue that preserves job identity and attempt history.

Add job execution timeouts and a cancellation request for both pending and running jobs. A running handler must observe context cancellation. Decide what completion sees when cancellation wins the database race. Use [[GoQ Storage and Worker Design]] for the proposed transitions and [[GoQ Verification and References]] for the race cases.

## 4. Make it operable and demoable

**Issues** DEV-34 through DEV-37.

- Wrap handler calls with logging, tracing, metrics, and optional authorization middleware. Keep authentication at the API boundary and tenant identity in trusted context.
- Add worker metrics for queue wait, execution latency, outcomes, retries, ready depth and oldest ready age. Instrument committed transitions, document process-local counter limitations, and avoid job IDs and payloads in metric labels.
- Add an inspection CLI that uses a narrow service or API boundary. Paginate job lists and DLQ inspection, redact payloads by default, and give requeue a clear exit status and bounded access.
- Run the documented crash recovery demo with two worker processes. Add the worker dashboard panels and capture what healthy, retrying, and stalled queues look like.

## 5. Add one extension at a time

**Issues** DEV-38 through DEV-43.

| Extension | First implementation |
| --- | --- |
| Progress | Store an attempt-scoped progress value and update it with the active lease token. Choose what is reported after a retry starts. |
| Rate limiting | Decide queue versus job-kind scope. Add a shared quota in Redis only if multiple workers must coordinate on it. Define behavior when Redis is down. |
| Recurring jobs | Persist schedule, timezone and last occurrence. Use an occurrence uniqueness key so multiple scheduler instances converge. Decide catch-up and daylight-saving behavior. |
| Payload encryption | Use authenticated encryption at the adapter boundary. Persist a key version, support key rotation, and decide how payload search or inspection behaves. |
| Tenant isolation | Derive tenant identity from authentication. Scope all data access paths, claims, unique constraints and Redis keys. Test cross-tenant access. |
| Extension contracts | Extract interfaces once the working PostgreSQL implementation exposes the required semantics. Build a reusable contract test for claims, acknowledgments and serialization. |

Close each issue after its acceptance checks and the focused regression cases pass. Successful CI covers the scaffold checks. Add worker and database integration coverage as you introduce behavior.
