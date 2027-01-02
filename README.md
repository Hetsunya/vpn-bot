# OBHOD VPN bot

A Go service for selling renewable VPN access through a Russian-language Telegram bot. One subscription gives a user one stable URL for all successfully provisioned active nodes. The application is an MVP. [Stage 4.3](docs/stage-4.3.md) verified both public routes and preserved the two-location subscription. See [control plane isolation](docs/control-plane-isolation.md) and [release and rollback](docs/staging-release.md). See the [roadmap](ROADMAP.md) for production checks.

## Features and architecture

- Russian Telegram menus, a prepaid-period indicator, inline subscription keys, manual invoice checks, return links, optional signed webhook and admin statistics.
- An [embedded Happ and INCY guide with previews](docs/telegram-ux.md) for Android, iOS, Windows, macOS and Linux. Route both `GET /connect/<token>` and `GET /subscription/<token>` through the [same protected HTTPS ingress](docs/operations.md#device-guide-ingress).
- Provider-independent checkout with a Crypto Pay adapter. PostgreSQL records the grant and queues a receipt in one transaction. Retryable node work runs independently of message delivery.
- One [native 3x-ui master](docs/operations.md#native-controller) distributes a client across locations. PostgreSQL stores encrypted controller credentials and a verified VLESS/REALITY snapshot behind the original subscription URL. Independent provisioning is retired. The controller handles remote synchronization. Go delivers business intent through a separate leased job.

`cmd/bot` wires a modular monolith. Telegram and HTTP handlers call services that use PostgreSQL repositories and external adapters. See the [architecture and checkout flow](docs/architecture.md) for diagrams, table relationships, adapter contracts and worker behavior.

The project uses Go 1.27.5, telebot v3, pgx v5, PostgreSQL 16, Docker Buildx and Docker Compose. CI reads the Go version from [go.mod](go.mod).

**Commercial launch remains blocked.** Crypto Pay is retained by decision. Telegram digital payment policy remains unresolved. Review the [audit register](docs/architecture-audit.md) and [implementation log](docs/stage-4.1-progress.md) before rollout.

## Quick start

Use a **separate test bot** from [BotFather](https://t.me/BotFather). Run one poller per token. For the container workflow install Docker with Linux containers and recent Compose v2 or v5. No host PostgreSQL or live panel is required.

From the repository root in PowerShell, create a local file only if absent.

```powershell
if (!(Test-Path .env)) { Copy-Item .env.example .env }
```

Set `BOT_TOKEN`, a unique `DB_PASSWORD` and `CRYPTO_ENABLED=false` to work without checkout. Configure `PANEL_KEY`, `MASTER_SUB_URL`, `MASTER_TOPOLOGY` and `MASTER_TARGETS` using the [controller guide](docs/operations.md#native-controller). The provider sample URL is live. Use [isolated tests](TESTING.md). For an existing installation read the [upgrade and rollback gate](docs/operations.md#stage-41-upgrade-gate) first. Preserve the published origin, database volume and Compose project.

### Docker Compose

```powershell
docker compose config --quiet
docker compose build bot
docker compose up -d --wait postgres
# Empty database only, using protected controller JSON on stdin
Get-Content -Raw $controllerFile | docker compose run --rm -T bot -init-controller
docker compose up -d --wait
docker compose ps
Invoke-WebRequest http://localhost:8080/healthz
docker compose logs -f bot
```

Expect HTTP 204 when the listener and PostgreSQL respond. Check /workersz separately. The development stack publishes HTTP on loopback only. PostgreSQL stays on the Compose network. See [operations](docs/operations.md) for logs, restarts, backup and recovery. The [release guide](docs/deployment.md) covers GHCR, the release overlay, HTTPS and rollback. Nothing deploys to a VPS automatically.

### Local Go

Install the declared Go toolchain and provide a separate PostgreSQL 16 database with schema ownership. Set `DB_HOST=localhost` and match the database credentials. Compose always uses `postgres:5432` internally. Stop any other poller using the same token.

```powershell
# On an empty database, first supply the same protected controller JSON
Get-Content -Raw $controllerFile | go run ./cmd/bot -init-controller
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
