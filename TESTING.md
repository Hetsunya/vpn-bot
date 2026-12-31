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

The first smoke run never rebuilds. The optional second variant builds on both startups. To reproduce the [CI image scan](.github/workflows/ci.yml) with the verified tag, use a temporary directory in Linux Bash.

```bash
scan=$(mktemp -d)
docker save -o "$scan/image.tar" vpn-bot:verified
docker run --rm -v "$scan:/scan:ro" aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36 image --input /scan/image.tar --no-progress --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1
```

## Manual acceptance

The following checks require separate credentials and disposable infrastructure. Automated tests cannot establish real payment, device or tunnel compatibility.

### Local checkout test without a public webhook

1. Use a separate Telegram bot from BotFather and an isolated database. Keep production credentials and invoice history separate from testnet. Set `BOT_TOKEN`, leave `BOT_USERNAME` empty or use this test bot's username, and set `PUBLIC_BASE_URL=http://localhost:8080`.
2. Create a test app in [Crypto Testnet Bot](https://t.me/CryptoTestnetBot). Set `CRYPTO_ENABLED=true`, `CRYPTO_API_URL=https://testnet-pay.crypt.bot/api` and `CRYPTO_API_TOKEN` to the **test** app token. Leave its webhook unset. Use test funds only.
3. Start the bot with the [local or Docker commands](README.md#quick-start). Optionally add a disposable 3x-ui node with `/admin`. Without a working node you can verify payment, the saved expiry and retry status.
4. Send `/start`, select a plan and Crypto Bot, and press **Проверить оплату** before paying. Expect an awaiting invoice. Pay in testnet and follow the return button. Press **Start** if Telegram asks. Verify one receipt and the subscription expiry. Reopen the link and check that expiry stays the same.
5. For a second purchase, return manually to the invoice chat after paying and press **Проверить оплату** instead. Verify a single renewal and the same subscription URL if already available. Try **Серверы**, **Как подключиться** and **Обновить**. A phone cannot fetch the development machine's localhost URL. Use a reachable HTTPS base URL for remote imports.

Also repeat with the signed webhook enabled behind HTTPS. Compare the saved expiry and receipt count after simultaneous manual checks and webhook retries. Confirm an unrelated Telegram account cannot use the payment return link.

### Checking the Telegram design

Open [the local gallery](docs/telegram.html) from a checkout to compare 30 sample states. You can switch widths and themes and expand long links. The buttons are inert. The [phone](docs/telegram-mobile.png) and [desktop](docs/telegram-desktop.png) images show the six main layouts. These examples use synthetic data and approximate Telegram rendering. The client controls text size, button appearance and theme.

The bot embeds six PNG headers from `assets/bot` during the Go build. No static server or extra volume is needed. Rebuild after replacing an image. Telegram file IDs are cached per process. Navigation uses [media or caption edits](https://core.telegram.org/bots/api#editmessagemedia) depending on the current photo. Navigation failures and oversized captions can fall back to formatted text. A text replacement for a photo can require a new message. Receipt updates only edit an existing message. For an oversized receipt the **Открыть ссылку** button opens the full subscription details. URLs longer than the copy button limit are shown in expandable quotes.

Run these checks in a test bot on both Telegram Desktop and a phone.

1. Follow the [local checkout setup](#local-checkout-test-without-a-public-webhook). Use one polling process. Send `/start` with an unsubscribed account, open **Выбрать тариф**, select a term, then press **Назад** and **Главное меню**. Check the headers and ensure regular navigation edits the same message.
2. Visit **Серверы**, **Как подключиться** and **Моя подписка**. Compare active and inactive accounts. Check that long names wrap, a working subscription URL copies in full and repeated **Обновить** taps leave one screen. Inspect both dark and light themes.
3. On testnet, open an invoice and tap **Проверить оплату** before payment. After payment, verify the invoice changes and one receipt updates with the current access state. With isolated test nodes, check one unavailable and one working node. Confirm the working location remains usable.
4. With an admin test account, open `/admin`, view statistics, open the server form and cancel. Verify that an ordinary account cannot open the controls.
5. For deterministic failure cases run `go test -count=1 ./internal/bot -run 'TestPhotoFailureAndLongURLFallback|TestMediaNavigationAndCache|TestConcurrentUploadsAndStaleFileID'`. Inspect gallery examples 19–21 for long links and text fallback. No payment or production outage is needed.

After changing a template, update the sample data and reopen the gallery in PowerShell.

```powershell
$env:UPDATE_BOT_PREVIEW = '1'
go test -count=1 ./internal/bot -run TestScreenGallery
Remove-Item Env:UPDATE_BOT_PREVIEW
Invoke-Item .\docs\telegram.html
```

### 3x-ui and Xray

1. Register two disposable nodes with dedicated compatible inbounds using the [admin form](docs/operations.md#register-a-node). Record panel and client versions. Establish the missing-client response before enabling creation.
2. With a test account buy one subscription, inspect panel identities, verify the expected inbound attachments and import the unified link on a real device. Test both tunnels.
3. Interrupt one node, renew, restore it, then add a node. Confirm the URL stays stable and clients converge without duplicates. Verify that login failure or an unknown lookup response never issues an add.
4. Let the test entitlement expire. Check that the URL is refused, unavailable nodes retain revocation work and access stops on every panel after recovery. Verify a repeated delete is safe. Remove only the test resources.

Keep screenshots, logs and bug reports free of real tokens, user identifiers, payment URLs, credentials and VPN configurations.

## Native master

`go test ./internal/client/panel ./internal/service ./internal/bot` covers feed isolation and parsing, catalog changes, renewal, replay, expiry handling, Telegram screens and admin navigation. PostgreSQL integration tests above cover the grant transaction and queue. These run without live credentials.

For a supervised staging check, follow the [controller procedure](docs/operations.md#native-controller). Use a dedicated test grant for changes. Verify local membership, enroll a remote node, let reconciliation run, then compare UUID, expiry, bindings and both locations against the original public URL without logging it. Repeat reconciliation, renew the test grant, interrupt the remote node in a maintenance window, verify convergence, then expire only the test grant. Check that its URL stops working and monitor the remote deletion queue until empty. See [observed results](docs/amsterdam-staging.md).
