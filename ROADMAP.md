# VPN bot — verified roadmap

_Audit date: 2026-12-28. Statuses below describe the checked implementation, not an intention or an old plan._

## Project status

The repository builds a Telegram VPN sales bot around PostgreSQL, Crypto Pay and a 3x-ui HTTP client. It has a payment flow that verifies an invoice with Crypto Pay, atomically records one subscription grant in PostgreSQL, and then provisions access in 3x-ui. It also has tariff UI, an admin UI for adding server records, a Crypto Pay webhook HTTP server, native 3x-ui subscription URLs, traffic display, and an hourly expiry worker.

The payment application boundary is notably more robust than the original plan: `payment_applications` makes payment application idempotent and keeps panel-sync state after the database transaction commits. Unit, race, panel-contract (`httptest`), and PostgreSQL integration tests exist; CI runs all of them.

The application is not yet a reliable multi-node deployment. Startup does not apply migrations or validate required configuration. More importantly, runtime provisioning uses the one panel client built from `PANEL_*` environment variables, even after `servers` selects a database server; the per-server URL and stored credential are not used to select a panel. A payment whose panel sync fails also has no independent retry worker.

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

- `[~]` **Stage 1: configuration validation.** Environment loading exists, but required values such as bot token, database connection fields, panel credentials, payment token, price, and duration are not validated at startup (`internal/config/config.go`).
- `[x]` **Stage 1: database models with mapping tags.** Implemented in `internal/model/model.go`; the active subscription and payment-application fields match the current repository queries.
- `[x]` **Stage 2: PostgreSQL and repository interfaces.** Implemented with `pgxpool` and repository interfaces in `internal/repository`.
- `[~]` **Stage 2: base CRUD.** The implementations exist, but only the payment application receives database integration coverage; user/server/subscription CRUD has no direct integration tests.
- `[x]` **Stage 3: panel login and client operations.** Implemented and covered by HTTP contract tests as described above.
- `[~]` **Stage 3: Crypto Pay `CreateInvoice` and `GetInvoiceStatus`.** `CreateInvoiceContext` and `GetInvoiceContext` exist in `internal/client/crypto/client.go`, and service-level tests mock their use. The concrete HTTP adapter has no direct tests.
- `[~]` **Stage 4: invoice creation and saving.** The service validates amount/duration, calls Crypto Pay, and inserts an `active` payment. It lacks integration coverage for the provider-call/database-save sequence and does not compensate for an invoice that was created remotely but could not be saved locally.
- `[~]` **Stage 4: least-loaded server selection and access creation.** `ServerRepo.GetLeastLoaded` selects active servers by active subscription count, and subscription URLs are generated. Runtime provisioning nevertheless uses only the single global panel client, so selection is not a working per-node routing mechanism.
- `[x]` **Stage 4: payment webhook processing.** Implemented with provider confirmation and idempotency; see PAY-01 and PAY-02.
- `[x]` **Stage 5: `/start`, buy, and subscription display.** Implemented in `internal/bot/bot.go`.
- `[~]` **Stage 5: server administration.** Admin authorization and server creation UI exist, but the form requests `Username` and then ignores it; it stores only `URL` and `Password` as `api_secret`. Those values are not used by the global panel client, so adding a server does not make it provisionable.
- `[x]` **Stage 5: webhook HTTP server.** Implemented in `internal/bot/webhook.go` and started from `cmd/bot/main.go`.
- `[x]` **Stage 6: dependency injection and graceful process shutdown.** Implemented in `cmd/bot/main.go`.
- `[~]` **Stage 6: hourly expiry task.** The worker is implemented, but has no tests and stops at the first panel/database error, leaving later expired records for a later run.
- `[~]` **PAY-03: provider registry.** The neutral `PaymentConfirmation` type separates verification output from the Crypto Pay client, but invoice creation, webhook route, provider name, and payment service construction remain Crypto Pay-specific. No adapter registry or provider contract tests exist.
- `[ ]` **SUB-01: user entitlement separate from node clients.** `subscriptions` still represents one `server_id` and one panel client. No entitlement/per-node-client schema or migration exists.
- `[ ]` **ACCESS-01: independent reconciliation of pending/retry panel sync.** Sync state and attempt count are persisted, but no repository query/worker claims and retries pending/retry applications. A duplicate webhook is currently the only practical retry trigger.
- `[ ]` **NODE-02: opt-in real 3x-ui/Xray integration tests.** Only `httptest` panel tests exist. There are no `PANEL_TEST_*` tests that create, verify, and remove a safely prefixed real client or verify a tunnel.
- `[ ]` **AUTO-01: “all locations” and “best location” profiles.** There is no client-format decision, balancing configuration, compatibility test, or real-node latency validation.

## In progress

- `[~]` **Durable payment-to-access handoff.** The database transaction and `payment_applications` persistence are complete, including retry state. The missing reconciler means it is not a complete delivery guarantee. See ACCESS-01 below.
- `[~]` **Native 3x-ui subscription support.** Migrations add `panel_client_id`, `sub_id`, and `subscription_url`; new access is provisioned to active inbounds. Compatibility with the installed panel and actual tunnel operation remain unverified (NODE-02), and the data model remains single-node (SUB-01).
- `[~]` **Multi-server administration.** Server records and least-loaded selection exist, but the selected record cannot configure a panel client. Treat the UI as incomplete until per-node credentials and clients are wired through the service.

## Next priorities

1. `[!]` **Make database migration and startup configuration explicit.**  
   **Priority: High.** Add a repeatable migration step (at startup or in the deployment workflow) for `migrations/00001`–`00004`, and validate every required startup setting before opening external connections. Today `cmd/bot/main.go` only opens a pool; it never applies migrations, while `config.Load` accepts empty critical values. This is a deployment blocker. **Prerequisites:** choose the migration ownership/tooling and document the production procedure; retain the existing SQL migration order.

2. `[~]` **Finish real multi-node access routing (SUB-01 plus admin wiring).**  
   **Priority: High.** Model a user entitlement separately from per-node panel-client records, migrate existing subscriptions safely, and build/select a panel client from the selected server’s URL and credentials. Correct the admin input/storage model to include the authentication fields actually required by 3x-ui. A new node must add access without changing the user’s entitlement expiry or payment history. **Prerequisites:** a defined credential model and a migration/backfill plan; this supersedes the current single global `PANEL_*` client design.

3. `[~]` **Add a durable access-sync reconciliation worker (ACCESS-01).**  
   **Priority: High.** Select and safely claim `payment_applications` in `pending`/`retry`, retry panel provisioning with bounded backoff/attempt recording, and make create-after-timeout reconciliation safe. The current webhook records `retry`, but no independent worker processes it. **Prerequisites:** task 2’s per-node client records/selection and an idempotency/reconciliation strategy for uncertain 3x-ui create responses.

4. `[~]` **Close payment-provider boundaries (PAY-03).**  
   **Priority: Medium.** Move provider-specific invoice creation, lookup, webhook parsing, and routing behind a provider registry so another provider (for example, Platega) can share the subscription lifecycle. Add contract tests for every adapter. **Prerequisites:** retain provider-scoped payment uniqueness from migration `00003`; define common invoice/confirmation and webhook interfaces.

5. `[ ]` **Test the actual 3x-ui/Xray integration (NODE-02).**  
   **Priority: Medium.** Add opt-in tests controlled by dedicated test-only environment variables, a test inbound, and a unique client prefix. Verify login, create, update, delete, repeat-delete, subscription import, and tunnel operation without printing secrets. `httptest` validates this client’s HTTP assumptions but cannot verify the deployed panel version or Xray. **Prerequisites:** isolated non-production panel/node and cleanup guarantees.

6. `[~]` **Expand test coverage around operational paths.**  
   **Priority: Medium.** Add tests for configuration validation, migration runner/deployment path, webhook HTTP behavior, Crypto Pay HTTP adapter, user/server/subscription repository CRUD, expiry-worker failure continuation, and atomic payment-service success/retry notification behavior. This is needed because the current green suite heavily tests service doubles and the payment repository, but not these boundaries. **Prerequisites:** tasks 1–3 will define parts of the expected behavior.

## Future improvements

- `[ ]` **Location-selection products (AUTO-01).** Provide a documented “all locations” profile and a “best location” profile only after choosing a configuration/balancing format compatible with target clients (v2rayNG/v2rayN etc.), testing imports, and measuring real-node behaviour. **Priority: Low.**
- `[ ]` **Operator documentation.** Add a concise deployment/runbook covering prerequisites, migration execution, required variables, webhook exposure, panel setup, backup/restore, and a safe real-panel test procedure. `env discribe.md` explains variables but is stale in places (for example it says panel addresses/secrets live only in `servers`, while `cmd/bot/main.go` requires global `PANEL_*`). **Priority: Low; depends on task 1 and the multi-node design.**

## Technical debt

- `[!]` **One global panel client conflicts with the server pool.** `cmd/bot/main.go` constructs `panel.NewClient` from global variables; `SubscriptionService` uses that client for every operation. `ServerRepo.GetLeastLoaded` affects only the stored `server_id` and generated subscription URL, not the actual panel API target. This is the highest reliability/correctness risk.
- `[!]` **No production migration mechanism.** SQL migrations are applied only by the integration test harness (`internal/repository/payment_integration_test.go`); application startup does not execute them.
- `[!]` **Access provisioning can remain incomplete indefinitely.** `MarkAccessSync` records failure, but nothing consumes `payment_applications.sync_status` except a repeat webhook. The user can be notified after payment even if the panel sync failed.
- `[~]` **Single-record subscription model.** The explicit TODO in `internal/service/subscription.go` acknowledges that one subscription is one legacy panel client/node. It cannot represent a single entitlement across multiple nodes.
- `[~]` **Expiry worker error handling.** It processes records sequentially and returns on the first failure, so one unavailable client or database update delays every later expiry. It has no direct tests.
- `[~]` **Configuration and credential handling.** Required settings are not checked early. Server credentials are stored in plaintext database fields, while the admin input’s username is ignored. Decide an encrypted-at-rest/secret-management approach before treating the server admin UI as production-ready.
- `[~]` **Subscription URL assumptions.** `BuildSubscriptionURL` always returns `http://host:PANEL_SUB_PORT/sub/<id>` and discards the original panel URL scheme, port, and path. Validate the required protocol/topology against the installed 3x-ui before relying on it externally.
- `[~]` **Coverage gaps.** There are no direct tests for `internal/config`, `internal/client/crypto`, most repository CRUD, webhook HTTP handler, bot interactions/admin parsing, or worker behaviour. Integration tests require an external PostgreSQL instance; real-panel tests are absent.

## Verification record

On 2026-12-28 the following completed successfully from the repository root:

```powershell
gofmt -l (Get-ChildItem -Recurse -Filter *.go | ForEach-Object FullName)
go vet ./...
go test ./...
go test -race ./...
```

The PostgreSQL integration command was not run because Docker Desktop’s Linux-engine pipe was unavailable locally (`docker ...` could not connect to `//./pipe/dockerDesktopLinuxEngine`). This is an environment limitation, not a test failure. CI remains configured to run `go test -tags=integration ./internal/repository` against PostgreSQL 16, and `TESTING.md` remains the execution guide.
