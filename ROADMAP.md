# VPN bot — verified roadmap

_Audit date: 2026-12-28. Statuses below describe the checked implementation, not an intention or an old plan._

## Project status

The repository builds a Telegram VPN sales bot around PostgreSQL, Crypto Pay and independent 3x-ui panels. A payment creates or extends one logical entitlement, then provisions independently tracked clients on every active node. The bot sends one stable service-owned subscription URL; its endpoint aggregates provisioned VLESS/Reality configurations from all nodes.

The payment application boundary is notably more robust than the original plan: `payment_applications` makes payment application idempotent and keeps panel-sync state after the database transaction commits. Unit, race, panel-contract (`httptest`), and PostgreSQL integration tests exist; CI runs all of them.

Startup validates required configuration before connecting, finds `.env` from child working directories, and applies ordered SQL migrations under a PostgreSQL advisory lock. Docker Compose provides a persistent PostgreSQL environment. Remaining high-risk work is real-panel/Xray compatibility testing and hardening storage of panel credentials.

### Status legend

- `[x]` Completed and verified.
- `[~]` Partially implemented.
- `[ ]` Not implemented.
- `[!]` Needs investigation or has unresolved issues.

## Completed

### Verified current functionality

- `[x]` **Configuration loading and database connection.** `.env` loading, admin-ID parsing, compatible environment-variable aliases, escaped PostgreSQL DSN construction, pool creation, and a startup `Ping` are implemented in `internal/config/config.go` and `internal/repository/postgres.go`.
- `[x]` **Database model and repository foundation.** Models use database tags (`internal/model/model.go`); user, server, subscription, and payment repositories have PostgreSQL CRUD/query implementations (`internal/repository/*.go`). The schema evolved through migrations `00001`–`00004`.
- `[x]` **3x-ui client foundation (NODE-01).** The client handles login, cookies, CSRF, reauthentication, client create/read/update/delete, inbound attach/detach, traffic, and inbound reads in `internal/client/panel/client.go`. `internal/client/panel/client_test.go` verifies login/cookie/CSRF, reauthentication, request shape, malformed JSON, and HTTP failure behavior with `httptest.Server`.
- `[x]` **Crypto Pay invoice verification (PAY-01).** `internal/service/payment.go` accepts the webhook only when the provider API reports the same paid invoice, amount, asset, and payload. Tests cover confirmation, amount, asset, and user mismatch cases in `internal/service/payment_test.go`.
- `[x]` **Idempotent payment application (PAY-02).** Migration `00003` makes `(provider, invoice_id)` unique; migration `00004` records one application and its sync state. `PaymentRepo.ApplyConfirmedPayment` locks the payment and relevant subscription in a transaction, extends or creates the subscription exactly once, then leaves panel work outside the transaction. PostgreSQL integration tests cover fresh/upgrade migrations, duplicate/concurrent delivery, rollback, and retry status in `internal/repository/payment_integration_test.go`.
- `[x]` **Subscription bot workflow.** The bot registers users, exposes `/start`, buy/tariff/payment, subscription refresh, and `/admin` handlers (`internal/bot/bot.go`). It creates Crypto Pay invoices, displays the stored subscription URL and current traffic, and sends a post-payment notification (`cmd/bot/main.go`, `internal/bot/bot.go`).
- `[x]` **Webhook and process lifecycle.** `internal/bot/webhook.go` provides a POST-only `/webhook/cryptobot` endpoint with a 1 MiB request limit. `cmd/bot/main.go` wires repositories, clients, services, bot, webhook server, shutdown signals, and the expiry worker.
- `[x]` **Expiry worker.** `internal/worker/expired.go` runs hourly by default, asks the subscription service for expired records, removes the associated panel client, and marks the record inactive after the panel deletion succeeds.
- `[x]` **Automated test infrastructure (TEST-01).** `.github/workflows/ci.yml` runs format checking, `go vet`, normal tests, race tests, and PostgreSQL integration tests. `docker-compose.test.yml` supplies an isolated PostgreSQL 16 instance; `TESTING.md` accurately describes the commands and the opt-in panel limitation.

### Original-plan verification matrix

These entries preserve the useful content of the previous `TODO.md` and `roadmap.md`, while recording the verified result.

- `[x]` **Stage 1: configuration validation.** Required bot, database, Crypto Pay, tariff and public subscription URL settings are validated before dependencies are initialized; `.env` is found by walking parent directories (`internal/config/config.go`).
- `[x]` **Stage 1: database models with mapping tags.** Implemented in `internal/model/model.go`; the active subscription and payment-application fields match the current repository queries.
- `[x]` **Stage 2: PostgreSQL and repository interfaces.** Implemented with `pgxpool` and repository interfaces in `internal/repository`.
- `[~]` **Stage 2: base CRUD.** The implementations exist, but only the payment application receives database integration coverage; user/server/subscription CRUD has no direct integration tests.
- `[x]` **Stage 3: panel login and client operations.** Implemented and covered by HTTP contract tests as described above.
- `[~]` **Stage 3: Crypto Pay `CreateInvoice` and `GetInvoiceStatus`.** `CreateInvoiceContext` and `GetInvoiceContext` exist in `internal/client/crypto/client.go`, and service-level tests mock their use. The concrete HTTP adapter has no direct tests.
- `[~]` **Stage 4: invoice creation and saving.** The service validates amount/duration, calls Crypto Pay, and inserts an `active` payment. It lacks integration coverage for the provider-call/database-save sequence and does not compensate for an invoice that was created remotely but could not be saved locally.
- `[x]` **Stage 4: unified multi-node access creation.** Migration `00005` adds durable per-node clients. `SubscriptionService` uses a panel factory built from each selected server record and provisions all active nodes independently.
- `[x]` **Stage 4: payment webhook processing.** Implemented with provider confirmation and idempotency; see PAY-01 and PAY-02.
- `[x]` **Stage 5: `/start`, buy, and subscription display.** Implemented in `internal/bot/bot.go`.
- `[x]` **Stage 5: server administration.** The admin form persists URL, username, password and optional explicit inbound IDs for independent node panels.
- `[x]` **Stage 5: webhook HTTP server.** Implemented in `internal/bot/webhook.go` and started from `cmd/bot/main.go`.
- `[x]` **Stage 6: dependency injection and graceful process shutdown.** Implemented in `cmd/bot/main.go`.
- `[~]` **Stage 6: hourly expiry task.** The worker is implemented, but has no tests and stops at the first panel/database error, leaving later expired records for a later run.
- `[~]` **PAY-03: provider registry.** The neutral `PaymentConfirmation` type separates verification output from the Crypto Pay client, but invoice creation, webhook route, provider name, and payment service construction remain Crypto Pay-specific. No adapter registry or provider contract tests exist.
- `[x]` **SUB-01: user entitlement separate from node clients.** Migration `00005` adds `node_clients` keyed by subscription and server, retains legacy rows for compatibility, and backfills existing provisionable panel clients.
- `[x]` **ACCESS-01: independent reconciliation of pending/retry panel sync.** The periodic worker retries node-client provisioning/revocation and synchronizes new active nodes to eligible subscriptions.
- `[ ]` **NODE-02: opt-in real 3x-ui/Xray integration tests.** Only `httptest` panel tests exist. There are no `PANEL_TEST_*` tests that create, verify, and remove a safely prefixed real client or verify a tunnel.
- `[ ]` **AUTO-01: “all locations” and “best location” profiles.** There is no client-format decision, balancing configuration, compatibility test, or real-node latency validation.

## In progress

- `[~]` **Operational validation.** The unified lifecycle is covered by service mocks and PostgreSQL migration tests, but it has not yet been validated against an isolated real 3x-ui/Xray node.

## Next priorities

1. `[ ]` **Test the real 3x-ui/Xray lifecycle (NODE-02).**
   **Priority: High.** Exercise create, renewal, retry, revocation and subscription import against an isolated node and tunnel. **Prerequisites:** non-production panel/inbound and cleanup guarantees.

2. `[~]` **Close payment-provider boundaries (PAY-03).**
   **Priority: Medium.** Move provider-specific invoice creation, lookup, webhook parsing, and routing behind a provider registry so another provider (for example, Platega) can share the subscription lifecycle. Add contract tests for every adapter. **Prerequisites:** retain provider-scoped payment uniqueness from migration `00003`; define common invoice/confirmation and webhook interfaces.

3. `[~]` **Expand test coverage around operational paths.**
   **Priority: Medium.** Add tests for configuration validation, migration runner/deployment path, webhook HTTP behavior, Crypto Pay HTTP adapter, user/server/subscription repository CRUD, expiry-worker failure continuation, and atomic payment-service success/retry notification behavior. This is needed because the current green suite heavily tests service doubles and the payment repository, but not these boundaries. **Prerequisites:** tasks 1–3 will define parts of the expected behavior.

## Future improvements

- `[ ]` **Location-selection products (AUTO-01).** Provide a documented “all locations” profile and a “best location” profile only after choosing a configuration/balancing format compatible with target clients (v2rayNG/v2rayN etc.), testing imports, and measuring real-node behaviour. **Priority: Low.**
- `[x]` **Operator documentation.** `README.md` documents configuration, Compose, migrations, node setup, tests, troubleshooting and security boundaries.

## Technical debt

- `[~]` **Panel credentials at rest.** Per-node passwords are currently stored in PostgreSQL so independent panels can be used. Adopt envelope encryption or external secret management before production scale.
- `[~]` **3x-ui semantic compatibility.** The adapter treats a failed client lookup as absence during reconciliation. Use a real-panel contract suite before relying on recovery from ambiguous network failures.
- `[~]` **Expiry worker error handling.** It processes records sequentially and returns on the first failure, so one unavailable client or database update delays every later expiry. It has no direct tests.
- `[~]` **Coverage gaps.** Configuration and multi-node aggregation/partial-failure unit tests now exist, but webhook HTTP, Crypto Pay adapter, worker, full repository CRUD, and real-panel/Xray tests remain incomplete.

## Verification record

On 2026-12-28 the following completed successfully from the repository root:

```powershell
gofmt -l (Get-ChildItem -Recurse -Filter *.go | ForEach-Object FullName)
go vet ./...
go test ./...
go test -race ./...
```

The PostgreSQL integration command was not run because Docker Desktop’s Linux-engine pipe was unavailable locally (`docker ...` could not connect to `//./pipe/dockerDesktopLinuxEngine`). This is an environment limitation, not a test failure. CI remains configured to run `go test -tags=integration ./internal/repository` against PostgreSQL 16, and `TESTING.md` remains the execution guide.
