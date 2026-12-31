# Architecture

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
  Provision --> Master[3x-ui master]
  Master --> Local[Local inbound]
  Master --> Remote[Adopted inbounds]
  DB --> Receipts[Receipt recovery]
  Receipts --> Bot
  DB --> Worker[Node reconciliation]
  Worker --> Provision
  Master -->|private HTTPS feed| Provision
  Provision -->|validated snapshot| DB
  Client -->|GET /subscription/token| Endpoint
  Endpoint --> DB
```

## Data and trust boundaries

- `users.tg_id` identifies the private chat owner. A payment transaction locks the provider invoice and then the user's row, including when there is no subscription yet. It creates or extends the latest entitlement from the later of now and the current expiry. Historical subscriptions remain intact. There is no new uniqueness constraint on historic users' subscriptions.
- `payments` has a local UUID and a unique provider/external invoice pair. The `payment_applications` primary key allows one grant per payment and references the entitlement. The same transaction inserts one `payment_receipts` row. No panel or Telegram call runs inside that transaction.
- `subscriptions` owns the stable bearer token, status and expiry. `servers` holds the public name, inbound IDs, enabled flag and authenticated ciphertext. `node_clients` associates exactly one client with each subscription/server pair. Existing identities are reused. New emails include the full subscription UUID and server ID.
- The public query reads names and enabled IDs without decrypting credentials. Telegram never needs panel passwords. Keep the database private because payment URLs, VPN configurations and subscription tokens still grant access.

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
    S->>DB: Lock, apply once and enqueue receipt
    opt First successful commit
      S->>B: Claim receipt, update invoice and send
      S->>S: Synchronize nodes
      S->>B: Refresh receipt with available access
    end
  end
```

- A PostgreSQL advisory lock serializes checkout per buyer. Repeated taps reuse the same open, unexpired invoice for two minutes when method, amount, currency and duration match. A later invoice is a separate purchase. If you leave checkout, use **Проверить последний счёт** in the main menu to check the latest open invoice created within 24 hours. A check can still confirm a payment made before expiry.
- New invoices use a random local payment UUID. The return link has the form `https://t.me/<bot_username>?start=pay_<uuid>`. It carries no subscription token. Only the owner may ask the bot to check that payment. Neither the link nor the webhook grants access. The service requires the provider's confirmed status, matching invoice, reference, amount and currency. Unpaid, expired and temporarily unverifiable invoices have separate screens.
- The [Crypto Pay adapter](https://help.send.tg/en/articles/10279948-crypto-pay-api) requests a one-hour USDT invoice with `paid_btn_name=callback` and `paid_btn_url` set to the Telegram return link. For automatic updates configure a public HTTPS POST endpoint at `/webhook/cryptobot`. Preserve the exact request body and `Crypto-Pay-API-Signature` header through your proxy. The adapter verifies the HMAC before looking up the invoice. The body limit is 1 MiB.
- The transaction winner can claim the new receipt immediately. Recovery uses the same claim. The bot edits the original invoice when possible, then edits the receipt after provisioning. Users can always reopen **Моя подписка** and refresh the saved status.
- The bot escapes dynamic HTML, uses UTC dates, acknowledges callback queries, edits the current screen and falls back to a new message if editing fails. Unchanged edits are ignored. Use **Назад** or **Главное меню** to navigate. Old buttons can be replaced by sending `/start`. Admin actions require an ID in `ADMIN_IDS`.
- **Серверы** displays active node names and the user's provisioned access. It does not measure live connectivity. **Моя подписка** shows remaining time, traffic limit per node and a single URL once at least one node is usable. The [Telegram copy button](https://core.telegram.org/bots/api#copytextbutton) is included for URLs up to 256 characters. The URL is also selectable as text.

### Adding a payment method

Implement `payment.PaymentProvider` in a new adapter under `internal/client`. Supply a stable method ID (1–24 lowercase letters, digits, underscores or hyphens), display name, instructions, settlement currency and return-button capability. `Create` returns an opaque external ID, HTTPS payment URL and optional expiry. `Lookup` retrieves the invoice directly and normalizes it to awaiting, confirmed or expired with its merchant reference, ID, decimal amount and currency. Prices have two decimal places. Set `Method.UnitPrice` when a method needs a different base price in its currency. Otherwise the method uses `DEFAULT_SUB_PRICE`. There is no automatic currency conversion.

Only adapters supporting signed HTTP notifications implement `payment.WebhookVerifier`. The server mounts `POST /webhook/<method-id>` for those adapters alone. Register the configured instance in `cmd/bot/main.go` and add adapter contract tests. The registry supplies the method keyboard and verifier routes. The subscription service never selects a payment method. The tests exercise two mock providers with the same external ID.

## Receipt recovery

The worker checks up to 25 pending records at startup and every 30 seconds. The first 30 seconds are reserved for the immediate path. A conditional update changes a due row to `sending` before calling Telegram. Successful sends become `sent`. A confirmed rate limit reschedules delivery with at least the provider delay and exponential backoff starting at one minute. After five attempts it becomes `failed`. Other explicit 4xx rejections fail without automatic retries.

A lost response, malformed acknowledgement or send abandoned for five minutes becomes `uncertain`. No second message is sent automatically in those cases. A crash between claim and send may therefore lose a receipt. A failure to edit a sent receipt also does not repeat the original send. Receipt state never changes the entitlement. See [operator checks](operations.md#worker-diagnostics).

## Native master delivery

Staging uses [one controller](operations.md#native-controller). Go owns checkout, grants, expiry, stable tokens and delivery retries. A single encrypted `servers` row identifies the master. The existing `node_clients` row carries the UUID, email, lease, delivery result and last validated feed in its text `config_uri` column. A remote location has no bot database row. Only the master holds its enrollment token, handles replication, tracks outages and retries pending remote deletion.

1. The worker refreshes the master catalog once per pass with a one-minute cache. It selects explicitly allowed local IDs and automatically includes adopted remote inbounds. Eligible entries are enabled, unexpired, subscription-visible VLESS TCP REALITY inbounds. A configured local list prevents accidental inclusion of unrelated local services. Use a dedicated master and one unique key per location.
2. After a grant, lookup verifies ownership by UUID. A new client receives all selected inbound IDs in one operation. Existing clients retain their native subId and UUID. The service reconciles changed expiry, quota and membership and checks the master's readback. Expiration queues deletion on the master even when the catalog is unavailable.
3. A separate cookie-free, redirect-disabled TLS request reads the master's feed using its private subId. The adapter accepts plain text or standard Base64, limits the body to 1 MiB and checks UUID, transport, port, key, SNI and short ID. It requires one entry per target and replaces native fragments containing internal emails with public inbound remarks. The master supplies advertised addresses. Verify them during enrollment.
4. Both the bot and public endpoint read persisted results. A transient delivery failure retains a previously provisioned snapshot for a still-active grant. A configuration failure, revocation or expiration blocks it. Telegram readiness counts delivered configurations, not instant network reachability. A node may be offline while a configuration remains valid. The master can acknowledge writes before remote convergence.

With `MASTER_SUB_URL` unset, independent-panel installations continue to use one job per server and generate one link per job. Never run both writers for one client.

## Provisioning and revocation

After commit, checkout attempts all eligible servers. The worker starts immediately and waits a minute after each batch. It checks up to 500 expirations, schedules up to 500 missing pairs with one insert/select, and reconciles up to 100 due records. Expiration rechecks each deadline and marks the entitlement and its clients for revocation in one statement. An individual failure leaves other records eligible. Renewal requeues work, including previously revoked clients.

A conditional three-minute lease guards a bounded 90-second node attempt. A later payment or state change can supersede an old result. A failed HTTP call cannot roll back working nodes. Transient errors back off from one minute to an hour. Authorization or configuration errors wait six hours. Success schedules a refresh in an hour. The worker recomputes application sync summaries for active subscriptions. Client rows are the source for user-visible access.

On [3x-ui 3.13.5](frankfurt-staging.md), the login form token only authorizes login. The adapter keeps the rotated cookie and fetches the authenticated token at `/csrf-token` before using the panel API. It maps the lookup response's `client.uuid` to the VLESS `id` used for identity checks and updates. The numeric row ID is separate.

The adapter looks up the deterministic email before mutation. Only a successful HTTP response containing `success:false`, explicit `obj:null` and the error suffix ` (record not found)` on client lookup is classified as absence. This narrow assumption follows the upstream [controller](https://github.com/MHSanaei/3x-ui/blob/0b27dd4fab29bb309f10b69ef2b129a43e983048/internal/web/controller/client.go) and [error formatting](https://github.com/MHSanaei/3x-ui/blob/0b27dd4fab29bb309f10b69ef2b129a43e983048/internal/web/controller/util.go). Verify the target panel version before rollout. Generic 404s, login errors and malformed replies cannot authorize creation. An already missing client satisfies revocation.

## Unified subscription endpoint

`GET /subscription/<canonical UUID>` requires an active unexpired entitlement. The service checks server state and the delivery rules above, filters malformed entries, deduplicates and returns newline-separated VLESS links with `Cache-Control: no-store`. Invalid or unavailable subscriptions receive 404. An active subscription without configurations has no usable links. The bot only displays a URL after at least one node is usable.

In independent-panel mode the first selected inbound supplies the TCP/REALITY port, public key, SNI and short ID. The adapter accepts object or JSON-string stream settings and reads the key from `realitySettings.settings.publicKey` or the legacy `realitySettings.publicKey`. The panel hostname must also resolve as the public VPN host. No administration path, username or password belongs in the feed. A disabled node disappears from the feed, but disabling it alone does not revoke already imported credentials. Revoke them on the panel when retiring a node.

## Layout

```
cmd/bot/              application composition
internal/bot/         Telegram handlers, HTML screens and HTTP routes
internal/payment/     provider interfaces and registry
internal/service/     payment and entitlement lifecycle
internal/repository/  PostgreSQL repositories
internal/client/      Crypto Pay and 3x-ui adapters
internal/migrate/     ordered, lock-protected SQL runner
internal/config/      environment validation and profiles
internal/model/       persisted domain records
internal/worker/      subscription and receipt loops
assets/bot/           embedded Telegram banners
migrations/           versioned PostgreSQL schema
```
