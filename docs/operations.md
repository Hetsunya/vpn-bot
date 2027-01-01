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
| `DEFAULT_SUB_DURATION_DAYS`, `DEFAULT_SUB_TRAFFIC_GB` | Optional. 1–36500 days per unit (default 30) and only 0 for unlimited traffic. |
| `MASTER_SUB_URL` | Required private HTTPS subscription prefix on the controller hostname, including the configured path but no client ID. Requires `PANEL_KEY`. See [native controller](#native-controller). |
| `PANEL_KEY` | Standard Base64 of 32 random bytes. Required for the native controller. |
| `PANEL_PREVIOUS_KEY` | Old key for the offline rotation command only. Leave unset at runtime. |
| `MASTER_TOPOLOGY`, `MASTER_TARGETS` | Required explicit role and approved public destinations. |
| `CRYPTO_APP_ID` | Required positive application ID when enabled. Use the exact live or testnet API root and its own token. |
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

A key mismatch or corrupt record aborts conversion. Stop, verify key versions and restore a matching backup in isolation if necessary. After an interrupted rotation verify which key authenticates before retrying. Do not clear records or generate a replacement key to recover lost data. The old binary cannot use encrypted rows. Old backups, WAL and earlier Telegram messages may still contain secrets. Restrict access, rotate previously disclosed panel logins and verify any replacement directly through the master.

### Native controller

Use one encrypted controller row. For **empty installations only**, supply a protected UTF-8 JSON object on stdin to `-init-controller`. For example, an isolated combined fixture uses the following shape.

```json
{"Name":"master","PanelURL":"https://master.example/private","PanelUsername":"fixture","PanelPassword":"fixture","InboundIDs":[1]}
```

Use a secret source outside the repository. Do not pass real credentials on the command line. Use `MASTER_SUB_URL=https://master.example/feed` with the master's actual private HTTPS prefix, never a client ID. Use the same hostname as the panel. Keep management and native subscriptions private. For this fixture use `MASTER_TOPOLOGY=combined` and `MASTER_TARGETS=1=fra.example:443,2=ams.example:443`. For a remote-only fixture use `InboundIDs: []`, `MASTER_TOPOLOGY=remote-only` and `MASTER_TARGETS=2=ams.example:443`. No role is inferred. Deployment of the latter is deferred.

Keys are positive **master inbound IDs**. Approve only public destinations with the real inbound ports. Require safe public remarks, distinct REALITY keys, valid server names and nonempty short IDs. Confirm the full sanitized feed against a synthetic client. Use [native registration](../deploy/README.md#register-with-a-native-master) for enrollment. Update the policy and recreate the application with the approved list. Verify convergence and remote pending operations. Missing locations, unexpected bindings or unapproved eligible remotes require review. Resolve drift in the master and policy. Do not delete rows or clear memberships to silence errors. A bad catalog can delay even a requested removal. Keep the download denial in place and escalate native enforcement.

### Stage 4.1 upgrade gate

Migrations 8 and 9 are forward-only. Files 1–7 stay unchanged. Fence all writers, preserve matching PostgreSQL, master, node and key backups, and validate on a restored copy before rollout. Reject ambiguous identities and keep pending revocations. No mixed-version workers. A previous binary may refuse the new migration ledger and cannot enforce holds. After any new writes, keep writers fenced and fix forward or use a tested compatible native image. Never delete migration history or rewind accepted payments. A coordinated pre-cutover restore is an option only before new writes and after reconciling provider activity.

1. Preserve the exact existing `PUBLIC_BASE_URL` including IP and port. Inventory the actual job email and UUID, private panel subId, public token, deadlines and outstanding removals securely. Check one active encrypted controller, no duplicate jobs or current grants, no conflicting active removals and no missing active identities. A conflict requires operator reconciliation before migration. Never substitute the legacy database sub_id for the native one.
2. On the isolated copy verify UTC provenance, both encrypted panel state and application key, the explicit role and the entire approved catalog. Confirm historical provider environment and account independently. Disable all other writers and external notifications on the copy. Never point a clone at live external services.
3. Migration 8 installs the suspension history, revision trigger, uniqueness constraints, leases, period and snapshot metadata. Historical snapshots need fresh validation. No invented start dates. Migration 9 adds order provenance, settlement cursor, review and evidence. It leaves historical orders unbound. Apply with `-migrate-only`. Compare before and after identities, counts and deadlines. Test control of pending operations and full feed refresh before exposure. Account attribution and review are described below.
4. Production cutover, backup automation and any physical drops require separate approval. This branch is not a deployment instruction.

### Local owner actions

Only the trusted host operator with database access may invoke `-subscription-action`. Require a single positive owner ID in `ADMIN_IDS` in the maintenance process. The actor is an audit assertion checked against that allowlist. OS and secret access are the authentication boundary. Restrict command access and retain operator logs. No HTTP or Telegram mutation endpoint exists.

Feed one JSON record such as `{"SubscriptionID":"00000000-0000-4000-8000-000000000001","Actor":42,"Reason":"synthetic drill"}` on stdin. Use an internal subscription ID, never a bearer link. Keep reasons free of secrets. Use `docker compose run --rm -T bot -subscription-action suspend` with the same configuration and protected input. These commands apply pending migrations first. Use them only on a qualified schema.

| Action | Required follow-up |
| --- | --- |
| `suspend` | Downloads stop at commit. Confirm master absence and node enforcement independently. Paid time continues and purchases cannot restore access. |
| `restore` | Release the hold explicitly. Only a paid current grant can provision. |
| `rotate-url` | Change public token only. Existing tunnels can continue. |
| `replace-credentials` | Invalidate public token, queue old UUID removal and replace tunnel and private feed identities. Verify old UUID rejection on every node after sync. A held user remains held. |

### Settlement recovery

Configure `https://pay.crypt.bot/api` or `https://testnet-pay.crypt.bot/api` with the corresponding app ID and token. Never swap environments in the same ledger. Provider invoice uniqueness still spans the provider. Telegram policy is an unresolved launch risk. Disabling Crypto Pay also stops recovery for it.

For pre-v9 active or expired invoices, compare the account, environment, order, owner, invoice ID, price, asset, term and payload against trusted historical records. Only after independent proof, a reviewed maintenance transaction may bind a blank `provider_account` once to the exact API base followed by `#` and the decimal app ID. Leave uncertain rows held. Historical paid or processing rows without applications need deliberate accounting review. Never manufacture an application to clear a warning.

Check `settlement_review` for unseen invoices, mismatches and orders stuck in creating or uncertain. Reconcile under restricted access against provider history and the original reservation. Preserve evidence and record the disposition before marking resolved. An unmatched payment alone cannot establish entitlement. Ambiguous create results block a matching retry. If proven unissued, close that reservation under reviewed maintenance. If charged without a binding, require a reviewed ledger repair or refund, never another blind create. Inspect recovery again after restoring a database. Verify `settlement_evidence` and `payment_applications` against charges. A receipt is independent.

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
SELECT min(pending_since), count(*) FILTER (WHERE lease_until < now()) FROM node_clients;
SELECT reason, count(*), min(reported_at) FROM settlement_review WHERE resolved_at IS NULL GROUP BY reason;
SELECT status, count(*), min(check_after) FROM payments WHERE status IN ('active','expired','creating','uncertain') GROUP BY status;
```

- **No access after payment**. Check active server count, inbound IDs, supported panel response and worker logs. A receipt and a working VPN configuration are separate outcomes. See [retry timing](architecture.md#provisioning-and-revocation).
- **Missing receipt**. Inspect pending age and Telegram availability. Investigate `failed` and `uncertain` manually. Check subscription status with the owner before any manual contact. Never reapply the payment to resend a notification.
- **No readiness**. Confirm database address, key version, migration errors and listener port. `GET /healthz` checks HTTP and a bounded database ping. It does not probe providers or tunnels.
- **Remote imports fail**. Check public DNS, HTTPS and proxy paths. A phone cannot reach the developer machine via its own localhost. Do not share real links in issue reports.

## Private health and production checks

Use `/livez` for listener liveness, `/healthz` for database readiness and `/workersz` for recent successful expiration and delivery passes. Check settlement, receipt and native node progress separately. Alert on stale workers, repeated configuration failures, overdue work (initial warning at five minutes), unexpected reviews and expired leases. Compose uses unless-stopped restart policies. A health check alone does not restart a hung process. Rehearse host recovery.

Before launch, verify allowlists, hardened SSH, TLS renewal and certificate verification, least-privilege database and secret access, key rotation, encrypted backups and cold recovery. Keep management and diagnostics private. Expose only required HTTPS routes. Enforce per-source limits at the trusted edge in addition to the application's bounded concurrent requests. Suppress bearer paths, request bodies and sensitive SQL parameters in proxy, database and monitoring logs. Do not cache subscription responses.

## Staging follow-up

See [Stage 4.1.1](stage-4.1.1-staging-validation.md). Independently alert on consecutive failures, age of the last validated snapshot and oldest pending master work. A recent worker pass can be empty during backoff even while downloads return 503. Check authenticated catalog access with a fresh session before attributing failures to policy drift. Never relax snapshot authorization or change the customer identity to recover a session.

For a native deletion mismatch, check both the master ticket and actual receiver memberships. A revoked application job does not prove remote cleanup. Preserve the ticket and evidence. Follow the [3.13.5 recovery procedure](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/operations/multi-node.mdx#L276-L310). Never clear queue rows directly. The exception granted for the verified Stage 4.1.1 test record does not authorize any future receiver edits.

## Device guide ingress

The [1 January 2027 read-only check](stage-4.2.2-validation.md) found the guide route but no feed route. Restore both on the same HTTPS listener before testing imports. Preserve `PUBLIC_BASE_URL`, certificate, port, tokens and management restrictions. Use the existing `subscription` zone (2 requests/s per IP). Inside the existing 8443 server, replace overlapping public path locations with one restricted pair. Keep the existing TLS directives. Example for the staging root origin:

```nginx
access_log off;
error_log /dev/null;
limit_req_status 429;

location ~ "^/(connect|subscription)/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$" {
    if ($request_method != GET) { return 405; }
    limit_req zone=subscription burst=10 nodelay;
    proxy_cache off;
    proxy_pass http://127.0.0.1:8080;
}

location / { return 404; }
```

1. Save the current config privately. Check for duplicate locations and any inherited caching or path logging. Preserve application CSP, no-store and no-referrer. Never submit bearer URLs to external checkers. Keep health, webhook, panel and admin paths closed on this listener.
2. Run `nginx -t` before any approved reload. If it fails, stop and correct the candidate. A syntax pass alone cannot verify routing. Check both HTTPS paths with an authorized synthetic token and compare to the loopback upstream without printing either URL. Expect guide 200 with a working reload after the new app is deployed, feed 200 with both expected configurations, invalid token 404, unrelated paths 404, non-GET denied. Check temporary 503 handling in isolated fixtures only.
3. Before any Compose recreation reconcile the running local image with the release overlay. Keep one writer and preserve the current image and configuration. Pin a reviewed, CI-verified digest for the intended revision. The old `BOT_IMAGE` points to 4.1.2. Do not run that overlay unchanged.
4. For rollback use the saved compatible pre-upgrade image and configuration with the validated two-route proxy. Never restore the known guide-only routing error. No schema change or database rollback is involved.
