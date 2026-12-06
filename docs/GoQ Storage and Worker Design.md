# GoQ Storage and Worker Design

Apply these proposed rules through the issues in [[GoQ Backlog]]. First implement the producer, then the claim and acknowledgment transaction, then recovery.

## Job records and identifiers

| Field | Proposed rule |
| --- | --- |
| `id` | PostgreSQL `uuid`, generated with Google UUID in Go and carried through logs and request responses. |
| `queue`, `kind` | Nonempty bounded names. Allow implicit queue creation through enqueue for the first version. |
| `payload` | JSONB with an application-side size limit. Define validation per kind when implementing the handler registry. |
| `priority` | Bound to high, normal, or low. For equal priority, order by `run_at`, then a stable ID tie-breaker. |
| `status` | Use pending, running, completed, dead, and canceled if you adopt the transitions below. Enforce allowed values in PostgreSQL. |
| `run_at` | UTC `timestamptz`. An eligible job is pending and due. Use the database's time for eligibility and lease checks. |
| `idempotency_key` | Optional. Start with uniqueness by queue and key. Treat a missing key as NULL and keep keys for as long as the job is retained. |
| `lease_token`, `lease_expires_at` | Set when claiming and clear on leaving running. Generate a fresh token for each attempt. |
| Attempt history | Record attempt number, start and end times, outcome, lease token, and a bounded, sanitized error summary. Add this as worker behavior arrives. |

Build the claim predicate before choosing indexes. Start by measuring a partial index over pending rows and a separate running lease-expiry index, then use `EXPLAIN (ANALYZE, BUFFERS)` on representative data. Strict priority can starve low-priority work, so document that behavior and add fairness only with a measurable policy.

## Idempotent insert

Back the key with a unique database constraint. Use `INSERT ... ON CONFLICT DO NOTHING RETURNING ...` to determine whether the insert won. If another insert won, fetch the existing row in a subsequent statement and compare normalized request identity. At PostgreSQL's default Read Committed isolation, that second statement gets a fresh snapshot. If you choose another isolation level, handle visibility and serialization retry explicitly. Never decide uniqueness using a read-before-write alone.

## State transitions

| Current | Event | Next |
| --- | --- | --- |
| Pending and due | Claim with a new lease | Running |
| Pending | Cancellation | Canceled |
| Running with active lease | Handler succeeds | Completed |
| Running | Retryable failure or expired lease, budget available | Pending at a future `run_at` |
| Running | Permanent error or exhausted retry budget | Dead |
| Running | Cancellation requested | Mark cancellation; finish as canceled on acknowledgment or lease recovery |
| Dead | Operator explicitly requeues | Pending, with history retained |

Use `failed` for failed attempts in history. Expose the latest failed attempt in job status. If you need a separate job-level `failed` state, define the exact operator action that leads there and how it differs from dead before exposing it. Persist a cancellation request separately while a handler is running. Make success conditional on both an active lease and no cancellation request. A conditional transition affecting zero rows means the caller no longer owns the transition or another actor already changed the row.

## Claim, heartbeat, and acknowledgment

1. In one transaction, select a due job with `FOR UPDATE SKIP LOCKED` and update it to running, creating its attempt record. Commit before invoking the handler.
2. Heartbeat using job ID, lease token, running status, and expiry guards. Use a heartbeat interval below the lease duration and test what happens when updates are delayed.
3. Acknowledge success or failure with the same ownership guard. Update the attempt and job together.
4. Recover expired leases with a bounded batch. Guard the update with the observed token and expiry, and account for retries in the same transaction. An expired owner cannot extend its lease or acknowledge a newer attempt.

Delivery is at least once. If a handler performs a side effect and crashes before acknowledgment, a new attempt may repeat the side effect. Use the stable job ID as the downstream idempotency key where possible. Use an outbox when the side effect can be staged in the same transaction as application state.

## Retry and DLQ

`max_retries` counts retries after the initial run. For a retryable failure with retry budget available, choose a random delay between zero and the capped exponential ceiling. Persist the resulting `run_at` once. Clamp before multiplying or shifting to avoid duration overflow. Provide a deterministic random source in tests.

Use dead status as the first DLQ. Requeue only a dead row, once per operator request, through a guarded update. Keep the job ID and history. Define how manual requeue resets the retry budget separately from the monotonic attempt number so old attempts remain auditable. Paginate dead jobs in stable order. Return payload data only through an authorized, intentional choice.

## PostgreSQL and Redis boundaries

PostgreSQL owns all job, attempt, lease, schedule and DLQ state. Redis can hold ephemeral rate limits or cache entries. A temporary Redis outage should have an explicit behavior for any future producer or worker feature that depends on it. Keep worker correctness testable with PostgreSQL alone.
