# Architecture

One Go process, one PostgreSQL database and one 3x-ui 3.13.5 master serve a stable public subscription. Frankfurt remains the combined control and traffic host. Amsterdam is a native remote. No infrastructure changes are implied by this implementation.

```mermaid
flowchart LR
  TG[Telegram] <-->|poll and receipts| Go[Go monolith]
  Browser[Device guide] -->|HTTPS connect| Go
  Buyer[VPN client] -->|HTTPS subscription| Go
  Pay[Crypto Pay] -->|signed notification| Go
  Go -->|create, lookup, paid history| Pay
  Go <--> PG[(PostgreSQL)]
  PG -->|revision and lease| Worker[Go delivery worker]
  Worker -->|private HTTPS| Master[3x-ui master]
  Master -->|validated private feed| Worker
  Worker -->|snapshot| PG
  Master -->|combined only| Local[Local Xray]
  Master -->|native sync| Remote[Remote 3x-ui and Xray]
  Buyer --> Remote
  Buyer --> Local
```

## Control host without VPN traffic

A dedicated controller runs the same Go, PostgreSQL, nginx and 3x-ui services. Omit the local Xray inbound and its two edges above. Keep the master feed private and require at least one approved, adopted remote. The public origin and client identities must survive placement changes. See [policy and network requirements](control-plane-isolation.md) and the [failure matrix](stage-4.3.md#architecture-and-failure-boundaries).

## Data and trust boundaries

- PostgreSQL owns Telegram users, order terms, applications, receipts and paid deadlines. Only the local operator can request holds and rotations. All normal database sessions use UTC. Historical timestamp columns keep their original types. The last tariff is a term in days, independent of total remaining time. Renew at the later of now and the paid deadline. Start a new known period on creation or expired renewal. Leave unknown historical starts null on early renewal.
- One encrypted `servers` row identifies the controller. Each grant has one `node_clients` job. Retain the actual panel email on that row. The business email and legacy `subscriptions.sub_id` need not match the master. Learn the existing private subId on a matching UUID, preserve it for restoration, and keep it separate from the public token.
- The panel owns inbound inventory, synchronization to nodes and runtime enforcement. The application cannot assert that a disconnected node has applied a removal. Monitor native pending synchronization separately. Unlimited traffic and time-only access are the only supported policy.

## Checkout and Telegram navigation

The provider registry supplies offers, creation, lookup and optional authenticated notifications and history. Production wiring uses Crypto Pay only. Account identity combines the exact API base with the expected app ID, checked via getMe before use. An order reserves an opaque UUID and immutable buyer, account, currency, amount and term before creation. Its versioned payload binds those fields by digest. This digest identifies terms. Authentication comes from TLS, the provider token, signed webhook verification and a fresh lookup.

A buyer lock serializes short reservation transactions. Concurrent callers reuse the invoice or wait for binding. Uncertain creations block identical checkout until reviewed. No provider idempotency or payload lookup is assumed. The sweep checks up to 20 due orders including recently closed invoices and one page of 50 paid IDs with a five-entry overlap, advancing a durable offset and wrapping at the end. Missed pages are revisited. Lookup failures back off. History is discovery only. A matching provider lookup passes through the same verifier as manual and webhook checks. See [settlement operations](operations.md#settlement-recovery).

The transaction locks the payment then the buyer and current grant. A unique application, evidence, entitlement, scheduled job and pending receipt commit together. Duplicate manual checks and webhooks cannot extend twice. The webhook waits for durable processing, never for a panel or Telegram send.

Telegram private callbacks update the current message. A per-message guard coalesces overlapping taps. The displayed progress uses the full verified period. Only a safe snapshot supplies the key. Telegram presents one subscription. Location selection stays in the client. See [screen states and return paths](telegram-ux.md#screens-and-navigation).

## Receipt recovery

Telegram initialization retries independently. Only the receipt worker claims committed notifications. Ambiguous sends become uncertain for manual review. Receipt delivery cannot grant access. Telegram administration is statistics-only.

## Native master delivery

Explicit combined mode requires approved local inbound IDs. Remote-only requires none and at least one approved eligible remote. Both require a complete publication policy matching the native catalog. The controller reads enabled VLESS TCP REALITY inbounds, validates unique public keys, public names, destinations and ports, then attaches missing memberships. It refuses to detach unexpected bindings. The short shared catalog cache lasts one minute. Approval changes reschedule provisioned jobs on startup. A grant is delivered only after the master identity, deadline, membership and every feed entry validate. Publish location remarks instead of internal email fragments.

## Provisioning and revocation

A database trigger increments desired revision and sets work due in the business transaction. A running lease stays in place. One worker claims one job at a time for two minutes with a unique owner. Attempts last up to 75 seconds within a 90-second, 50-job pass. Preflight checks require the same revision, ownership and lease margin. No transaction spans panel HTTP. Superseded completions schedule repair. A first uncertain failure is retried immediately, then retries back off with jitter. Expired leases recover on polling. No local lock fences an already transmitted external request. Hourly validation of grants and daily absence checks on revoked jobs catch later drift.

Revocation and changes outrank refresh. Every fifth selection favors oldest due work. A separate 30-second scan expires up to 500 grants. Payments and expirations wake delivery. Operator commands run in a separate process and durable polling picks them up within the next available pass. A hold denies downloads at commit, preserves paid time and schedules deletion. Replacement deletes and verifies the old identity before binding a new UUID and private ID. Time keeps running during suspension.

## Unified subscription endpoint

`GET /subscription/{canonical-uuid}` reads business authorization and the snapshot in one statement. The public base remains operator-controlled. Never substitute a private feed URL. Invalid or denied returns 404. Missing, unsafe or unavailable returns 503 with a 30-second retry hint. Saturated reads return 429. Responses use no-store. Only a nonempty validated multiline feed can succeed. A pending extension can reuse a matching snapshot for up to three hours from validation and only before the previously delivered deadline. Holds, credential changes and configuration failures invalidate unsafe material. The database read is the authorization point. Bytes already sent cannot be recalled.

## Layout

`cmd/bot` wires startup and maintenance. `internal/bot` renders Telegram and handles HTTP. `internal/service` coordinates grants, delivery and settlement. `internal/repository` owns PostgreSQL transactions. `internal/worker` schedules maintenance and receipts. `internal/client` holds provider and panel adapters. See [verification](../TESTING.md) and the [audit register](architecture-audit.md).

## Embedded device guide

`GET /connect/{canonical-uuid}` shares the feed handler, read capacity, authorization and snapshot validation. On success it renders only the public key in a nonce-protected HTML page. The page uses the existing HTTPS origin and token. It has no provider, panel or database writer. The guide preserves the authorized path across reloads. The client imports the original feed URL via manual entry or an explicit local app handoff. See [security boundaries](telegram-ux.md#authorization-and-privacy).
