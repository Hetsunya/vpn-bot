# Stage 4.1 implementation log

Baseline origin/main 5af15f1. The original Stage 4.0 report is preserved in 9622add.

## Approved scope

Crypto Pay stays behind the provider contract. F01 remains an unresolved commercial launch risk. No Stars. Platega is unscheduled. Keep historical grants and payments, both reconciliation layers, one Go process, PostgreSQL and one native 3x-ui master. Retire independent provisioning. Support explicit remote-only and combined policies without moving either staging host. Time-only, unlimited traffic, no device guarantee. No additional services or HA. Later stages cover the UX, physical isolation, automated encrypted off-site recovery (15-minute RPO, two-hour RTO subject to testing), production qualification and IP continuity. Never use live credentials in tests.

## Increment 1

F03/F08/F13/F14/F16. Removed fallback provisioning, first-inbound generation, independent Telegram registration and traffic display. Native policy checks explicit topology and approved destinations. Config and panel unit tests passed on Windows. The old independent service fixtures are being replaced with native PostgreSQL fixtures in increment 2. Application wiring and delivery storage are pending. No runtime release at this checkpoint.

## Increment 2

F03/F04/F06–09/F11/F13–18 application work. Migration 8, operator commands, one leased revisioned job, validated downloads, independent workers and Telegram startup, UTC and period tracking. Local `go test -tags integration ./...` passed on isolated PostgreSQL 17 with synthetic TLS panel tests for both policies, uncertain create, delayed delete versus renewal, expired lease, rotation, replacement, suspension, transient feed and contraction. The lease test caught and fixed a nullable comparison for late finishers. Pending settlement recovery, populated v7 upgrade, additional failure coverage, full CI and documentation. No live verification.

## Increment 3

F05/F12 and migration compatibility. Reservation commits before create, account-bound order references, verified Crypto Pay app identity, overlapping paid history, pending and recently expired sweep, review queue and append-only application evidence. TestSettlementRecovery, TestInvoiceReturnAndLookup and TestUpgradeNativeSeven passed locally, including repeat sweep, two purchases, missing create response, stale closed order, unbound invoice, retry and populated v7 carry-over. Unit tests, vet, module tidy/verify, lint and Compose config passed. Local Docker engine unavailable. Full race, vulnerability and CI checks pending. Historical open orders need verified account attribution before reconciliation. No real payment requests.

## Increment 4

F03/F04/F05/F06/F07/F08/F09/F15/F16/F17. Removed detach from the adapter and obsolete location and payment summary reads. Added operator authorization, durable settlement holds and direct review from authenticated events. Extended fixtures for suspension during an update, automatic attachment on policy expansion, queue priority, stale lease ownership, duplicate active rows, UTC and download saturation. Targeted integration, service, controller, bot and panel tests and lint passed. The previous push passed Linux test, PostgreSQL 16 and container jobs, including deployment dry runs and smoke. Local Windows has no Docker Linux engine or fcntl. Race with integration and govulncheck passed at increment 3. Next checkpoint is documentation, final checks and PR monitoring.

## Increment 5

Updated the audit register, architecture, operations, test guide, README and roadmap. On 88611a8 formatting, module tidy diff, module verification, vet, unit tests, race-enabled integration on disposable PostgreSQL 17, integration lint, govulncheck and diff checks passed. Compose base, release and test validation passed. Linux CI is authoritative for container build, image scan, smoke and deployment tests. See PR checks for the exact submitted revision. Remaining qualification and launch gates are in the F01–F19 register. No merge, live migration, credential rotation, real payment, staging change or deployment is included.
