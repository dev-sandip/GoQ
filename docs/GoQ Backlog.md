# GoQ Backlog

Start at [[GoQ Start Here]]. Use [[GoQ Implementation Guide]] for design context and [[GoQ Architecture and Runbook]] for scaffold setup. Planned IDs below refer to this guide. Live Linear issue IDs are assigned by the destination team.

The [GoQ project in Linear](https://linear.app/dev-sandip/project/goq-d45baddf7fee) is the live backlog. It contains the Core, Delivery, Operations and Enhancements milestones, with priorities, acceptance criteria and blocking links. The CSV beside this note is the original planning snapshot. Open the Linear issue for the live status and prerequisites.

## GOQ-01 Define the queue domain and migration

[Linear issue DEV-25](https://linear.app/dev-sandip/issue/DEV-25/goq-01-define-the-queue-domain-and-migration) · [GitHub issue #2](https://github.com/dev-sandip/GoQ/issues/2)

**Milestone** Core · **Depends on** Scaffold

Write the jobs migration, choose state semantics (including failed and cancellation), use Google UUIDs, and add queue, priority and timing fields.

**Done when** Fresh and upgraded PostgreSQL databases accept the migration. Constraints reject invalid status or priority and generated UUIDs use the expected Go types.

## GOQ-02 Implement enqueue, named queues and priority

[Linear issue DEV-26](https://linear.app/dev-sandip/issue/DEV-26/goq-02-implement-enqueue-named-queues-and-priority) · [GitHub issue #3](https://github.com/dev-sandip/GoQ/issues/3)

**Milestone** Core · **Depends on** GOQ-01

Implement the producer service and HTTP enqueue route. Default to normal, support high and low, and persist due time for delayed jobs.

**Done when** Enqueue returns the persisted UUID. Independent queue names, default priority and future timestamps survive a restart.

## GOQ-03 Guarantee idempotent enqueue and expose job status

[Linear issue DEV-27](https://linear.app/dev-sandip/issue/DEV-27/goq-03-guarantee-idempotent-enqueue-and-expose-job-status) · [GitHub issue #4](https://github.com/dev-sandip/GoQ/issues/4)

**Milestone** Core · **Depends on** GOQ-02

Scope keys by queue, enforce uniqueness in PostgreSQL, and define how a replay with different job data is handled. Add a status read by UUID.

**Done when** Concurrent identical requests converge on one row. Different queues can reuse a key and status responses match stored state.

## GOQ-04 Claim due jobs and acknowledge with lease ownership

[Linear issue DEV-28](https://linear.app/dev-sandip/issue/DEV-28/goq-04-claim-due-jobs-and-acknowledge-with-lease-ownership) · [GitHub issue #5](https://github.com/dev-sandip/GoQ/issues/5)

**Milestone** Delivery · **Depends on** GOQ-01, GOQ-02

Claim with a short transaction and SKIP LOCKED. Issue a lease UUID and fence acknowledgment. Order jobs by priority and deterministic tie breakers, and document starvation behavior.

**Done when** Two workers cannot claim the same active lease. Future jobs stay pending and a stale token cannot acknowledge an active lease.

## GOQ-05 Add heartbeats and expired-lease recovery

[Linear issue DEV-29](https://linear.app/dev-sandip/issue/DEV-29/goq-05-add-heartbeats-and-expired-lease-recovery) · [GitHub issue #6](https://github.com/dev-sandip/GoQ/issues/6)

**Milestone** Delivery · **Depends on** GOQ-04

Extend valid leases while a handler runs. Recover abandoned attempts under a transaction and document at-least-once side effects.

**Done when** Kill a worker during an attempt and observe redelivery after expiry. A stale heartbeat cannot extend a new lease.

## GOQ-06 Implement the concurrent worker and graceful drain

[Linear issue DEV-30](https://linear.app/dev-sandip/issue/DEV-30/goq-06-implement-the-concurrent-worker-and-graceful-drain) · [GitHub issue #7](https://github.com/dev-sandip/GoQ/issues/7)

**Milestone** Delivery · **Depends on** GOQ-04, GOQ-05

Add a handler registry, bounded concurrency, context-aware polling and a shutdown drain period.

**Done when** Configured concurrency is respected. SIGTERM stops new claims and allows bounded completion of in-flight work.

## GOQ-07 Add configurable retries with exponential backoff and jitter

[Linear issue DEV-31](https://linear.app/dev-sandip/issue/DEV-31/goq-07-add-configurable-retries-with-exponential-backoff-and-jitter) · [GitHub issue #8](https://github.com/dev-sandip/GoQ/issues/8)

**Milestone** Delivery · **Depends on** GOQ-04, GOQ-05

Persist attempt history and compute a bounded jittered backoff. Define retry limits and explicit permanent failures.

**Done when** Zero retries produces one attempt. Retry times persist across restarts, and maximum age or delay behavior is documented.

## GOQ-08 Add a dead-letter queue and manual retry

[Linear issue DEV-32](https://linear.app/dev-sandip/issue/DEV-32/goq-08-add-a-dead-letter-queue-and-manual-retry) · [GitHub issue #9](https://github.com/dev-sandip/GoQ/issues/9)

**Milestone** Operations · **Depends on** GOQ-07

Use dead status as the initial DLQ. Add a paginated listing and guarded manual requeue that retains history.

**Done when** An exhausted job is visible in the DLQ. Concurrent requeue requests create only one runnable job and history stays intact.

## GOQ-09 Support job timeouts and cancellation

[Linear issue DEV-33](https://linear.app/dev-sandip/issue/DEV-33/goq-09-support-job-timeouts-and-cancellation) · [GitHub issue #10](https://github.com/dev-sandip/GoQ/issues/10)

**Milestone** Delivery · **Depends on** GOQ-05, GOQ-06

Put the deadline in the handler context and define cancellation for pending and active jobs, including race rules with acknowledgment.

**Done when** Pending jobs cannot be claimed after cancellation. A cooperative handler sees timeout and cancellation, and stale completion cannot override terminal state.

## GOQ-10 Add worker middleware and authorization hooks

[Linear issue DEV-34](https://linear.app/dev-sandip/issue/DEV-34/goq-10-add-worker-middleware-and-authorization-hooks) · [GitHub issue #11](https://github.com/dev-sandip/GoQ/issues/11)

**Milestone** Operations · **Depends on** GOQ-06

Support composable handler wrappers for logging, tracing, metrics and application-specific authorization. Design API auth for job and operator routes.

**Done when** Middleware order and error propagation are tested. Unauthorized clients cannot use operator actions or read restricted payloads.

## GOQ-11 Instrument queue and worker telemetry

[Linear issue DEV-35](https://linear.app/dev-sandip/issue/DEV-35/goq-11-instrument-queue-and-worker-telemetry) · [GitHub issue #12](https://github.com/dev-sandip/GoQ/issues/12)

**Milestone** Operations · **Depends on** GOQ-06, GOQ-07, GOQ-08

Add queue depth by bounded labels, oldest ready age, success and failure counters, retry count, runtime and queue-wait histograms. Add worker panels and correlate job attempts with traces.

**Done when** Run successful, failing and retried jobs. Grafana shows their counters and latency, and worker spans can be found from structured logs.

## GOQ-12 Build the queue and DLQ inspection CLI

[Linear issue DEV-36](https://linear.app/dev-sandip/issue/DEV-36/goq-12-build-the-queue-and-dlq-inspection-cli) · [GitHub issue #13](https://github.com/dev-sandip/GoQ/issues/13)

**Milestone** Operations · **Depends on** GOQ-03, GOQ-08

Add queue list/depth, job status, dead-job listing and controlled requeue. Support pagination and clear exit statuses.

**Done when** An operator can diagnose and requeue a dead job without SQL. Payload is excluded by default.

## GOQ-13 Ship example workers and run a crash recovery demo

[Linear issue DEV-37](https://linear.app/dev-sandip/issue/DEV-37/goq-13-ship-example-workers-and-run-a-crash-recovery-demo) · [GitHub issue #14](https://github.com/dev-sandip/GoQ/issues/14)

**Milestone** Operations · **Depends on** GOQ-08, GOQ-11, GOQ-12

Supply deterministic success and transient-failure handlers, integration checks and instructions for running multiple local workers.

**Done when** The walkthrough demonstrates scheduling, retry, DLQ inspection, manual requeue and process-loss recovery.

## GOQ-14 Add job progress reporting

[Linear issue DEV-38](https://linear.app/dev-sandip/issue/DEV-38/goq-14-add-job-progress-reporting) · [GitHub issue #15](https://github.com/dev-sandip/GoQ/issues/15)

**Milestone** Enhancements · **Depends on** GOQ-05

Persist bounded progress with a lease token and document cadence, progress semantics, and retention.

**Done when** Updates from a stale worker are rejected and the status API shows the current attempt’s progress.

## GOQ-15 Add per-queue or per-kind rate limiting

[Linear issue DEV-39](https://linear.app/dev-sandip/issue/DEV-39/goq-15-add-per-queue-or-per-kind-rate-limiting) · [GitHub issue #16](https://github.com/dev-sandip/GoQ/issues/16)

**Milestone** Enhancements · **Depends on** GOQ-06

Choose scope and token-bucket semantics. Evaluate Redis for shared quota and define behavior when it is unavailable.

**Done when** Two worker replicas respect the configured shared rate and unrelated queues keep making progress.

## GOQ-16 Add cron-style recurring jobs

[Linear issue DEV-40](https://linear.app/dev-sandip/issue/DEV-40/goq-16-add-cron-style-recurring-jobs) · [GitHub issue #17](https://github.com/dev-sandip/GoQ/issues/17)

**Milestone** Enhancements · **Depends on** GOQ-03, GOQ-04

Store schedules and timezone, define missed-run behavior, and deduplicate executions by schedule and occurrence.

**Done when** Concurrent scheduler replicas create one job per occurrence. Tests cover restart and daylight-saving behavior.

## GOQ-17 Add optional payload encryption

[Linear issue DEV-41](https://linear.app/dev-sandip/issue/DEV-41/goq-17-add-optional-payload-encryption) · [GitHub issue #18](https://github.com/dev-sandip/GoQ/issues/18)

**Milestone** Enhancements · **Depends on** GOQ-02

Define authenticated encryption, key IDs, rotation and safe decryption errors. Encrypt at the serialization boundary.

**Done when** Old payloads decrypt during rotation, modified ciphertext is rejected, and logs omit secrets.

## GOQ-18 Add tenant queue isolation

[Linear issue DEV-42](https://linear.app/dev-sandip/issue/DEV-42/goq-18-add-tenant-queue-isolation) · [GitHub issue #19](https://github.com/dev-sandip/GoQ/issues/19)

**Milestone** Enhancements · **Depends on** GOQ-03, GOQ-08, GOQ-10

Derive tenant scope from authenticated context and carry it through constraints, job reads, claims, requeue and Redis keys.

**Done when** Same queue and key may exist for two tenants. Cross-tenant reads, claims and operator actions are rejected.

## GOQ-19 Publish extension contracts for storage and serializers

[Linear issue DEV-43](https://linear.app/dev-sandip/issue/DEV-43/goq-19-publish-extension-contracts-for-storage-and-serializers) · [GitHub issue #20](https://github.com/dev-sandip/GoQ/issues/20)

**Milestone** Enhancements · **Depends on** GOQ-04, GOQ-06

Define consumer-owned interfaces for enqueue, claim, acknowledgment and serialization after the first working slice. Document transaction and lease semantics and build a shared contract test suite.

**Done when** The PostgreSQL adapter satisfies the contract. A test store and serializer can be injected without involving the HTTP server.
