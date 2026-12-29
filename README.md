# VPN Bot

A Go Telegram bot that sells one VPN entitlement per user and distributes it across every active, independently managed 3x-ui node. The checkout service verifies invoices with the selected provider and applies each payment once in PostgreSQL. Crypto Pay is the first production adapter.

## Features

- Russian Telegram menus, provider selection, invoice status checks and a post-payment receipt.
- One logical subscription per user; renewals extend its expiry.
- Per-node 3x-ui clients with durable `pending`, `retry`, `provisioned`, `revoking`, and `revoked` state.
- A stable, opaque unified subscription URL that returns valid provisioned VLESS/Reality URI lines.
- PostgreSQL migrations guarded by an advisory lock, Docker Compose, graceful shutdown, and retry/expiry workers.

## Architecture

```mermaid
flowchart LR
  TG[Telegram] --> Bot
  Bot --> Checkout[Payment service]
  Checkout --> Registry[Enabled providers]
  Registry --> Pay[Crypto Pay adapter]
  Pay -->|optional signed event| WH[Webhook verifier]
  WH --> Checkout
  Checkout --> DB[(PostgreSQL)]
  Checkout --> Provision[Subscription service]
  Provision --> N1
  Provision --> N2
  DB --> Worker[Node reconciliation]
  Worker --> N1[3x-ui node A]
  Worker --> N2[3x-ui node B]
  Client -->|GET /subscription/token| Endpoint
  Endpoint --> DB
```

`subscriptions` is the entitlement and contains its expiry and stable token. `node_clients` contains one deterministic 3x-ui client identity for each `(subscription, server)` pair, plus its provisioning result. `servers` holds the individual panel URL, login and inbound IDs. `payments` and `payment_applications` retain the existing payment idempotency boundary.

On a confirmed payment the database transaction creates or extends the entitlement exactly once. Provisioning then runs independently for every active server. Success on one server is retained if another server fails; the worker retries pending/retry rows. New active servers are synced to every unexpired entitlement on the worker's next pass. Expiry marks all node clients for revocation; failed revocations remain tracked.

## Checkout and Telegram navigation

Use a private chat with the bot. `/start` opens the main menu. Choose **Выбрать тариф** (or **Продлить** for an existing subscription), then a term, a payment method and **Оплатить**. The offered terms use multiples of `DEFAULT_SUB_DURATION_DAYS`. Prices use decimal arithmetic and the configured base price with the displayed term discounts. The tariff covers every active node.

```mermaid
sequenceDiagram
  participant U as Telegram user
  participant B as Bot
  participant S as Payment service
  participant P as Selected provider
  participant DB as PostgreSQL
  U->>B: Choose plan and method
  B->>S: Request invoice
  S->>P: Create with random reference and optional return URL
  S->>DB: Save provider, invoice, owner, price and duration
  B-->>U: Payment URL and check button
  U->>P: Pay
  alt Return link or manual check
    U->>B: /start pay_UUID or Проверить оплату
    B->>S: Check owner and reference
  else Signed webhook
    P->>S: Adapter verifies signature and identifies invoice
  end
  S->>P: Look up invoice directly
  P-->>S: ID, status, reference, amount and currency
  opt Verified payment
    S->>DB: Lock and apply once
    opt First successful commit
      S->>B: Send receipt and update invoice
      S->>S: Synchronize nodes
      S->>B: Refresh receipt with available access
    end
  end
```

- A PostgreSQL advisory lock serializes checkout per buyer. Repeated taps reuse the same open, unexpired invoice for two minutes when method, amount, currency and duration match. A later invoice is a separate purchase. If you leave checkout, use **Проверить последний счёт** in the main menu to check the latest open invoice created within 24 hours. A check can still confirm a payment made before expiry.
- New invoices use a random local payment UUID. The return link has the form `https://t.me/<bot_username>?start=pay_<uuid>`. It carries no subscription token. Only the owner may ask the bot to check that payment. Neither the link nor the webhook grants access. The service requires the provider's confirmed status, matching invoice, reference, amount and currency. Unpaid, expired and temporarily unverifiable invoices have separate screens.
- The [Crypto Pay adapter](https://help.send.tg/en/articles/10279948-crypto-pay-api) requests a one-hour USDT invoice with `paid_btn_name=callback` and `paid_btn_url` set to the Telegram return link. For automatic updates configure a public HTTPS POST endpoint at `/webhook/cryptobot`. Preserve the exact request body and `Crypto-Pay-API-Signature` header through your proxy. The adapter verifies the HMAC before looking up the invoice. The body limit is 1 MiB.
- Only the transaction winner attempts a proactive receipt. It edits the tracked invoice when possible and updates the receipt after provisioning. Telegram delivery is best effort. If a send fails or the process stops after commit, open **Моя подписка**. The worker retries node setup hourly. **Обновить** reads the latest saved state. It does not charge the buyer or trigger another extension.
- The bot escapes dynamic HTML, uses UTC dates, acknowledges callback queries, edits the current screen and falls back to a new message if editing fails. Unchanged edits are ignored. Use **Назад** or **Главное меню** to navigate. Old buttons can be replaced by sending `/start`. Admin actions require an ID in `ADMIN_IDS`.
- **Серверы** displays active node names and the user's provisioned access. It does not measure live connectivity. **Моя подписка** shows remaining time, traffic limit per node and a single URL once at least one node is usable. The [Telegram copy button](https://core.telegram.org/bots/api#copytextbutton) is included for URLs up to 256 characters. The URL is also selectable as text.

### Checking the Telegram design

Open [the local gallery](docs/telegram.html) from a checkout to compare 30 sample states. You can switch widths and themes and expand long links. The buttons are inert. The [phone](docs/telegram-mobile.png) and [desktop](docs/telegram-desktop.png) images show the six main layouts. These examples use synthetic data and approximate Telegram rendering. The client controls text size, button appearance and theme.

The bot embeds six PNG headers from `assets/bot` during the Go build. No static server or extra volume is needed. Rebuild after replacing an image. Telegram file IDs are cached per process. Navigation uses [media or caption edits](https://core.telegram.org/bots/api#editmessagemedia) depending on the current photo. Failed photo delivery and oversized captions fall back to formatted text. A text replacement for a photo can require a new message. Receipt updates only edit an existing message. For an oversized receipt the **Открыть ссылку** button opens the full subscription details. URLs longer than the copy button limit are shown in expandable quotes.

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

### Adding a payment method

Implement `payment.PaymentProvider` in a new adapter under `internal/client`. Supply a stable method ID (1–24 lowercase letters, digits, underscores or hyphens), display name, instructions, settlement currency and return-button capability. `Create` returns an opaque external ID, HTTPS payment URL and optional expiry. `Lookup` retrieves the invoice directly and normalizes it to awaiting, confirmed or expired with its merchant reference, ID, decimal amount and currency. Prices have two decimal places. Set `Method.UnitPrice` when a method needs a different base price in its currency. Otherwise the method uses `DEFAULT_SUB_PRICE`. There is no automatic currency conversion.

Only adapters supporting signed HTTP notifications implement `payment.WebhookVerifier`. The server mounts `POST /webhook/<method-id>` for those adapters alone. Register the configured instance in `cmd/bot/main.go` and add adapter contract tests. The registry supplies the method keyboard and verifier routes. The subscription service never selects a payment method. The tests exercise two mock providers with the same external ID.

## Unified subscription endpoint

The bot returns `PUBLIC_BASE_URL/subscription/<opaque UUID>`. `GET` of this URL checks that the entitlement is active and unexpired, then returns newline-separated VLESS URI lines for node clients in `provisioned` state. The endpoint never forwards panel responses, credentials, or administrative URLs. Invalid stored URIs and non-provisioned clients are omitted. The token is an unguessable bearer credential: do not log or publish it.

The VLESS URI is generated from the configured 3x-ui Reality inbound (`publicKey`, SNI, short ID, host and port). The implementation intentionally uses the common text subscription format consumed by Hiddify, v2rayNG, NekoBox and similar clients.

## Layout

```
cmd/bot/              application composition
internal/bot/         Telegram handlers, HTML screens and HTTP routes
internal/payment/     provider interfaces and registry
internal/service/     payment and entitlement lifecycle
internal/repository/  PostgreSQL repositories
internal/client/      Crypto Pay and 3x-ui adapters
internal/migrate/     ordered, lock-protected SQL runner
migrations/           versioned PostgreSQL schema
```

## Configuration

For a new checkout, run `Copy-Item .env.example .env` once and edit the copy. Keep an existing `.env`. Supply `BOT_TOKEN`, `DB_PASSWORD` and, with the default provider enabled, `CRYPTO_API_TOKEN`. Review the other values before starting.

| Setting | Local Go | Docker Compose |
| --- | --- | --- |
| `DB_HOST`, `DB_PORT` | `localhost`, `5432` for PostgreSQL on this machine | Fixed at `postgres`, `5432` on the Compose network |
| `DB_USER`, `DB_PASSWORD`, `DB_NAME` | Match an existing role and database | Shared by both containers. PostgreSQL uses them to initialize an empty volume |
| `DB_SSL_MODE` | `disable` in the local example. `DB_SSLMODE` is an alias | Fixed at `disable` on the development network |
| `PUBLIC_BASE_URL` | `http://localhost:8080` for tests | Use the host-facing URL including the published port |
| HTTP listener | `WEBHOOK_ADDR=:8080` | Fixed at `:8080`, published on `WEBHOOK_PORT` (default 8080) |

Inside the bot container, `localhost` points back to the bot. Compose sets the database address explicitly even when the local file or shell specifies localhost. PostgreSQL has no published host port in the main stack. Use a separate local PostgreSQL instance for local Go development.

Go looks for `.env` beside the executable and its `migrations/` directory, falling back to the project root located from the source for `go run`. To select another local file set `BOT_ENV_FILE` to an absolute path. Process variables override file values. Compose uses shell values before the project `.env` for interpolated variables. Use the canonical keys throughout if mixing environments. After changing Compose variables run `docker compose up -d` to recreate affected containers.

Startup validates database settings, `BOT_TOKEN`, `DEFAULT_SUB_PRICE`, `PUBLIC_BASE_URL` and enabled provider credentials before connecting. Crypto Pay also accepts `CRYPTOBOT_API_URL` and `CRYPTOBOT_TOKEN`. The duration defaults to 30 days and `DEFAULT_SUB_TRAFFIC_GB=0` means unlimited traffic. `ADMIN_IDS` is a comma-separated list of Telegram IDs.

Use an absolute HTTP(S) base URL without credentials, query or fragment. Localhost works on the same machine only. Remote subscribers need a publicly reachable HTTPS address routed to the bot. Telegram uses long polling. Run just one poller per bot token.

| Setting | Behavior |
| --- | --- |
| `BOT_USERNAME` | Optional. Defaults to Telegram's `getMe` username. An explicit value, with or without `@`, must match. The banners show OBHOD VPN. The menu also shows the Telegram display name if it differs. |
| `SUPPORT_URL` | Optional HTTPS link, for example `https://t.me/your_support`. Leave empty to hide support. |
| `CRYPTO_ENABLED` | Defaults to `true`. When false, removes this method, its verification and its webhook. Settle outstanding invoices before disabling it. With no methods the bot still serves existing subscriptions. |
| `CRYPTO_API_URL`, `CRYPTO_API_TOKEN` | Required when enabled. Use a matching app token and API host. The example uses the **live** host. |

### Local checkout test without a public webhook

1. Use a separate Telegram bot from BotFather and an isolated database. Keep production credentials and invoice history separate from testnet. Set `BOT_TOKEN`, leave `BOT_USERNAME` empty or use this test bot's username, and set `PUBLIC_BASE_URL=http://localhost:8080`.
2. Create a test app in [Crypto Testnet Bot](https://t.me/CryptoTestnetBot). Set `CRYPTO_ENABLED=true`, `CRYPTO_API_URL=https://testnet-pay.crypt.bot/api` and `CRYPTO_API_TOKEN` to the **test** app token. Leave its webhook unset. Use test funds only.
3. Start the bot with the local or Docker commands below. Optionally add a disposable 3x-ui node with `/admin`. Without a working node you can verify payment, the saved expiry and retry status.
4. Send `/start`, select a plan and Crypto Bot, and press **Проверить оплату** before paying. Expect an awaiting invoice. Pay in testnet and follow the return button. Press **Start** if Telegram asks. Verify one receipt and the subscription expiry. Reopen the link and check that expiry stays the same.
5. For a second purchase, return manually to the invoice chat after paying and press **Проверить оплату** instead. Verify a single renewal and the same subscription URL if already available. Try **Серверы**, **Как подключиться** and **Обновить**. A phone cannot fetch the development machine's localhost URL. Use a reachable HTTPS base URL for remote imports.

### Configuring nodes

Create server records through `/admin` using:

```
Name: Netherlands
URL: https://panel.example
Username: panel-user
Password: panel-password
Inbounds: 1,2
```

`Inbounds` is optional only for legacy panels; without it the service selects all enabled inbounds. Set it explicitly in production because each node may expose different inbound IDs and Reality settings. Panel credentials live in PostgreSQL; protect database backups and access accordingly.

## Docker development

With Docker Engine, Compose and a configured `.env`, run these commands from the repository root. Telegram initialization needs a valid bot token and network connectivity. A panel is only needed for provisioning.

```powershell
docker compose up --build -d
docker compose ps
docker compose logs --tail 80 bot postgres
docker compose restart bot
```

Compose waits for PostgreSQL health. The bot checks migrations before starting Telegram, HTTP and the worker. Look for `PostgreSQL migrations are current` followed by the worker startup message. Inspect logs if the bot exits. Compose retries failures up to three times.

`docker compose stop`, `docker compose restart bot`, and `docker compose down` preserve the named `postgres_data` volume. Use `docker compose down` then `docker compose up --build -d` to rebuild using that data. Keep the same Compose project name. Changing project names selects a different volume. **Destructive commands** such as `docker compose down -v` or `docker volume rm` can permanently remove database data. Never use them for migration recovery. Changing the password in the file alone cannot change an existing PostgreSQL role.

## Local development

Install Go 1.23.4 or newer and PostgreSQL (tested on 16). Create the database and role matching `.env` and grant permission to create and alter application objects. The normal startup command applies pending migrations automatically.

```powershell
go run ./cmd/bot -migrate-only
go run ./cmd/bot
```

From `cmd/bot`, `go run .` uses the same root configuration and SQL files. For a standalone build, deploy the executable alongside `migrations/`.

## Migrations and recovery

The runner locks one PostgreSQL session with advisory key `918273645` before initializing `schema_migrations`. It reads only `N_description.up.sql` files in numeric order. Each file and its history insert commit in the same transaction. The filename is the version key. SHA-256 covers the file contents after CRLF to LF normalization. Duplicate numeric versions, gaps in recorded history, missing files and changed checksums stop startup. The lock spans all commits and is released before service initialization.

For a new migration add the next higher version, for example `migrations/00007_description.up.sql`. Use transactional SQL without explicit transaction control. Leave applied files unchanged. Review data updates, test a fresh install and an upgrade, then rebuild the image. Down migrations never run automatically.

Migration `00006_payment_checkout.up.sql` converts external invoice IDs to text, retains uniqueness on `(provider, invoice_id)` and adds nullable duration, checkout URL, provider expiry and Telegram message ID. It preserves payment history and the existing `payment_applications` key. Back up before upgrading and allow for a table lock during conversion. Stop the old binary before applying it. Legacy invoices use the provider's original user/duration payload during verification. Old Telegram messages do not gain new buttons retroactively.

### Adopt a database created before migration tracking

Back up the database, stop other writers and confirm which database and schema you are using. The runner compares the six application tables with the released schemas for versions 1 through 5 in `internal/migrate/legacy.txt`. It checks types, nullability, defaults, keys, constraints and index definitions. Customizations such as extra indexes can require manual review. Existing filename-only history gains checksums after verification, preserving timestamps.

With empty or missing history, startup stops and reports the matching version. Check the original deployment records and any data backfills before confirming it. A structural match alone cannot establish that historical updates ran. In particular, version 2 deactivates legacy subscriptions lacking native links and version 5 backfills node clients. Review those effects before upgrading an older database.

Run **only** the command pair for your environment. The example uses version 4. Substitute the exact version reported and verified for your database.

```powershell
# Local
go run ./cmd/bot -baseline 4
go run ./cmd/bot -migrate-only
```

```powershell
# Docker, using the same project and volume as the existing database
docker compose stop bot
docker compose up -d --wait postgres
docker compose build bot
docker compose run --rm bot -baseline 4
docker compose run --rm bot -migrate-only
docker compose up -d bot
```

The baseline command rechecks the schema under the lock, records exactly the verified prefix and exits. Empty databases use normal startup. Incomplete schemas, mismatched versions or nonempty histories cannot be manually baselined. Compare the reported differences with the released SQL and repair the mismatch using reviewed changes or a verified backup before retrying. Never insert history rows by hand.

### Inspect status and recover

```powershell
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

For local PostgreSQL use `psql -h localhost -U postgres -d vpn_bot` with the role and database from your configuration. In either session run

```sql
SELECT current_database(), current_schema(), to_regclass('schema_migrations');
SELECT version, applied_at, checksum FROM schema_migrations ORDER BY applied_at, version;
```

If the first query returns a null relation, history is absent. Skip the second query in that case. Older tracking tables only have `version` and `applied_at` until upgraded.

A failed file rolls back with its history insert. Earlier commits remain. Read the filename and SQLSTATE in the startup error. Resolve the cause (such as permissions or conflicting data), then run `-migrate-only` again. For checksum errors restore the exact original file from version control and put corrections in a new version. Rebuild the Docker image after file changes. Once migration checks pass, start the bot normally.

## Tests

```powershell
go test ./...
go test -race ./...
go vet ./...
```

Use a dedicated PostgreSQL instance for integration tests. A separate Compose project keeps the test service apart from the main stack.

```powershell
docker compose -p vpn-bot-tests -f docker-compose.test.yml up -d --wait
$env:TEST_POSTGRES_DSN='postgres://vpn_test:vpn_test@localhost:54329/vpn_test?sslmode=disable'
go test -count=1 -tags=integration ./internal/migrate ./internal/repository ./internal/service
Remove-Item Env:TEST_POSTGRES_DSN
docker compose -p vpn-bot-tests -f docker-compose.test.yml down
```

## Security and operations

- Put `PUBLIC_BASE_URL` behind TLS and restrict webhook exposure as appropriate.
- Never commit `.env`, panel passwords, tokens, or subscription URLs.
- The database currently stores panel passwords to permit independent nodes; use restricted DB access, encrypted backups, and a managed secret/encryption approach before production scale.
- The endpoint is a bearer URL. Regenerate/revoke subscriptions if it leaks.
- Real-panel/Xray compatibility still needs an isolated opt-in integration environment; HTTP client tests do not prove a tunnel works.

## Troubleshooting

- **Missing configuration:** fill every variable named by the startup error. The old empty-credential PostgreSQL error occurs when configuration was not loaded/validated; it is now prevented before connection.
- **Migration failed:** inspect `docker compose logs bot`; migrations are transactional and are never marked applied after a failure.
- **No configurations returned:** check entitlement expiry, node-client status, the node panel credentials/inbound ID, and worker logs. A failed node does not hide configurations from healthy nodes.
- **Bot runs but cannot provision:** configure an active server record. Payment can succeed with zero working nodes. Access becomes usable when synchronization succeeds.
