# OBHOD VPN bot

A Go service for selling renewable VPN access through a Russian-language Telegram bot. One subscription gives a user one stable URL for all successfully provisioned active nodes. The application is an MVP. [Two-location staging](docs/amsterdam-staging.md) is functional. See the [roadmap](ROADMAP.md) for production checks.

## Features and architecture

- Private Telegram menus, six embedded banners, manual invoice checks, return links, an optional signed webhook and administrator controls.
- Provider-independent checkout with a Crypto Pay adapter. PostgreSQL records the grant and queues a receipt in one transaction. Retryable node work runs independently of message delivery.
- One [native 3x-ui master](docs/operations.md#native-controller) distributes a client across locations. PostgreSQL stores encrypted controller credentials and a verified VLESS/REALITY snapshot behind the original subscription URL. Independent panels remain supported for existing installations.

`cmd/bot` wires a modular monolith. Telegram and HTTP handlers call services that use PostgreSQL repositories and external adapters. See the [architecture and checkout flow](docs/architecture.md) for diagrams, table relationships, adapter contracts and worker behavior.

The project uses Go 1.27.5, telebot v3, pgx v5, PostgreSQL 16, Docker Buildx and Docker Compose. CI reads the Go version from [go.mod](go.mod).

## Quick start

Use a **separate test bot** from [BotFather](https://t.me/BotFather). Run one poller per token. For the container workflow install Docker with Linux containers and recent Compose v2 or v5. No host PostgreSQL or live panel is required.

From the repository root in PowerShell, create a local file only if absent.

```powershell
if (!(Test-Path .env)) { Copy-Item .env.example .env }
```

Set `BOT_TOKEN`, a unique `DB_PASSWORD` and `CRYPTO_ENABLED=false` for a first run without checkout. The sample provider URL is **live**. To test payments, follow the [testnet instructions](TESTING.md#local-checkout-test-without-a-public-webhook). Review [configuration and panel setup](docs/operations.md#configuration) before adding nodes.

**Upgrading an existing installation?** Back up first. Migration 7 preserves plaintext server records for explicit [offline encryption](docs/operations.md#panel-credentials). Normal startup refuses unconverted records. Keep your original Compose project name and database volume.

### Docker Compose

```powershell
docker compose config --quiet
docker compose up --build -d --wait
docker compose ps
Invoke-WebRequest http://localhost:8080/healthz
docker compose logs -f bot
```

Expect HTTP 204 after the bot initializes and PostgreSQL responds. The development stack publishes HTTP on loopback only. PostgreSQL stays on the Compose network. See [operations](docs/operations.md) for logs, restarts, backup and recovery. The [release guide](docs/deployment.md) covers GHCR, the release overlay, HTTPS and rollback. Nothing deploys to a VPS automatically.

### Local Go

Install the declared Go toolchain and provide a separate PostgreSQL 16 database with schema ownership. Set `DB_HOST=localhost` and match the database credentials. Compose always uses `postgres:5432` internally. Stop any other poller using the same token.

```powershell
go run ./cmd/bot
```

### Database migrations

Startup checks ordered migration files and their checksums under a PostgreSQL advisory lock. Each pending file commits together with its history row. For migration-only execution use `go run ./cmd/bot -migrate-only` or `docker compose run --rm bot -migrate-only`. Read [legacy adoption and failure recovery](docs/operations.md#migrations-and-recovery) before baselining an existing schema.

### Testing and maintenance

```powershell
go test ./...
go test -race ./...
go vet ./...
```

[VPN node bootstrap](deploy/README.md) · [Verification guide](TESTING.md) · [Telegram gallery](docs/telegram.html) · [Roadmap](ROADMAP.md) · [Private vulnerability reporting](SECURITY.md)
