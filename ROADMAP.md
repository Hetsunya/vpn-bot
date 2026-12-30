# VPN bot roadmap

## Project status

The MVP supports one renewable entitlement across independently managed nodes. Automated acceptance uses isolated PostgreSQL 16, local Docker and simulated external APIs. The first [Frankfurt staging rollout](docs/frankfurt-staging.md) recovered a paid entitlement on 3x-ui 3.13.5. Production still requires independent client acceptance, backup restoration and production host preparation.

`[x]` completed and verified · `[~]` partial · `[ ]` planned · `[!]` unresolved

## Completed

- [x] **Storage and startup.** Configuration validation, process precedence, private Compose networking, ordered checksummed migrations, verified legacy adoption for versions 1–5, rollback and restart tests. See [operations](docs/operations.md).
- [x] **Payment verification and grants (PAY-01–03).** The provider registry drives method selection. Crypto Pay and mock adapters exercise direct verification, ownership, price and reference checks, manual returns, signed events, duplicate and concurrent payments, and renewal across providers. The payment transaction queues one receipt per new grant.
- [x] **Receipt recovery.** Atomic claims, bounded retries for rate limits, quarantine of ambiguous sends and recovery after process restart are covered by PostgreSQL and HTTPS fixtures. External delivery can still be lost after a crash. See [receipt semantics](docs/architecture.md#receipt-recovery).
- [x] **Telegram presentation.** Private navigation, HTML escaping, admin authorization, media edits, caching, copy controls and fallbacks are tested. The six embedded OBHOD VPN banners and [gallery](docs/telegram.html) have synthetic data.
- [x] **Node access (NODE-01, SUB-01, ACCESS-01).** Stable URLs, per-node identities, expiry, retry backoff, new-node scheduling and independent revocation work are covered by integration tests. Only explicit absence permits creation. Current readiness comes from node clients. Reconciliation refreshes active application summaries.
- [x] **Panel credentials.** Migration 7 preserves old records for explicit encryption. Tests verify authenticated storage, rotation, tamper detection and the profile-based admin form. Operators still need to convert each existing database.
- [x] **Local verification (TEST-01).** Unit, race, database and mock integration tests plus container startup, clean shutdown, restart, rebuild and persistent volume checks. See [TESTING.md](TESTING.md).

## In progress

- [~] **High · Validate [node bootstrap and native registration](deploy/README.md).** Isolated 3x-ui 3.13.5 panels verified replay-safe registration, remote inbound adoption, synthetic client sync, two native VLESS entries and reconnect. After Frankfurt acceptance and restored host access, verify fresh VPS setup, SSH and swap after reboot, ACME issuance and renewal, firewall isolation and client traffic. Keep the bot as the sole writer for existing subscriptions.

- [~] **High · Validate checkout and presentation on real devices.** Run the [testnet and Telegram checklist](TESTING.md#manual-acceptance) with an isolated bot, test funds and desktop and mobile clients. Compare the [phone](docs/telegram-mobile.png) and [desktop](docs/telegram-desktop.png) samples. Record versions, copy behavior, return navigation, delivery and idempotency with and without a public signed webhook.
- [~] **High · Validate hosted CI and GHCR.** Hosted CI passed for the staging fix. Its scanned artifact was verified and loaded on Frankfurt. Keep the [protected release path](docs/deployment.md#github-setup) separate and verify release tag immutability before production.

## Next priorities

1. [~] **High · Validate 3x-ui and Xray (NODE-02).** Frankfurt verified the lookup envelope, single-client creation, encrypted restart, UUID-preserving update and HTTPS feed. Happ imported Frankfurt but direct browsing timed out. Isolate the external path failure before adding another node. Then test node outages, renewal and revocation using isolated grants.
2. [~] **High · Rehearse staging and restore.** The staging proxy passed HTTPS, invalid token, rate limit and request log checks. Verify the next scheduled certificate renewal, encrypted backup restoration, key recovery, rollback compatibility and alerting for old retries before enabling paid traffic.

## Future improvements

- [ ] **Low · Location profiles (AUTO-01).** Evaluate automatic selection once import compatibility and real measurements justify it. Current screens show saved access without latency or load estimates.
- [ ] **Low · Additional payment methods.** Add only after choosing a provider with suitable verification, reference and currency precision guarantees. Follow the [adapter contract](docs/architecture.md#adding-a-payment-method).

## Technical debt

- [!] **Medium · Remote invoice creation can outlive a failed local save.** The checkout lock prevents duplicate taps but cannot roll back a remote call. Establish the provider's idempotent creation or lookup-by-reference capabilities before automating recovery.
- [!] **Medium · Measure reconciliation under load.** Batch sizes limit work per pass, but slow sequential panel operations and full active-subscription summary queries may delay revocation. Measure queue ages and query plans on staging before changing concurrency or indexes. Check reactivation during an in-flight remote deletion.
- [~] **Medium · Validate panel-version differences.** Unrecognized lookup failures conservatively block creation. Capture sanitized fixtures from the supported release before broadening error handling. Credential rotation in PostgreSQL does not change panel account passwords or erase old chat history.
