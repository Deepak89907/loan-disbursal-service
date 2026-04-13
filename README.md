# Loan Disbursal Service

A production-ready loan disbursement system built with Go and Gin that ensures **exactly-once payment delivery** through idempotency, distributed locking, retry strategies, and bank reconciliation.

## Architecture

```
main.go
├── config/          # Environment, database, Redis, Kafka initialization
├── constants/       # Route names, error definitions, context keys
├── middleware/       # Auth, request context/logging, panic recovery, rate limiting
├── model/           # Database models and request/response DTOs
├── repository/      # Data access layer (GORM-based)
├── service/         # Business logic: disbursement, channel selection, reconciliation, worker
├── controller/      # HTTP handlers
├── routes/          # Gin router setup
└── utils/           # Structured logger, response helpers
```

## Prerequisites

- Go 1.23+
- PostgreSQL
- Redis (optional, for caching)
- Kafka (optional, for event-driven communication)

## Setup

1. Copy and configure environment variables:
   ```bash
   cp .env .env.local   # edit values as needed
   ```

2. Install dependencies:
   ```bash
   go mod tidy
   ```

3. Run the service:
   ```bash
   go run main.go
   ```

The service auto-migrates database tables and seeds payment channels (IMPS, NEFT, UPI) on startup.

## API Endpoints

All API endpoints (except health) require `Authorization` header.

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/health` | Health check (DB + Redis) |
| `POST` | `/api/v1/disburse` | Create a disbursement |
| `GET` | `/api/v1/disburse/:id` | Get disbursement status + history |
| `POST` | `/api/v1/disburse/:id/retry` | Retry a failed disbursement |
| `POST` | `/api/v1/reconcile` | Process bank statement records |
| `GET` | `/api/v1/reconcile/mismatches` | List reconciliation mismatches |

### Request Headers

| Header | Required | Description |
|--------|----------|-------------|
| `Authorization` | Yes | Bearer token |
| `X-Request-ID` | No | Trace ID (auto-generated if absent) |
| `X-Customer-ID` | No | Customer identifier for logging |

### Create Disbursement

```bash
curl -X POST http://localhost:8080/api/v1/disburse \
  -H "Authorization: Bearer <token>" \
  -H "X-Request-ID: req-123" \
  -H "X-Customer-ID: cust-456" \
  -H "Content-Type: application/json" \
  -d '{
    "loan_id": "LOAN-001",
    "amount": 50000,
    "account_number": "1234567890",
    "ifsc_code": "HDFC0001234",
    "customer_name": "John Doe"
  }'
```

## Key Design Decisions

### Exactly-Once Payment Guarantee
- **Unique `loan_id` constraint** prevents duplicate disbursements at the database level
- **Idempotency key table** ensures repeated API calls return the same result
- **Row-level `SELECT FOR UPDATE` lock** prevents concurrent processing of the same disbursement
- **Status checks before retry** ensure payments already succeeded are never re-sent

### Channel Selection Strategy
Channels are ranked by `success_rate DESC, cost ASC` and filtered by `max_limit >= amount`. Failed channels are excluded from subsequent attempts.

### Retry Strategy
- Exponential backoff: `base_delay * 2^retry_count`
- Only temporary failures are retried (timeouts, bank unavailable)
- Permanent failures (invalid account) immediately mark as failed
- Configurable max retry limit

### Reconciliation
Processes next-day bank statements, auto-fixes mismatches:
- Bank success + system failed → marks as success
- Bank failed + system success → marks as failed

### Structured Logging
Every log line carries a prefix: `[request_id=X customer_id=Y route=Z]` for full request traceability.
