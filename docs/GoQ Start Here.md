# GoQ Start Here

Start with [DEV-25 · Define the queue domain and migration](https://linear.app/dev-sandip/issue/DEV-25/goq-01-define-the-queue-domain-and-migration). Build one vertical slice at a time and use the issue's acceptance criteria as the exit condition.

The current repository is an infrastructure scaffold. PostgreSQL, Redis, pgx, sqlc, Goose, request IDs, health probes, Prometheus, Grafana, Jaeger, and CI are already wired. You will implement queue behavior in `internal/queue` and SQL under `db/queue`.

| When you need to… | Read |
| --- | --- |
| Start the stack, locate packages, or diagnose readiness | [[GoQ Architecture and Runbook]] |
| Decide what to build next and where each change belongs | [[GoQ Implementation Guide]] |
| Design tables, transactions, timeouts, or retries | [[GoQ Storage and Worker Design]] |
| Verify a feature, rehearse recovery, or find upstream documentation | [[GoQ Verification and References]] |
| Open a task in Linear or GitHub and check its prerequisites | [[GoQ Backlog]] |

## Working sequence

1. Fetch `main`, start the infrastructure, and run `make check` before changing code.
2. Pick the first unblocked task. Use a branch name with its current Linear issue ID, for example `dev-25-queue-schema`.
3. Write the behavior and one failure case in the issue before coding. For queue state changes, identify the transaction boundary and who can perform the transition.
4. Implement and test the smallest usable slice. Run `make generate` when changing SQL, review the generated diff, and run `make check`. Use real PostgreSQL for locking, lease, and uniqueness behavior.
5. Open a PR with the issue ID in the title or `Fixes DEV-25` in the description, and include the verification output. Update these notes when the implementation differs from the proposed design.

The [Linear project](https://linear.app/dev-sandip/project/goq-d45baddf7fee) holds the milestone order and blocking relationships. The [GitHub repository](https://github.com/dev-sandip/GoQ) holds the source and mirrored issues. The [CI workflow](https://github.com/dev-sandip/GoQ/actions/workflows/ci.yml) runs on pushes and pull requests.
