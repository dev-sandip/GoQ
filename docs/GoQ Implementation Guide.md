# GoQ Implementation Guide

The scaffold gives you connections, startup, migrations, code generation, and telemetry. Start with [[GoQ Backlog#GOQ-01 Define the queue domain and migration|GOQ-01]]. Every ticket in [[GoQ Backlog]] has a completion check that can also serve as a test plan.

## 1. Establish the queue contract

Create your first feature code in `internal/queue` and put new SQL under `db/queue`. Regenerate the PostgreSQL bindings with `make generate`. Model a job with a UUID, queue name, type, payload, priority, status and timestamps. Let named queues share a table initially. Decide if a queue is created implicitly on the first enqueue or separately through administration. Use a database-generated or caller-generated UUID consistently, with a unique database constraint either way.

Suggested graph is pending → running → completed; a retryable failure goes running → pending with a new due time; permanent failure goes running → dead. Use failed for a clearly defined terminal outcome or persist it in attempt history and expose that history in status responses. A dead job can be manually moved back to pending. Decide whether cancellation adds a separate state or is represented by a cancellation timestamp and a terminal status. Record who requested cancellation and who requeued a dead job when access controls are available.

## 2. Add the producer path

Start with one transactional enqueue and a status read. Store a time zone-aware `run_at` timestamp in UTC. Immediate jobs have `run_at <= now()`. Index by queue and scheduling/priority fields as dictated by the claim query. Use a uniqueness constraint scoped to queue plus idempotency key, and later extend that scope to tenants if needed. Decide how long keys live and how same-key requests with different payloads are reported. Test concurrent enqueues before shipping a retrying client.

## 3. Implement one worker safely

Use a short PostgreSQL transaction with `FOR UPDATE SKIP LOCKED` to choose a due job and atomically mark it running with a fresh UUID lease token and expiry. Commit before calling application code. Guard acknowledgment, heartbeat, progress updates, and failure transitions with the job ID and current lease token. A reaper can later recover expired leases using a guarded update. Test against PostgreSQL using two independent connections so stale ownership and lock timing are exercised.

At-least-once delivery means a handler may perform a side effect and then lose its lease before acknowledgment. Give handlers a stable job ID and document how to make side effects idempotent. For writes to another system, use that system’s idempotency key or a transactional outbox where appropriate.

## 4. Build the worker lifecycle

Use cancellation-aware handlers, receiver-side concurrency limits, a configurable heartbeat interval shorter than the lease, and a bounded shutdown period. Stop claiming work when shutdown begins. Let in-flight work finish within the drain period and let interrupted leases expire if the process exits. For timeouts and running-job cancellation, use context and explicit state transitions. A handler must cooperate with cancellation and can still leave external effects behind. Define which outcome wins when cancellation and completion race.

## 5. Add retries, DLQ and inspection

Define maximum retries as attempts after the initial run and test the boundary with zero retries. Use a bounded exponential delay with jitter, e.g. sample uniformly between zero and the capped exponential duration. Persist the selected next run time so worker restarts do not recalculate it. Keep the attempt error summary and time in durable storage. A same-table DLQ using `dead` status keeps dead-lettering atomic. Manual retry should preserve job identity and history, update status with an ownership/state guard, and document retry-counter behavior.

Build inspection via a CLI first. Bound and paginate queue lists, job status and DLQ results. Redact payload by default and add access control before exposing destructive or sensitive operations. Add worker metrics based on events committed to PostgreSQL, and separate queue wait duration from handler duration. Observe queue depth and ready age without using a job ID as a label.

## 6. Add optional capabilities deliberately

Add progress and rate limits after lease ownership is stable. Design cron scheduling so multiple replicas cannot enqueue the same occurrence twice. Determine timezone and missed-run policy before implementing cron. Design encryption around authenticated payloads and key rotation. Make tenant identity come from authenticated context and scope every query and unique constraint accordingly. Use a real second serializer or store only after a narrow contract is established and integration tests can be reused.

The operations milestones should leave the project demoable through a simple worker, a one-command infrastructure setup, a documented failure and recovery example, and Grafana panels that show the worker’s activity.
