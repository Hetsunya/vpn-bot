# Verification

Run from the repository root. Automated checks do not need real service credentials. Never set `TEST_POSTGRES_DSN` to an application database. The commands below use PowerShell unless marked Bash.

## Local checks

Use the Go version from `go.mod` and a C compiler compatible with Go's race detector. Install the same lint and vulnerability tools as CI on your PATH.

```powershell
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
go install github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
gofmt -l assets cmd internal
go mod tidy -diff
go mod verify
go vet ./...
golangci-lint run --build-tags=integration ./...
govulncheck ./...
actionlint
go test -count=1 ./...
go test -race -count=1 ./...
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

Formatting and tidy should produce no changes. Coverage is reported without a minimum. The default profile excludes integration-only tests. Use `go test -count=1 ./internal/bot ./internal/client/... ./internal/service` for focused rendering, navigation, provider and panel contracts.

## PostgreSQL integration tests

```powershell
docker compose -p vpn-bot-tests -f docker-compose.test.yml up -d --wait
$env:TEST_POSTGRES_DSN = 'postgres://vpn_test:vpn_test@127.0.0.1:54329/vpn_test?sslmode=disable'
go test -count=1 -tags=integration ./internal/migrate ./internal/repository ./internal/service
Remove-Item Env:TEST_POSTGRES_DSN
docker compose -p vpn-bot-tests -f docker-compose.test.yml down
```

This separate PostgreSQL 16 service binds loopback and uses disposable memory-backed data. Use a unique project and free port. Tests create and remove random schemas. Without the DSN the tagged database cases skip. They exercise fresh startup, verified legacy adoption, concurrent migrations, checksums, rollback, v6 credentials upgraded to v7, rotation, atomic payment application, receipt races, renewal, partial provisioning, recovery, new nodes and expiration.

## Container checks

Use Bash or Git Bash, OpenSSL, Docker Buildx and modern Compose with `!override` support. The smoke script creates a random Compose project on an internal network. It uses a temporary certificate, an HTTPS fixture for Telegram and a dedicated database. It checks shutdown, recovers a queued receipt, quarantines an interrupted send and verifies persisted data and history across restart and recreation. Cleanup removes only its own labeled fixture volume.

```bash
DB_PASSWORD=fixture docker compose --env-file .env.example config --quiet
docker compose -f docker-compose.test.yml config --quiet
DB_PASSWORD=fixture APP_DB_USER=owner APP_DB_PASSWORD=fixture BOT_IMAGE=vpn-bot:verified docker compose --env-file .env.example -f docker-compose.yml -f docker-compose.release.yml config --quiet
docker buildx build --load --provenance=false -t vpn-bot:verified .
bash .github/smoke.sh vpn-bot:verified
SMOKE_REBUILD=1 bash .github/smoke.sh vpn-bot:rebuild
```

The first smoke run never rebuilds. The optional second variant builds before controller initialization. To reproduce the [CI image scan](.github/workflows/ci.yml) with the verified tag, use a temporary directory in Linux Bash.

```bash
scan=$(mktemp -d)
docker save -o "$scan/image.tar" vpn-bot:verified
docker run --rm -v "$scan:/scan:ro" aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36 image --input /scan/image.tar --no-progress --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1
```

## Stage 4.1 regression map

Run `go test -race -count=1 -tags=integration ./...` while the isolated DSN is set. Use the Linux CI job for deployment script dry runs and the image smoke test.

| Tests | Failure boundary |
| --- | --- |
| TestNativeOnly, TestMasterPolicy, TestNativeFeed | No unsafe configuration fallback, URL and key mismatch, unsafe flow, unknown or duplicate entries. |
| TestNativeLifecycle | Local TLS master and PostgreSQL, combined and remote-only. A 504 follows committed creation. Pause a delete across renewal and an update across suspension. Reclaim a lease, verify the panel state, reauthorize only explicit restoration, rotate the token, replace credentials, age out fallback, expand and contract the catalog. |
| TestOwner, TestSubscriptionFailures | Local owner gate and no-store HTTP responses including 404, 429 and 503. |
| TestExpirationIndependent, TestUTCAndQueuePriority | Block panel work while scanning expiry. Check revocation priority, fairness, UTC sessions and current-grant uniqueness. |
| TestCheckoutToUnifiedAccess, TestSettlementRecovery, TestInvoiceReturnAndLookup | Concurrent invoice reuse and confirmation, missed notification, wrong account, ambiguous creation, overlapping pages across service recreation, historical invoice, evidence immutability and quarantine. |
| TestUpgradeNativeSeven | Upgrade populated schema 7 through 9 with pending removal and separate emails. Compare identity, unknown period start and application history. |

## Manual acceptance

No paid staging customer, existing payment, production account, live node outage or firewall action belongs in automated verification. Use synthetic identities. The [upgrade gate](docs/operations.md#stage-41-upgrade-gate) requires a representative isolated restore, including rollback compatibility, before rollout.

### Local checkout test without a public webhook

Use the mocked tests above. A future authorized sandbox exercise should use a separate ledger, bot and verified testnet application. Confirm getMe, create response fields, history pagination and missed webhook recovery. Compare owner, account, provider ID, payload, amount, asset and duration. No real payment is needed.

### Checking the Telegram design

Run `go test ./internal/bot`. For intentional copy changes only, set `UPDATE_BOT_PREVIEW=1` for `go test -count=1 -run TestScreenGallery ./internal/bot` and inspect [the gallery](docs/telegram.html).

Use the [opt-in local guide and captured previews](docs/telegram-ux.md#preview-and-deployment) for visual review. Exercise all platform selectors, Tab focus, narrow and desktop widths, dark and light modes, long keys and disabled JavaScript. Keep the fixture offline from payments and panels. Browser navigation alone cannot prove an installed client accepted a key.

`TestRepeatGuideAndFeed` exercises reopening and snapshot failure. In the [loopback preview](docs/telegram-ux.md#preview-and-deployment) select each platform, check the address retains the UUID, reload, open in another tab and confirm HTTP 200 without redirects. Check Happ on mobile, Windows and macOS, manual Happ on Linux and INCY on all five. Inspect only synthetic keys. `TestUnifiedPresentation` and `TestMediaNavigationAndCache` check greeting, dates, lack of location controls and serialized send/edit styles.

`TestSubscriptionPeriodAndKey` covers stacked periods, rounding and hidden credentials. `TestTelegramPaymentRouting` and `TestCheckoutRecoveryAndRenewal` exercise payment returns, repeat taps and verification errors. `TestConnectionPage` and `TestSharedDenial` cover escaping, hostile hosts, CSP, missing delivery and denied grants. Keep the race and PostgreSQL integration suites as regression gates for settlement and native provisioning.

### Native master

Later, verify remote-only placement, native synchronization during partitions, compromised UUID rejection, actual client refresh under 503, Telegram outage and host reboot. Verify both registered routes and the original subscription origin before any address migration. Record remote evidence separately from application job success.

### Stage 4.3 isolation and ingress

- `TestNativeLifecycle` runs combined and remote-only grant scenarios with a real isolated PostgreSQL database and synthetic TLS panel. In remote-only mode there is no local row. Unexpected extra membership must deny unsafe delivery until operator correction. A subsequent 401 must recover with the same client, key, paid deadline and approved set. `TestRemoteCatalogRequiresRemoteOwnership` rejects local or invalid ownership and wrong ports.
- `bash deploy/test.sh` checks node automation and release validation. `python3 -B deploy/test_ingress.py` needs Docker and OpenSSL. It mounts the actual template with temporary TLS files, verifies both paths, denial, methods, headers and the rate limit, and removes only its own container.
- For an authorized existing staging deployment see [read-only image, migration and HTTPS checks](docs/staging-release.md). These do not measure transport reachability or prove natural panel expiration.

### Stage 4.4 encrypted recovery

Run the `disaster-recovery` job in [CI](.github/workflows/ci.yml) or repeat its steps on an isolated disposable Ubuntu 24.04 runner. Use Python 3.12, restic 0.16.4, systemd-analyze, OpenSSL and Docker. Never copy a real environment into this drill. Prepare the exact images and checksum-pinned panel release as in CI.

- `python3 -B deploy/dr/test_backup.py` tests read-only WAL capture, missing and corrupt data, retry and partial-upload behavior, locking, freshness, retention boundaries and isolation. Its deletion and corruption tests operate only in a freshly initialized temporary repository.
- `python3 -B deploy/dr/drill.py "$RUNNER_TEMP/x-ui/x-ui"` builds two synthetic recovery sets, drops the disposable source, restores from encrypted repositories and checks both panels, database, HTTP routes, retry state, idempotency constraints and conflict handling. Use only a newly unpacked binary directory. The disposable panel containers can write to it. Do not use any installed panel directory.
- Logs contain aggregate results, no real credentials. Do not upload decrypted fixtures or restic repositories as artifacts. The separate native integration suite exercises successful reconciliation against a mock panel. See [the report](docs/stage-4.4.md) for what the drill cannot establish.
