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

For a new checkout, run `Copy-Item .env.example .env` once and edit the copy. Keep an existing `.env`. Supply `BOT_TOKEN`, `DB_PASSWORD` and `CRYPTO_API_TOKEN`. Review the other values before starting.

| Setting | Local Go | Docker Compose |
| --- | --- | --- |
| `DB_HOST`, `DB_PORT` | `localhost`, `5432` for PostgreSQL on this machine | Fixed at `postgres`, `5432` on the Compose network |
| `DB_USER`, `DB_PASSWORD`, `DB_NAME` | Match an existing role and database | Shared by both containers. PostgreSQL uses them to initialize an empty volume |
| `DB_SSL_MODE` | `disable` in the local example. `DB_SSLMODE` is an alias | Fixed at `disable` on the development network |
| `PUBLIC_BASE_URL` | `http://localhost:8080` for tests | Use the host-facing URL including the published port |
| HTTP listener | `WEBHOOK_ADDR=:8080` | Fixed at `:8080`, published on `WEBHOOK_PORT` (default 8080) |

Inside the bot container, `localhost` points back to the bot. Compose sets the database address explicitly even when the local file or shell specifies localhost. PostgreSQL has no published host port in the main stack. Use a separate local PostgreSQL instance for local Go development.

Go looks for `.env` beside the executable and its `migrations/` directory, falling back to the project root located from the source for `go run`. To select another local file set `BOT_ENV_FILE` to an absolute path. Process variables override file values. Compose uses shell values before the project `.env` for interpolated variables. Use the canonical keys throughout if mixing environments. After changing Compose variables run `docker compose up -d` to recreate affected containers.

Startup validates the database settings, `BOT_TOKEN`, `CRYPTO_API_URL`, `CRYPTO_API_TOKEN`, `DEFAULT_SUB_PRICE`, and `PUBLIC_BASE_URL` before connecting. Crypto Pay also accepts `CRYPTOBOT_API_URL` and `CRYPTOBOT_TOKEN`. The duration defaults to 30 days and `DEFAULT_SUB_TRAFFIC_GB=0` means unlimited traffic. `ADMIN_IDS` is a comma-separated list of Telegram IDs.

Use an absolute HTTP(S) base URL without credentials, query or fragment. Localhost works on the same machine only. Remote subscribers need a publicly reachable HTTPS address routed to the bot. Configure Crypto Pay to POST to `/webhook/cryptobot` on that public host. Telegram uses long polling.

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

For a new migration add the next higher version, for example `migrations/00006_description.up.sql`. Use transactional SQL without explicit transaction control. Leave applied files unchanged. Review data updates, test a fresh install and an upgrade, then rebuild the image. Down migrations never run automatically.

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
go test -count=1 -tags=integration ./internal/migrate ./internal/repository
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
- **Bot runs but cannot provision:** configure an active server record. A running bot does not require a live panel, but a purchase does.
