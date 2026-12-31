# Operations

## Configuration

Use [.env.example](../.env.example) as the development reference. Set `BOT_TOKEN`, `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DEFAULT_SUB_PRICE` and `PUBLIC_BASE_URL`. The same validation applies to offline commands, which do not start Telegram. Keep secrets in a restricted environment file or inject them at runtime. Do not paste the output of an expanded Compose config into a ticket.

| Setting | Local Go | Docker Compose |
| --- | --- | --- |
| `DB_HOST`, `DB_PORT` | `localhost`, `5432` for PostgreSQL on this machine | Fixed at `postgres`, `5432` on the Compose network |
| `DB_USER`, `DB_PASSWORD`, `DB_NAME` | Match an existing role and database | Shared by both containers. PostgreSQL uses them to initialize an empty volume |
| `DB_SSL_MODE` | `disable` in the local example. `DB_SSLMODE` is an alias | Fixed at `disable` on the private Compose network |
| `PUBLIC_BASE_URL` | `http://localhost:8080` for tests | Use the host-facing URL including the published port |
| HTTP listener | `WEBHOOK_ADDR=:8080` | Fixed at `:8080`, published on 127.0.0.1 via `WEBHOOK_PORT` (default 8080) |

Inside the bot container, `localhost` points back to the bot. Compose sets the database address explicitly even when the local file or shell specifies localhost. PostgreSQL has no published host port in the main stack. Use a separate local PostgreSQL instance for local Go development.

Go looks for `.env` beside the executable and its `migrations/` directory, falling back to the project root located from the source for `go run`. To select another local file set `BOT_ENV_FILE` to an absolute path. Process variables override file values. Compose uses shell values before the project `.env` for interpolated variables. Use the canonical keys throughout if mixing environments. After changing Compose variables run `docker compose up -d` to recreate affected containers.

Startup validates database settings, `BOT_TOKEN`, `DEFAULT_SUB_PRICE`, `PUBLIC_BASE_URL` and enabled provider credentials before connecting. Deprecated provider aliases are `CRYPTOBOT_API_URL` and `CRYPTOBOT_TOKEN`. `ADMIN_IDS` is a comma-separated list of Telegram IDs.

Use an absolute HTTP(S) base URL without credentials, query or fragment. Localhost works on the same machine only. Remote subscribers need a publicly reachable HTTPS address routed to the bot. Telegram uses long polling. Run just one poller per bot token.

| Setting | Behavior |
| --- | --- |
| `BOT_USERNAME` | Optional. Defaults to Telegram's `getMe` username. An explicit value, with or without `@`, must match. The banners show OBHOD VPN. The menu also shows the Telegram display name if it differs. |
| `SUPPORT_URL` | Optional HTTPS link, for example `https://t.me/your_support`. Leave empty to hide support. |
| `CRYPTO_ENABLED` | Defaults to `true`. When false, removes this method, its verification and its webhook. Settle outstanding invoices before disabling it. With no methods the bot still serves existing subscriptions. |
| `CRYPTO_API_URL`, `CRYPTO_API_TOKEN` | Required when enabled. Use a matching app token and API host. The example uses the **live** host. |

| Additional setting | Behavior |
| --- | --- |
| `DEFAULT_SUB_PRICE` | Positive decimal, up to 9 integer and 2 fractional digits. The 1, 3, 6 and 12 unit offers use 0%, 10%, 15% and 20% discounts. The only configured adapter charges USDT. |
| `DEFAULT_SUB_DURATION_DAYS`, `DEFAULT_SUB_TRAFFIC_GB` | Optional. 1–36500 days per unit (default 30) and 0–8589934591 GiB per node (default 0, unlimited). |
| `MASTER_SUB_URL` | Optional private HTTPS subscription prefix on the controller hostname, including the configured path but no client ID. Requires `PANEL_KEY`. See [native controller](#native-controller). |
| `PANEL_KEY` | Standard Base64 of 32 random bytes. Required for any stored server or profile file. |
| `PANEL_PREVIOUS_KEY` | Old key for the offline rotation command only. Leave unset at runtime. |
| `PANEL_PROFILES_FILE` | Optional JSON file for admin registration. Relative paths resolve from the project or image root. |
| `BOT_IMAGE`, `APP_DB_USER`, `APP_DB_PASSWORD` | Required by [the release overlay](deployment.md) only. |

Use positive numeric IDs in `ADMIN_IDS`. Leave empty to disable admin access. Remote provider and new panel URLs require HTTPS. HTTP is allowed for loopback fixtures. `PANEL_SUB_PORT` and global panel credentials no longer configure nodes. Payment returns use the username from Telegram, so a webhook is optional.

## Panel credentials

Generate a unique key per installation with a secure random generator. For example, on a private terminal `openssl rand -base64 32` produces a value for `PANEL_KEY`. Save it in a password manager or secret store separate from database backups. Never print it in shared logs. Protect the host and Docker daemon because operators with container inspection rights can see environment variables.

### Upgrade and rotate

1. Stop all writers. Take and test an encrypted backup. Keep the matching key for every retained snapshot. For a first conversion supply the new `PANEL_KEY` and leave `PANEL_PREVIOUS_KEY` empty. For a rotation, supply the existing key as `PANEL_PREVIOUS_KEY` and a newly generated `PANEL_KEY`.
2. Run the following in the same project as the target database. With local Go use `go run ./cmd/bot -encrypt-panels`. With a release image use the release Compose flags and omit the build.

```powershell
docker compose stop bot
docker compose up -d --wait postgres
docker compose build bot
docker compose run --rm bot -encrypt-panels
```

3. After success remove `PANEL_PREVIOUS_KEY` from the process and environment file. Recreate the bot with `docker compose up -d --wait bot`. Check readiness and the counts below. Keep the old key offline until all backups encrypted under it expire.

The command applies pending migrations first. Migration 7 adds storage but leaves all existing server records untouched. The conversion locks the servers table, authenticates any existing ciphertext, then seals the panel URL, username, password and original API secret with [AES-256-GCM and a random nonce](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce). The server ID is authenticated. The old fields are blanked in the same transaction. Rotate before 2³² seals under one key.

A key mismatch or corrupt record aborts conversion. Stop, verify key versions and restore a matching backup in isolation if necessary. After an interrupted rotation verify which key authenticates before retrying. Do not clear records or generate a replacement key to recover lost data. The old binary cannot use encrypted rows. Old backups, WAL and earlier Telegram messages may still contain secrets. Restrict access, rotate previously disclosed panel logins and use a new profile when registering a replacement node.

### Native controller

Use the [native architecture](architecture.md#native-master-delivery) for a dedicated 3x-ui 3.13.5 master. Back up PostgreSQL, both panel databases, keys and deployment settings before cutover. Check that there is exactly one server record, enabled, with encrypted HTTPS credentials and explicit local inbound IDs. Multiple independent server records require a separate identity and data migration. Do not delete them to pass validation.

Enable HTTPS subscription serving on the master and allow access only from the application network. Set `MASTER_SUB_URL` in the protected environment to that listener's HTTPS base and private subscription path. The hostname must match the encrypted controller URL. Keep `PUBLIC_BASE_URL` unchanged. Never place the private prefix or native subId in a Telegram message or proxy logs. Recreate only the bot with the updated Compose file. Use one poller.

For each new location, follow [bootstrap and registration](../deploy/README.md#register-with-a-native-master). Verify the selected tag and remote address, public remark, independent REALITY key and native subscription visibility. Do not add a PostgreSQL server, panel profile or Telegram entry for it. The master owns its enrollment and remote state. New purchases use the refreshed catalog. Existing grants pick up membership on their next successful reconciliation, normally within one hour plus batch time. Verify a sample feed over trusted HTTPS and refresh the saved subscription in the client. The bot's admin menu retains statistics.

To roll back to independent mode, stop the bot, verify a backup and the original local-only IDs, restore the previous image and environment, and reconcile affected jobs. The independent worker will detach remote bindings. A multiline snapshot cannot be read by the old binary until replaced. Plan a maintenance window and confirm the same public token still returns the local configuration. Never rewind the payment database to revert an image.

### Register a node

The following profile form is for independent-panel installations or initial controller setup before enabling native mode.

Set `PANEL_PROFILES_FILE=secrets/panels.json` and create that local file outside version control. The dedicated `secrets/` directory is mounted read-only at `/app/secrets`. Grant read access to UID 65532 and keep unrelated secrets out of the directory. Use your actual panel prefix and credentials in place of these placeholders.

```json
{
  "node_1": {
    "url": "https://panel.example.invalid/private-prefix",
    "username": "<panel login>",
    "password": "<panel password>"
  }
}
```

Restart or recreate the bot to load profiles. Open `/admin` in a private chat, choose **Добавить сервер** and send only public metadata and the profile alias.

```text
Name: Netherlands
Profile: node_1
Inbounds: 1,2
```

The alias accepts 1–64 ASCII letters, digits, underscores or hyphens. Use positive inbound IDs specific to the node. Omission selects all enabled inbounds. Set the first one explicitly to a compatible TCP/REALITY inbound. The host part of the panel URL must be a suitable public VPN address. The file is an import source. Editing it does not change existing rows. Once registered, unset the variable and remove the plaintext file securely if no longer needed. Protect any retained copy. Verify configuration on a disposable panel before onboarding users.

## Container operations

```powershell
docker compose logs -f bot
docker compose logs -f postgres
docker compose restart bot
docker compose stop
docker compose up -d --wait
docker compose down
docker compose up --build -d --wait
```

Run commands individually. Stop, restart, down and rebuild preserve the named volume in the same Compose project. Changing the directory or project name can select a different volume. **Destructive** commands such as `docker compose down -v` or `docker volume rm` can erase the database. Never use them for migration recovery. PostgreSQL initialization variables apply to an empty volume only. Changing a password in the file does not change the stored role password.

## Migrations and recovery

The runner locks one PostgreSQL session with advisory key `918273645` before initializing `schema_migrations`. It reads only `N_description.up.sql` files in numeric order. Each file and its history insert commit in the same transaction. The filename is the version key. SHA-256 covers the file contents after CRLF to LF normalization. Duplicate numeric versions, gaps in recorded history, missing files and changed checksums stop startup. The lock spans all commits and is released before service initialization.

For a new migration add the next higher version, for example `migrations/00008_description.up.sql`. Use transactional SQL without explicit transaction control. Leave applied files unchanged. Review data updates, test a fresh install and an upgrade, then rebuild the image. Down migrations never run automatically.

Migration `00006_payment_checkout.up.sql` converts external invoice IDs to text, retains uniqueness on `(provider, invoice_id)` and adds nullable duration, checkout URL, provider expiry and Telegram message ID. It preserves payment history and the existing `payment_applications` key. Back up before upgrading and allow for a table lock during conversion. Stop the old binary before applying it. Legacy invoices use the provider's original user/duration payload during verification. Old Telegram messages do not gain new buttons retroactively.

### Adopt a database created before migration tracking

Back up the database, stop other writers and confirm which database and schema you are using. The runner compares the historical application tables with the released schemas for versions 1 through 5 in `internal/migrate/legacy.txt`. It checks types, nullability, defaults, keys, constraints and index definitions. Customizations such as extra indexes can require manual review. Existing filename-only history gains checksums after verification, preserving timestamps.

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
# Convert legacy server credentials before starting the bot.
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

## Worker diagnostics

Run these in the database session above. They avoid printing personal links, invoice references or credentials.

```sql
SELECT count(*) FILTER (WHERE panel_credentials IS NULL) AS unconverted, count(*) AS total FROM servers;
SELECT state, count(*), min(updated_at) FROM payment_receipts GROUP BY state;
SELECT status, last_sync_error IN ('configuration','transient') AS classified,
       count(*), min(next_sync_at) FROM node_clients GROUP BY 1,2;
SELECT sync_status, count(*) FROM payment_applications GROUP BY sync_status;
```

- **No access after payment**. Check active server count, inbound IDs, supported panel response and worker logs. A receipt and a working VPN configuration are separate outcomes. See [retry timing](architecture.md#provisioning-and-revocation).
- **Missing receipt**. Inspect pending age and Telegram availability. Investigate `failed` and `uncertain` manually. Check subscription status with the owner before any manual contact. Never reapply the payment to resend a notification.
- **No readiness**. Confirm database address, key version, migration errors, Telegram authentication and listener port. `GET /healthz` checks HTTP and a bounded database ping. It does not probe providers or tunnels.
- **Remote imports fail**. Check public DNS, HTTPS and proxy paths. A phone cannot reach the developer machine via its own localhost. Do not share real links in issue reports.
