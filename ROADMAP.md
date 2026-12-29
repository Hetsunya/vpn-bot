# VPN bot roadmap

## Project status

The bot sells one renewable entitlement per Telegram user. A buyer selects a plan and payment method, then uses a return link or a manual check. A signed webhook can confirm a purchase while the user is away. All three paths query the selected provider and share a PostgreSQL transaction. Crypto Pay is the only live adapter in the codebase. Automated tests also exercise independent mock methods.

One URL serves VLESS/Reality configurations from active, provisioned nodes. Telegram shows the same eligibility and the saved expiry even if provisioning is delayed. Automated verification covers an isolated PostgreSQL 16 instance, simulated Telegram updates and mock provider and panel APIs. Live payment and tunnel validation remain open.

`[x]` completed and verified · `[~]` partial · `[ ]` planned · `[!]` unresolved

## Completed

- [x] **Startup and storage.** Environment validation, PostgreSQL connection, ordered transactional migrations with checksums, verified legacy baselines, Compose health checks, persistent storage and shutdown wiring. See `cmd/bot`, `internal/config`, `internal/migrate` and the [operations guide](README.md#migrations-and-recovery).
- [x] **Provider verification and selection (PAY-01, PAY-03).** `internal/payment` defines the registry, tariff pricing and provider interfaces. `internal/client/crypto` owns return-button parameters, direct invoice queries, status mapping and webhook signatures. Tests cover tampering, invalid ownership, invoice mismatches, unavailable verification, expiry and providers without return buttons.
- [x] **Payment application (PAY-02).** Migrations 3, 4 and 6 retain provider-scoped uniqueness and record each grant once. Checkout reuses recent matching invoices. PostgreSQL tests cover upgrade of a historic invoice, concurrent checkout and verification, rollback, one receipt callback and renewal via another method with the same external ID.
- [x] **Telegram navigation and payment UX.** Private-chat callbacks, server-side owner checks, dynamic payment method selection, manual verification, invoice and receipt updates, subscription copying, help and admin authorization are covered by handler and service tests. See `internal/bot/bot.go`, `screens.go` and `admin.go`.
- [x] **OBHOD VPN identity and assets.** Six 1200 × 440 navy and cyan PNGs in `assets/bot` share a wordmark, typography and glass icons. Go embeds them in local and Docker binaries. The [screen gallery](docs/telegram.html) uses the Russian templates with example data.
- [x] **Media-based rendering.** `internal/bot/render.go` handles multipart photo uploads, per-bot file ID caching, in-place media and caption edits, native keyboards and formatted text fallback. HTTP simulation tests verify cold and cached requests, stale IDs, concurrent uploads, long URLs, callback acknowledgement and receipt edits.
- [x] **Node access (NODE-01, SUB-01, ACCESS-01).** Individual panel clients and inbound configuration, one entitlement and independently tracked node clients, active-node filtering, retry and revocation tracking. Panel HTTP tests verify request behavior. The PostgreSQL checkout test follows a grant without nodes through partial provisioning and recovery with a stable URL.
- [x] **Test infrastructure (TEST-01).** CI runs formatting, vet, fast and race tests, plus migration, repository and service integration tests with PostgreSQL 16. See [TESTING.md](TESTING.md).

## In progress

- [~] **High · Verify the visual design in Telegram Desktop and mobile clients.** Reviewed 30 rendered examples at phone and desktop message widths, including long URLs, provider names, unavailable access and partial provisioning. These are [mobile](docs/telegram-mobile.png) and [desktop](docs/telegram-desktop.png) mockups. Use the [verification checklist](README.md#checking-the-telegram-design) on actual clients with an isolated bot. Confirm image compression, theme contrast, caption spacing, keyboard widths, copying and in-place transitions. Record client versions and results before marking this complete.

- [~] **High · Validate the Telegram and provider handoff.** Follow the [testnet walkthrough](README.md#local-checkout-test-without-a-public-webhook) on desktop and mobile, then replay with a public signed webhook. Check actual provider return behavior, single renewal and receipt delivery. Requires a separate test bot, testnet app, test funds and isolated database.
- [~] **Medium · Cover operational failure paths.** Add worker tests for per-record database errors and batch limits, plus direct user and server CRUD and admin form tests. A failed expiry update currently stops that batch. Use disposable schemas and test panels to verify later records can make progress.

## Next priorities

1. [ ] **High · Exercise a real 3x-ui and Xray lifecycle (NODE-02).** Use an isolated inbound, prefixed test identities and guaranteed cleanup. Verify import, connectivity, renewal, partial outage, new-node synchronization and revocation. HTTP mocks cannot establish tunnel compatibility.
2. [ ] **High · Protect panel credentials.** Move credentials out of plaintext database fields and Telegram form history. Select a secret store or encryption key service, plan rotation and migrate existing records with a tested recovery path.
3. [ ] **Medium · Recover interrupted delivery.** Define a durable receipt queue with delivery state and a policy for ambiguous Telegram timeouts. A crash after payment commit can currently lose a notification. Keep subscription application independent from message retries.

## Future improvements

- [ ] **Low · Location profiles (AUTO-01).** Evaluate automatic selection alongside the existing all-node subscription only after client-format, import and real-node measurements establish compatibility. The current server list makes no latency or load claims.
- [ ] **Low · Additional payment methods.** When a provider is selected, implement an adapter, configure the currency and price, register it and add contract tests. Confirm that its invoice reference, precision and verification API meet the shared contract.

## Technical debt

- [!] **High · Distinguish missing panel clients from failed lookups.** `syncNode` can attempt creation after any lookup error. Define verified panel error semantics before changing retry behavior to avoid unnecessary creation requests during outages.
- [!] **Medium · Reconcile remote invoice creation failures.** Checkout holds a per-user database lock during a bounded provider call. If the remote call succeeds and local persistence fails, a remote invoice may remain untracked. Investigate provider lookup by merchant reference or idempotent creation before automating recovery.
- [~] **Medium · Align sync reporting.** `payment_applications.sync_status` records the initial attempt. Later worker retries update `node_clients`. Use the latter for current readiness and define when to close historical retry records so operators can distinguish recovered incidents.
