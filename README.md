# VPN Bot

A Go Telegram bot that sells one VPN entitlement per user and distributes it across every active, independently managed 3x-ui node. Payments are verified through Crypto Pay and recorded idempotently in PostgreSQL.

## Features

- Telegram tariff and Crypto Pay purchase flow.
- One logical subscription per user; renewals extend its expiry.
- Per-node 3x-ui clients with durable `pending`, `retry`, `provisioned`, `revoking`, and `revoked` state.
- A stable, opaque unified subscription URL that returns valid provisioned VLESS/Reality URI lines.
- PostgreSQL migrations guarded by an advisory lock, Docker Compose, graceful shutdown, and retry/expiry workers.

## Architecture

```mermaid
flowchart LR
  TG[Telegram] --> Bot
  Bot --> Pay[Crypto Pay]
  Pay --> WH[Webhook]
  WH --> DB[(PostgreSQL)]
  DB --> Worker[Node reconciliation]
  Worker --> N1[3x-ui node A]
  Worker --> N2[3x-ui node B]
  Client -->|GET /subscription/token| Endpoint
  Endpoint --> DB
```

`subscriptions` is the entitlement and contains its expiry and stable token. `node_clients` contains one deterministic 3x-ui client identity for each `(subscription, server)` pair, plus its provisioning result. `servers` holds the individual panel URL, login and inbound IDs. `payments` and `payment_applications` retain the existing payment idempotency boundary.

On a confirmed payment the database transaction creates or extends the entitlement exactly once. Provisioning then runs independently for every active server. Success on one server is retained if another server fails; the worker retries pending/retry rows. New active servers are synced to every unexpired entitlement on the worker's next pass. Expiry marks all node clients for revocation; failed revocations remain tracked.

## Unified subscription endpoint

The bot returns `PUBLIC_BASE_URL/subscription/<opaque UUID>`. `GET` of this URL checks that the entitlement is active and unexpired, then returns newline-separated VLESS URI lines for node clients in `provisioned` state. The endpoint never forwards panel responses, credentials, or administrative URLs. Invalid stored URIs and non-provisioned clients are omitted. The token is an unguessable bearer credential: do not log or publish it.

The VLESS URI is generated from the configured 3x-ui Reality inbound (`publicKey`, SNI, short ID, host and port). The implementation intentionally uses the common text subscription format consumed by Hiddify, v2rayNG, NekoBox and similar clients.

## Layout

```
cmd/bot/              application composition
internal/service/     payment and entitlement lifecycle
internal/repository/  PostgreSQL repositories
internal/client/      Crypto Pay and 3x-ui adapters
internal/migrate/     ordered, lock-protected SQL runner
migrations/           versioned PostgreSQL schema
```

## Configuration

Copy `.env.example` to `.env`. Environment variables always take precedence over `.env`; startup searches the current directory and its parents for `.env`, so `go run .` from `cmd/bot` is supported.

Required: `BOT_TOKEN`, `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `CRYPTO_API_TOKEN`, `DEFAULT_SUB_PRICE`, `DEFAULT_SUB_DURATION_DAYS`, and `PUBLIC_BASE_URL`. Startup reports missing variable names before it connects to PostgreSQL. `CRYPTOBOT_TOKEN` and `CRYPTOBOT_API_URL` remain accepted aliases.

`PUBLIC_BASE_URL` must be the externally reachable HTTP(S) base URL. `WEBHOOK_ADDR` is the listening address. `DEFAULT_SUB_TRAFFIC_GB=0` means unlimited traffic.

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

Docker Engine/Compose is the only database prerequisite.

```powershell
Copy-Item .env.example .env
# edit .env: DB_PASSWORD, BOT_TOKEN, CRYPTO_API_TOKEN, PUBLIC_BASE_URL
docker compose up --build -d
docker compose logs -f bot
docker compose logs -f postgres
docker compose restart bot
docker compose down                 # preserves postgres_data
docker compose down -v              # explicitly destroys development data
```

Compose waits for PostgreSQL health. The bot applies each ordered `migrations/*.up.sql` file under a PostgreSQL advisory lock before starting Telegram/webhook work. To rerun the process manually: `docker compose run --rm bot`; applied versions are stored in `schema_migrations`, so it is safe to repeat. The image is multi-stage and runs as an unprivileged user. Port `WEBHOOK_PORT` (default `8080`) exposes both the Crypto Pay webhook and unified subscription endpoint.

Docker starts the application without a real 3x-ui panel. Provisioning begins only after an active, valid server record is configured; do not point development at a production panel.

## Local development

Install Go 1.23 and PostgreSQL, create the database named by `.env`, then run:

```powershell
go run .\cmd\bot
go test ./...
go test -race ./...
go vet ./...
```

For isolated PostgreSQL integration tests:

```powershell
docker compose -f docker-compose.test.yml up -d --wait
$env:TEST_POSTGRES_DSN='postgres://vpn_test:vpn_test@localhost:54329/vpn_test?sslmode=disable'
go test -tags=integration ./internal/repository
docker compose -f docker-compose.test.yml down -v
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
- **Bot runs but cannot provision:** configure an active server record. A running bot does not require a live panel, but a purchase does.
