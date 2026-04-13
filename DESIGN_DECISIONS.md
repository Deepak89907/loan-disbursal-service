# Design Decisions

## Architecture

### Layered Architecture (Controller → Service → Repository → Model)

The codebase follows a clean layered architecture with dependency injection throughout. Controllers handle HTTP concerns, services contain business logic, and repositories abstract database access. This separation allows unit testing each layer independently — services are tested with a real SQLite database (not mocks), giving high confidence that SQL queries and transaction behavior work correctly.

**Rejected alternative:** Using a single handler function per endpoint with inline SQL. While simpler for small projects, this approach becomes untestable and rigid as business logic grows.

### GORM as ORM

GORM was chosen for rapid development and built-in support for transactions, `SELECT FOR UPDATE` locking, and auto-migration during development. The struct tags make schema intentions declarative and co-located with the Go types.

**Trade-off:** GORM adds overhead versus raw SQL and can generate suboptimal queries. For a production system at scale, critical queries (like the worker's batch polling) would benefit from hand-tuned SQL.

## Reliability Engineering

### Exactly-Once Disbursement Semantics

Preventing double disbursement is the most critical requirement. The system uses a multi-layered defense:

1. **`loan_id` unique index** — Database-enforced uniqueness prevents duplicate rows even under concurrent inserts.
2. **Idempotency table** — A separate `idempotency_keys` table tracks the `loan_id → disbursement_id` mapping, created atomically within the same transaction as the disbursement.
3. **Concurrent duplicate resolution** — If a unique constraint violation occurs during a race, the service looks up the existing record and returns it instead of failing.
4. **In-memory lock** — `DisbursementLockManager` uses `sync.Mutex` per disbursement ID to prevent goroutine-level races before opening a DB transaction.
5. **DB-level row lock** — `SELECT FOR UPDATE` within a transaction prevents cross-instance races on the same disbursement.

**Limitation:** The in-memory lock only works within a single process. For multi-instance deployments, the `SELECT FOR UPDATE` provides safety, but a distributed lock (Redis-based) would reduce unnecessary DB contention. Redis is initialized but intentionally not wired into the lock path — this is a conscious scope decision for the exercise.

### Balance Hold Pattern

Rather than immediately deducting the customer's balance, the system uses a two-phase approach:

1. **Hold** — On processing, the amount is moved to `held_amount` (within the same transaction as the status change to `processing`).
2. **Commit** — On success, both `balance` and `held_amount` are decremented.
3. **Rollback** — On failure (temporary or permanent), `held_amount` is released back.

This prevents a situation where a timeout leaves the balance deducted but the payment in an unknown state. The reconciliation handler can resolve such cases later.

### Status Machine

Disbursements follow a strict state machine:

```
created → processing → success
                     → failed
                     → unknown → (resolved by worker/reconciliation)
                     → retrying → processing (cycle)
```

The `processing` status acts as a lock — the system refuses to process a disbursement that's already in `processing` state, preventing double-send even if the worker picks it up again.

## Payment Channel Simulation

### Per-Channel Behavior

Each channel (IMPS, NEFT, UPI) has a distinct profile matching the assignment specification:

| Channel | Success Rate | Simulated Latency | Timeout Rate |
|---------|-------------|-------------------|--------------|
| IMPS    | 94%         | 50-80ms           | 2%           |
| NEFT    | 99.5%       | 200-300ms         | 0.1%         |
| UPI     | 91%         | 40-60ms           | 3%           |

### Channel Selection Strategy

Channels are selected by highest success rate first, then lowest cost, filtered by:
- `is_active` flag (allows disabling channels)
- `max_limit >= amount` (enforces channel limits)
- Previously failed channels are excluded for the current disbursement

**Rejected alternative:** Round-robin or random selection. Cost optimization matters for a lending platform, and the success-rate-first approach minimizes retries.

### IFSC Validation and Duplicate Reference IDs

The mock gateway validates IFSC codes against the standard format (`^[A-Z]{4}0[A-Z0-9]{6}$`) and rejects invalid codes as permanent failures — these should not be retried. The gateway also tracks sent reference IDs in memory and rejects duplicates, simulating real bank behavior.

## Background Processing

### Worker Design

The `PaymentWorker` polls the database every 5 seconds for `created` and `retrying` disbursements. It uses exponential backoff (base delay × 2^retryCount) to avoid hammering channels after failures.

**Rejected alternative:** Event-driven processing via Kafka. While Kafka is initialized in the codebase, the polling approach was chosen because it's simpler to reason about, naturally idempotent, and doesn't require message broker availability for the system to function.

### Unknown Payment Resolution

When a gateway call times out (returns an error rather than a response), the disbursement is marked `unknown`. The worker periodically polls `CheckStatus` on these payments to resolve them, either confirming success or marking for retry.

## Reconciliation

The reconciliation endpoint accepts a JSON bank statement and compares each record against the system's payment attempts. On mismatch, it auto-corrects:

- **Bank says success, system says failed/unknown** → Mark as success, commit held balance
- **Bank says failed, system says success** → Mark as failed, reverse balance deduction

This handles the most dangerous scenario: a payment that succeeded at the bank but was recorded as failed in the system (potential duplicate disbursement on retry).

### T+1 Settlement Policy

Bank reconciliation files arrive on a T+1 basis (next business day). The API enforces this:

1. **`settlement_date` is required** — The reconciliation request must include a `settlement_date` in `YYYY-MM-DD` format, representing the day the transactions were settled.
2. **Must be before today** — The controller rejects requests where `settlement_date >= today`, enforcing the T+1 window.
3. **Attempt date filtering** — Payment attempts created after the settlement date's end-of-day are skipped, preventing reconciliation of transactions that weren't part of that settlement batch.

This ensures the system only reconciles transactions that the bank has actually had time to process and report on.

## Observability

### Prometheus Metrics

The service exposes a `/metrics` endpoint with:

- **`http_requests_total`** — Request count by method, path, status code
- **`http_request_duration_seconds`** — Request latency histogram
- **`disbursements_created_total`** — Total disbursement creations
- **`disbursements_processed_total`** — Processing outcomes by status and channel
- **`payment_attempts_total`** — Attempt outcomes by channel (success/failed/timeout)
- **`payment_gateway_duration_seconds`** — Gateway call latency by channel
- **`reconciliation_records_total`** — Reconciliation records by mismatch status
- **`worker_poll_cycles_total`** / **`worker_disbursements_picked_up_total`** — Worker health

### Grafana Dashboard

A pre-built Grafana dashboard JSON (`grafana/dashboard.json`) is included and can be imported directly into any Grafana instance connected to Prometheus. It provides:

- **Disbursement overview** — Total created, processed counts, active disbursements by status
- **Channel performance** — Payment attempts by channel/outcome, success rate per channel
- **Latency monitoring** — Gateway call latency (P50/P95/P99), HTTP request latency (P95)
- **Worker health** — Poll cycle count, disbursements picked up
- **HTTP traffic** — Request rate by path and status code
- **Reconciliation** — Records processed, mismatch rate

### Structured Logging

Every request gets a `PrefixedLogger` with `request_id`, `customer_id`, and `route_name`. All service-layer operations log with `disbursement_id` for traceability. Critical failures (balance hold/commit errors) are logged at ERROR level for alerting.

## What I Would Do Differently With More Time

1. **Distributed locking with Redis** — Replace the in-memory `DisbursementLockManager` with Redis-based locks (e.g., Redlock) for safe multi-instance deployment.
2. **Kafka event sourcing** — Publish disbursement state changes to Kafka for downstream consumers (notifications, audit trail, analytics).
3. **Grafana alerting** — Add alert rules to the dashboard for critical scenarios (high mismatch rate, channel failure spike, worker stalls).
4. **Circuit breaker per channel** — If a channel's failure rate exceeds a threshold, temporarily disable it without manual intervention.
5. **CSV reconciliation support** — Currently JSON only; production would need CSV parsing for bank statement uploads.
6. **DECIMAL precision** — The current `float64` / `DOUBLE` types for money fields risk rounding errors; production should use `DECIMAL(15,2)`.
7. **Database migrations** — Replace seed-based schema management with versioned SQL migrations (golang-migrate or goose).

## Assumptions

- A single `loan_id` maps to exactly one disbursement (idempotency key).
- The platform pre-funds customer accounts before disbursement — the `account_balances` table represents available funds.
- Payment channels are seeded at startup; in production, these would be managed via an admin API.
- The `Authorization` header is a placeholder — real JWT/OAuth validation would replace the current `token != ""` check.
- Bank reconciliation files arrive as JSON via API; batch file uploads are out of scope.
