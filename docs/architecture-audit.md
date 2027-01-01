# Stage 4.0 — VPN architecture, simplification and production readiness

## Stage 4.1.1 staging qualification

The [updated register](stage-4.1.1-staging-validation.md#qualification-register) supersedes the implementation-only evidence below. Combined staging reached schema 9. Native deletion quarantine and long-running session recovery remain release gates. Preserve the accepted payment-policy risk and verify the 40 testnet exceptions before any accounting disposition.

## Stage 4.1 owner disposition

This register supersedes the proposed sequence and owner choices in the historical audit below. Its original evidence and line references describe the Stage 3.2 baseline. See [implementation checkpoints](stage-4.1-progress.md), [operations](operations.md) and [current roadmap](../ROADMAP.md).

The owner retains Crypto Pay and the provider abstraction. Platega has no date. Telegram policy remains unresolved for commercial launch. Preserve paid history and the current two hosts. Native master is the only writer. Go owns time-based entitlements and durable master delivery. 3x-ui owns node synchronization. Unlimited traffic, no device promise. Prefer encrypted off-site backups and tested cold recovery later, targeting 15 minutes RPO and two hours RTO pending measurement.

| Finding | Status | Evidence or remaining gate |
| --- | --- | --- |
| F01 | Accepted risk | Crypto Pay retained by owner decision. Telegram digital payment policy remains an unresolved commercial launch blocker. No Stars. |
| F02 | Deferred | Same public origin and route. The literal IP still needs a continuity plan and migration rehearsal. |
| F03 | Partially resolved | Native-only configuration, one controller, no detach. TestNativeOnly, TestMasterPolicy and TestNativeLifecycle pass. Prior-image rollback on a representative restore remains open. |
| F04 | Partially resolved | TestOwner and TestNativeLifecycle cover hold during update, paid renewal, removal, restoration and both rotations. Verify actual offline-node enforcement of the old UUID. |
| F05 | Partially resolved | TestSettlementRecovery, TestInvoiceReturnAndLookup and TestCheckoutToUnifiedAccess cover reservation, missed and overlapping settlements, wrong account, quarantine and idempotency. Provider sandbox and restored-ledger comparison remain. |
| F06 | Resolved | TestNativeLifecycle pauses delete and update, interleaves renewal and suspension, loses the create acknowledgement and reclaims an expired lease. Checks resulting panel state. Remote requests cannot be cancelled by a database revision. |
| F07 | Partially resolved | TestSubscriptionFailures and TestNativeLifecycle cover denial, saturation, safe fallback and stale snapshots. Verify client refresh behavior under 503. |
| F08 | Partially resolved | TestNativeFeed, TestMasterPolicy and TestNativeLifecycle enforce target checks, non-contraction and new approval. Check real catalog labels, tags and native feed variants before rollout. |
| F09 | Partially resolved | TestExpirationIndependent and TestUTCAndQueuePriority cover separate scans, priority and fairness. Measure queue delays and native pending age under load. |
| F10 | Deferred | Recovery exercise, support boundaries and launch authorization remain outstanding. |
| F11 | Partially resolved | Separate startup, receipt outbox and health endpoints. Worker tests and isolated container restart smoke. Still need host reboot and prolonged Telegram outage rehearsal. |
| F12 | Partially resolved | TestNativeOnly, TestInvoiceReturnAndLookup, TestPrivateFeedRejectsRedirectsAndUnsafeIDs and operator checks. Edge redaction, ACLs and deployment rotation require operational evidence. |
| F13 | Resolved | Time-only configuration rejects finite traffic. TestNativeOnly, TestNativeLifecycle and gallery checks cover the sold policy. No device guarantee. |
| F14 | Partially resolved | Both topology policies pass TestNativeLifecycle. Live remote-only and master outage qualification deferred. |
| F15 | Partially resolved | One delivery per grant, no payment sync summaries. TestUpgradeNativeSeven preserves identifiers and pending removal. Retain historical columns pending restore and rollback. |
| F16 | Resolved | Independent provisioning, profile entry, URI builder and unused mutation/read paths retired. Provider, panel, bot flow and gallery tests retained. |
| F17 | Partially resolved | TestUTCAndQueuePriority, TestUpgradeNativeSeven, TestPaymentApplicationPostgres and TestSettlementRecovery cover UTC, unknown starts, uniqueness and stacked terms. Historical zone provenance and progress display remain. |
| F18 | Partially resolved | Shared catalog, bounded indexed scans, cleared revoked snapshots. TestNativeLifecycle and priority tests cover behavior. Load, growth and retention qualification remain. |
| F19 | Not applicable | Owner retained native 3x-ui and the monolith. No platform migration, HA or decentralization. |

Migrations 8 and 9 are forward-only. Files 1–7 stay unchanged. Fence all writers, preserve matching PostgreSQL, master, node and key backups, and validate on a restored copy before rollout. Reject ambiguous identities and keep pending revocations. No mixed-version workers. A previous binary may refuse the new migration ledger and cannot enforce holds. After any new writes, keep writers fenced and fix forward or use a tested compatible native image. Never delete migration history or rewind accepted payments. A coordinated pre-cutover restore is an option only before new writes and after reconciling provider activity.

---

## Original Stage 4.0 assessment


**Decision for review · 31 December 2026 UTC · Do not open commercial checkout yet**

[Current system](#2-current-architecture) · [Target](#3-recommended-target-architecture) · [Findings](#4-prioritized-findings-and-technical-backlog) · [Ownership and removals](#5-responsibility-and-simplification-decisions) · [Topology](#6-control-plane-data-plane-and-public-interfaces) · [Failures](#7-failure-and-recovery-matrix) · [Recovery](#8-backup-and-disaster-recovery-strategy) · [Roadmap](#15-proposed-roadmap-and-implementation-sequence) · [Decisions](#16-open-questions-and-approval-record) · [Sources](#17-source-index-and-interpretation)

## 1. Executive summary

Keep the Go modular monolith, PostgreSQL, one private 3x-ui master and its native nodes. Keep the public subscription contract in Go. Start with **one writer, one client identity per subscription, one delivery job per entitlement and tested cold recovery**. A working two-location import establishes interoperability. It does not establish payment recovery, prompt revocation, capacity or disaster recovery.

| Decision | Why it matters now |
|---|---|
| Block new in-bot USDT sales pending a compliant checkout | Telegram requires Stars for in-app digital services. A VPN subscription fits that description in this assessment. Preserve already paid access and settlement of outstanding invoices. [Telegram rules](https://core.telegram.org/bots/payments-stars#faq), F01. |
| Preserve the exact old origin before moving anything | Staging documents a literal IP and port 8443. A UUID or a new DNS record alone cannot keep that URL reachable. Retain the old address with valid TLS or secure a portable address arrangement. If neither is possible, stop the cutover. F02. |
| Remove the independent writer after a reversible cutover | Missing one environment variable currently selects the old behavior. It can detach adopted bindings. Native mode already has one database job per controller, not a row per remote. F03, F15. |
| Make revocation, payment recovery and delivery ordering explicit | A panel disable can be undone by the next pass. PostgreSQL protects committed grants but cannot cancel remote writes. A signed notification can be missed. F04–F06. |
| Keep two reliability boundaries | Go must deliver paid intent to the master. The master must propagate it to nodes. Neither an available share link nor a successful master read proves remote enforcement. F07–F09. |
| Keep the platform conditionally | Upstream explicitly discourages production use. Treat operation as self-supported, qualify the exact build and obtain owner acceptance or compare alternatives before taking customers. F10. |
| Use the present two-host shape for staging and a small beta if gates pass | Prefer an isolated control host when both locations must survive loss of that host or traffic load threatens the business services. Sections 6–8 explain when a public gateway or high availability would justify the cost. |

**Launch boundary.** Fix P0 first. Close every applicable P1 before commercial use, including a representative restore, payment replay, remote-only qualification if selected, endpoint continuity and a small measured beta. Offer time-based access only initially, with unlimited traffic if the economics allow. Do not promise hard global quotas, device limits, instant disconnected revocation or uninterrupted sessions. The provider connectivity limitation is an external deployment constraint, excluded from this investigation.

### Baseline and confidence

- GitHub reports [PR #6](https://github.com/Hetsunya/vpn-bot/pull/6) merged at 07:11:26 UTC. Remote [main 5af15f1](https://github.com/Hetsunya/vpn-bot/commit/5af15f164ef25ca617a9c5ceef688b5d703b6f76) and local `feature/native-master` at `06f98b8` have the same tree `e187bffa0889aadce5317ee2a016b77aa4ba816d`. The cached local `origin/main` still pointed at `2068452` from PR #5. Checked remote refs and GitHub merge metadata without switching branches. Recent changes were `8b9b3e4` (persistent firewall), `534ca68` (native delivery) and `06f98b8` (cutover documentation).
- Inspected the tracked repository (101 entries before this report), including runtime, migrations 1–7, tests, deploy paths, workflows, documentation and the role of the static previews and embedded assets. References below are repository-relative at that tree. Ignored local credentials, secret files and production data were outside the review.
- Reused the [successful merge workflow](https://github.com/Hetsunya/vpn-bot/actions/runs/52921452021), including trust, Go, PostgreSQL, container and publish jobs. This does not identify the image actually running in staging. `docs/amsterdam-staging.md:24-30` records a transferred local build. No redundant suite run, host access, payment, device operation, deployment or fault injection was performed.
- **Observed** means staging evidence or an explicitly identified owner observation. **Source** means a code path or documented contract, independent of deployed settings. **Inference** means a predicted outcome. **Test** means evidence still required. Recommendations and numerical targets are engineering proposals. No claim of live security configuration or measured capacity follows from source review.
- Upstream was checked against [3x-ui v3.13.5, 8557685](https://github.com/MHSanaei/3x-ui/tree/8557685aa14feee51c69e1668890678bd0292380), including the bundled documentation, and [Xray v26.12.22, cb0b20e](https://github.com/XTLS/Xray-core/tree/cb0b20ee851d7fd68a903756b0c6ae3cd6486349). The latter matches both staging records and the revision in [3x-ui go.mod, line 34](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/go.mod#L34). Source index U1–U14 is in section 17.

## 2. Current architecture

### Current deployment

```mermaid
flowchart LR
  Buyer[Telegram user] --> TG[Telegram]
  Device[Happ or other client] -->|HTTPS 8443| Proxy
  subgraph F[Frankfurt]
    Proxy[nginx] -->|subscription GET only| App[Go bot and HTTP server]
    App --> PG[(PostgreSQL 16)]
    App -->|post-commit attempt| Worker[Go reconciliation]
    Worker <--> PG
    Worker -->|HTTPS 2053| Master[3x-ui master]
    Master --> DB[(Master SQLite)]
    Master --> X1[Local Xray]
    Master --> Feed[Private subscription service]
    Feed -->|HTTPS 2096 response| Worker
  end
  App -->|long poll and send| TG
  App -->|create and verify| Pay[Crypto Pay]
  Pay -.->|optional signed event outside staging| App
  subgraph A[Amsterdam]
    Node[Remote 3x-ui] --> NDB[(Node SQLite)]
    Node --> X2[Remote Xray]
  end
  Master -->|verified HTTPS polling and changes| Node
  Device -->|VLESS REALITY| X1
  Device -->|VLESS REALITY| X2
```

The dashed payment path is supported by Go but blocked by the documented staging proxy. See `docs/frankfurt-staging.md:19-23` and `docs/amsterdam-staging.md:5-16`, `docs/amsterdam-staging.md:22-30`. The owner subsequently confirmed that the paid Happ subscription refreshed to both locations. That supersedes the older device-refresh note only. Staging verified remote reboot and catch-up, a controlled master restart, repeated delivery, synthetic renewal and eventual deletion. It did not establish prolonged master loss, autonomous cutoff or a replacement master.

### Application boundaries and data flow

| Boundary | Code and behavior |
|---|---|
| Process | `cmd/bot/main.go:34-98` (`run`) loads configuration, connects to PostgreSQL, applies migrations and checks encrypted servers. `cmd/bot/main.go:105-161` wires the enabled provider, Telegram, HTTP, two workers and shutdown. Bot initialization precedes HTTP. |
| Business model | `internal/model/model.go:26-55` separates entitlement from delivery. `internal/model/model.go:92-111` (`Renew`) extends the later of current expiry and application time by purchased calendar days. `internal/payment/plan.go:11-27` prices 1/3/6/12 units at 0/10/15/20% discounts. The unit defaults to 30 days, not a calendar month. |
| Channels | `internal/bot/bot.go:86-138` (`registerHandlers`, `registerUser`) answers callbacks, checks private sender/chat identity and registers users. `internal/bot/bot.go:161-222` dispatches server-side plans, checks and navigation. `internal/bot/admin.go:14-34` limits native infrastructure controls to statistics. `internal/bot/webhook.go:28-54` also owns the public HTTP router. |
| Checkout | `internal/payment/provider.go:30-62` separates provider, optional verifier and registry. `internal/service/payment.go:68-101` validates amount and return URL. `internal/repository/payment.go:76-101` (`Checkout`) serializes by buyer, reuses matching active invoices for two minutes and holds a transaction across remote creation. Crypto Pay requests a one-hour invoice in `internal/client/crypto/client.go:106-128`. |
| Settlement | `internal/client/crypto/client.go:36-89` verifies raw-body HMAC using the API-token digest and maps direct lookup. `internal/service/payment.go:113-177` validates owner on manual checks, provider ID, amount, asset, reference and duration, with a legacy payload exception. `internal/repository/payment.go:149-225` (`ApplyConfirmedPayment`) locks the payment, checks prior application, locks the buyer and latest subscription, extends or inserts, schedules existing work, records application and receipt, then commits. No panel call is inside that grant transaction. |
| Crash boundary | An initial grant can commit **without a delivery row**. `internal/service/subscription.go:68-95` ensures one afterward. `internal/repository/node_client.go:119-126` (`ScheduleMissing`) repairs this via a cross join. Renewal wakes existing rows. `internal/repository/subscription.go:37-68` (`ExpireDue`) rechecks deadlines and queues revocations in the same statement. |
| Delivery | `internal/service/subscription.go:97-147` checks ownership, treats only explicit absence as missing and deletes before catalog lookup. `internal/service/master.go:47-109` chooses bindings, repairs the grant, reads it back and fetches the native feed. `internal/client/panel/master.go:80-150` validates and relabels links. Go stores one newline-delimited snapshot. 3x-ui handles node writes and remote retries. |
| Receipts | `internal/worker/receipts.go:19-65` and `internal/repository/receipts.go:13-41` share a conditional claim, recover pending work and quarantine ambiguous sends. `internal/bot/bot.go:271-319` edits the invoice and attempts one progress message plus an edit. A lost receipt need not lose a grant. |
| Public reads | `internal/service/access.go:23-85` builds Telegram status. `internal/service/subscription.go:230-263` reads entitlement, snapshots and enabled server IDs without a live panel call. `internal/repository/server.go:63-74` avoids credential decryption on the public read. |

### What is authoritative

| State | Authority and duplicates |
|---|---|
| Identity and money | Telegram numeric user ID, provider settlement evidence, local order and one immutable application per charge. `migrations/00001_init_schema.up.sql:1-39`, `migrations/00003_payment_idempotency.up.sql:4-9`, `migrations/00004_payment_applications.up.sql:3-15` and `migrations/00006_payment_checkout.up.sql:1-10`. A saved username is optional, mutable metadata. |
| Access | PostgreSQL deadline, business state, public bearer and intended UUID. `migrations/00002_native_subscriptions.up.sql:4-16` and `migrations/00005_unified_subscriptions.up.sql:11-47` also preserve old server, email, URL and subId fields. Both `is_active` and `status` qualify the deadline. The panel is an enforcement copy. |
| Delivery identity | The *actual* lookup email and UUID are on the current controller job. New emails include a server suffix. PostgreSQL's old `subscriptions.sub_id` is generated separately from the native `subId`. A live panel's private ID must be read back. Numeric panel row IDs, UUIDs, public tokens and native IDs have distinct meanings. |
| Infrastructure | 3x-ui owns adopted inbounds, node credentials, telemetry, runtime and remote pending operations. Go retains master connection data, publication policy and a derived snapshot. `migrations/00007_operations.up.sql:1-23` adds encrypted credential storage, scheduling and receipts. Telegram readiness derives from snapshots. It is not a reachability probe. |

## 3. Recommended target architecture

Use one executable with independently supervised loops. Keep one public HTTPS origin for new subscriptions, one PostgreSQL database for business state, one controller connection and a validated last-good snapshot per grant. Keep nginx as the existing TLS and rate-limit boundary. Do not introduce a broker, Redis, a second subscription database or a web application framework.

```mermaid
flowchart TB
  Customer[Customer device] -->|subscription and connect| Edge[Existing HTTPS proxy]
  Provider[Enabled external settlement provider] -.->|only if needed| Edge
  subgraph Control[One control host]
    Edge --> HTTP[Go HTTP handlers]
    Bot[Go Telegram loop] -->|outbound polling| Telegram[Telegram Bot API]
    Bot --> Business[Orders and grants]
    HTTP -->|authenticated events| Business
    Business -->|one transaction| Store[(PostgreSQL)]
    HTTP -->|check entitlement and read snapshot| Store
    Delivery[Go delivery and settlement loops] <--> Store
    Delivery -->|private API and private feed| Panel[3x-ui master with SQLite]
  end
  Panel -->|outbound HTTPS| Remote1[Node 1 panel and SQLite]
  Panel -->|outbound HTTPS| Remote2[Node 2 panel and SQLite]
  Remote1 --> XR1[Node 1 Xray]
  Remote2 --> XR2[Node 2 Xray]
  Customer --> XR1
  Customer --> XR2
  Store -.-> Vault[Encrypted off-site backups]
  Panel -.-> Vault
  Remote1 -.-> Vault
  Remote2 -.-> Vault
```

The diagram shows the **isolated placement**. For the lowest-cost launch, collapse Node 1 into the existing master and keep the local binding, as today. Separate the roles in code and access policy first. Physically move that data plane only for a stated availability or resource requirement. The legacy IP listener may need a temporary forwarding role independent of either placement. Stars via polling does not require the dashed webhook path.

### Minimal invariants

1. A verified charge grants paid time at most once. Every missing settlement is discoverable. Keep historical charge, term, amount, unit, payer, provider account/environment, verification time and applied interval. A refund or abuse hold is a separately attributable business decision.
2. One canonical entitlement controls public reads and desired access. Choose a stable lookup email and UUID once. Attach a monotonically increasing desired revision to each change and persist one due delivery record in the same transaction. Compare the observed revision and binding set separately from native node convergence.
3. HTTP and Telegram report the same available snapshot, with freshness. A cached URL never extends an entitlement. Denial prevents future downloads. Only enforcement on the node can invalidate a downloaded credential.
4. Only the active master writes managed nodes. Refuse ambiguous configuration. Unknown identity, uncertain restore, unexpected catalog shrink or endpoint drift require investigation before destructive synchronization.
5. The public domain, public token, panel identity, node address and REALITY material can change independently. Ordinary renewal or relocation must preserve the first three. Credential compromise is an explicit exception requiring coordinated replacement.

## 4. Prioritized findings and technical backlog

**P0** is a critical blocker to the affected production path. **P1** is required before accepting commercial customers. **P2** is a recommended improvement. **P3** is conditional future work. **Confirmed** describes an implementation or documentation fact. A **risk** is an unobserved outcome. **Proposal** describes a change without evidence of a current failure. Effort S means localized, M means multiple components or operational work, L means a protocol, data or host transition. Migration risk is the exposure to existing identities, access, money or rollback. The criteria below are proposed tests, not results.

### P0 — blocked paths

#### F01 · In-bot digital checkout conflicts with Telegram rules · Confirmed policy mismatch · L / high

**Evidence.** `cmd/bot/main.go:105-112` registers only Crypto Pay. `internal/client/crypto/client.go:32-34` (`Method`) offers USDT. `internal/bot/bot.go:194-210` (`navigate`) and `internal/bot/screens.go:321-356` (`invoice`) lead directly from a VPN plan to an external payment button. `internal/bot/bot.go:86-93` has no payment support handler. [Telegram's digital payments guide](https://core.telegram.org/bots/payments-stars) explicitly requires XTR inside bots, rejects cryptocurrency as a substitute and requires payment support. An external payment link within this flow does not resolve the issue. This is a platform assessment, not a finding about the legality of VPN sales in any jurisdiction.

**Change.** Freeze new in-bot Crypto Pay checkout before commercial use. Split “can sell” from “can reconcile old orders”. `internal/config/config.go:139-168` and `cmd/bot/main.go:105-131` currently remove the whole adapter, including verification and webhook, when disabled. For in-bot sales, adopt integer Star prices, immutable local orders, a payer-bound invoice payload, timely pre-checkout validation, authenticated successful-payment updates and unique Telegram charge IDs. Keep XTR pricing distinct from USDT. Implement `/paysupport`, terms, assistance, refund and dispute handling. Alternatively keep a service-only bot with no sales until an independently reviewed purchase model is approved.

**Accept.** Test orders in the approved environment show no unsupported offer, pre-checkout answers within [10 seconds](https://core.telegram.org/bots/api#answerprecheckoutquery), only a verified success grants access, duplicate charges and updates are handled separately, refunds are auditable and old orders can still settle. No automatic revocation of the existing paid customer.

#### F02 · The published IP URL cannot follow an arbitrary move · Confirmed dependency · M / high

**Evidence.** `docs/frankfurt-staging.md:19-23` documents `https://<public-ip>:8443`. `internal/service/access.go:78-80` (`Access`) rebuilds the URL from current settings. `internal/service/subscription.go:53-63` (`PrepareSubscription`) also stores a full URL. The client already holds the original origin. Editing `PUBLIC_BASE_URL` changes future messages, not the saved address. The exact current external origin must be confirmed privately before cutover.

**Change.** Establish a controlled domain for new grants. Preserve the existing scheme, host, port and path for old grants by retaining the IP and certificate, transferring the IP if supported, or keeping a minimal TLS proxy there with verified upstream TLS. Preserve an origin/version per grant if different cohorts coexist. No token-bearing redirects. If the IP cannot be retained, **exact preservation is impossible**. Do not silently substitute a new URL. Obtain a changed requirement and supervised re-import before retiring the old endpoint.

**Accept.** An unchanged saved synthetic URL and the new domain both refresh across a rehearsed host move and rollback. Old and new clients see the intended UUID and locations. A lost IP is explicitly covered by the continuity decision. No paid-client mutation is part of this audit.

#### F03 · Missing configuration can select a destructive writer · Confirmed path, conditional impact · S / high

**Evidence.** `docker-compose.yml:29-33` defaults `MASTER_SUB_URL` to empty. `cmd/bot/main.go:113-122` installs the independent factory regardless and conditionally enables native mode. `internal/service/subscription.go:148-177` (`provision`) chooses local IDs and `internal/client/panel/client.go:247-265` (`SyncClientInboundsContext`) detaches every non-target binding. `docs/operations.md:66-72` explicitly predicts loss of remote membership on rollback. A missing variable can have the same effect.

**Change.** Require the native controller and a valid publication policy. Stop or disable mutations on missing settings, ambiguous identities or empty targets. Allow continuity reads if safely separated. Protect deployment validation and rollback. Remove the fallback per section 5.

**Accept.** A staging fixture with one controller and two bindings cannot issue any attach, detach, add or delete if the prefix, key, role or catalog is missing. A previous approved **native** image reads multiline snapshots and preserves both locations.

#### F04 · No durable emergency stop for an active grant · Confirmed gap · M / high

**Evidence.** `internal/repository/subscription.go:13-18` and `internal/repository/subscription.go:37-59` expose deadline expiry. `internal/service/master.go:73-109` (`deliver`, `matchesGrant`) treats a disabled paid client as drift. `internal/client/panel/client.go:219-245` sends `enable=true`. An absent paid client is recreated. `internal/repository/payment.go:185-209` reactivates the latest subscription without testing for a ban. Manual panel deletion or disabling cannot be relied on for abuse response. No subscription-token rotation path exists.

**Change.** Add an authenticated operator procedure for a hold/revoke with reason, actor, time and audit trail, independent of paid-through time. Deny reads immediately, queue remote removal and prohibit automatic reversal by renewal or replay. Resolve paid-while-held orders explicitly. Provide separate URL-only rotation and full exposed-credential replacement including the tunnel UUID, snapshot and affected native identity. Reconcile until old credentials are verifiably absent or quarantined. No public admin API is needed.

**Accept.** Exercise hold, concurrent payment, attempted re-enable, node outage, restart, release and compromised-key replacement on synthetic grants. Old URLs fail, the old UUID cannot start a new session after enforcement, queued removals remain visible, and neither a payment nor routine repair silently lifts a hold.

### P1 — required before commercial launch

#### F05 · Provider settlement can outlive notification or local creation · Confirmed recovery gap · M / high

**Evidence.** `internal/repository/payment.go:64-101` (`RecentInvoice`, `Checkout`) shows only the latest active invoice from one day and persists after external creation. `internal/service/payment.go:113-166` (`CheckPayment`, `ProcessWebhook`, `verify`) requires manual/return or webhook input. `cmd/bot/main.go:137-145` has no invoice sweep. A failed insert can leave an orphan invoice, often before any link was shown. A known paid invoice can also remain unapplied. [Crypto Pay](https://help.send.tg/en/articles/10279948-crypto-pay-api) documents `getInvoices`, finite webhook retries (up to 17 over three days) and eventual automatic disablement. Staging forwards no webhook.

**Change.** Reconcile pending and recently closed orders in bounded pages with overlap, retry backoff and an unmatched-settlement queue. Match provider account, ID, price, asset, payload and owner via the same transactional grant path. Persist an order/reference before any new non-idempotent remote creation, quarantine ambiguous outcomes and inspect provider history. Do not assume idempotent creation or lookup by payload. Require a deliberate repair for inconsistent historical paid/processing rows. For Stars, use a durable update intake or verified [transaction history](https://core.telegram.org/bots/api#getstartransactions) with reconciliation. [Telebot poller](https://github.com/tucnak/telebot/blob/v3.3.8/poller.go#L75-L84) advances its in-memory ID on dispatch, [handlers can run asynchronously](https://github.com/tucnak/telebot/blob/v3.3.8/update.go#L375-L379) and [Telegram retains updates for at most 24 hours](https://core.telegram.org/bots/api#getting-updates). Receipt recovery is a different mechanism.

**Accept.** Recover paid-but-unseen invoices, two orders for one buyer, an old unshown invoice, a lost create response, a process crash after update dispatch and a restored database gap. Show each confirmed charge applied once or quarantined with an owner and reason. Never grant from a screenshot or replay via a second provider account.

#### F06 · A database lease does not order remote mutations · Confirmed race window, effect inferred · M / high

**Evidence.** `internal/repository/node_client.go:76-116` (`Claim`, `UpdateSync`) compares status, attempt and expiry at claim, then status, attempt and live deadline on completion. `internal/repository/payment.go:207-210` resets the due time during renewal. `internal/client/panel/client.go:131-158` locks **one request**. `internal/service/subscription.go:97-146` spans several. Example sequence — an expiry job reads the old matching client, a renewal wakes another job which updates and verifies it, then the original delete by email runs. The stale SQL completion is rejected after the panel changed. An older expiry update can similarly win last. `internal/repository/operations_integration_test.go:176-212` tests SQL rejection only. This is a logical race, not a claim that the Go race detector missed a memory race.

**Change.** Have a single delivery path. Atomically increment desired revision and upsert work with payment/hold/expiry. Preserve an in-flight lease separately from “dirty again”. Serialize by grant, recheck current intent immediately before destructive calls, and force a fresh read/repair after uncertainty or supersession. Do not hold a grant transaction across HTTP. A local revision cannot fence an already sent external request. Retain periodic anti-drift reads and one active worker owner.

**Accept.** A controllable test panel pauses between read and delete/update. Interleave renewal, hold, timeout after remote commit, process death and lease expiry. Verify final **panel** UUID, expiry, enablement, feed and pending state quickly converge without waiting an hour, and no unrelated identity is removed.

#### F07 · HTTP success can mean empty or stale access · Confirmed · M / medium

**Evidence.** `internal/bot/webhook.go:59-92` (`handleSubscription`) maps all service errors to 404 and joins zero links into a newline with HTTP 200. `internal/service/subscription.go:232-262` (`UnifiedConfigurations`) uses three separate reads. `internal/service/master.go:112-134` (`links`) admits transient snapshots without age, delivered deadline or catalog version. `internal/repository/node_client.go:104-112` retains prior configuration on empty results. A renewal can expose a previous snapshot before the new deadline reaches the node. Client behavior on empty 200 varies and remains untested.

**Change.** Read authorized entitlement and one delivery snapshot together. Keep 404 for invalid, inactive, held or expired credentials. Use 503 with bounded `Retry-After` for database failure or valid grants with no safe snapshot. Keep `no-store` throughout. Record validated time, applied deadline, revision and catalog fingerprint. Permit transient fallback only for the same valid identity, safe membership, explicit age budget and still-delivered deadline. Invalidate immediately on hold, compromise, unsafe removal or identity mismatch. Report pending renewal separately. Distinguish invalid partial feeds from ordinary temporary errors.

**Accept.** Exercise 200/404/429/503, concurrent revoke, DB timeout, missing delivery, old deadline, changed endpoint and transient restart. No empty success, no reads after a committed denial at lookup, no stale credential resurrection. Verify refresh behavior on target clients with synthetic accounts.

#### F08 · Publication policy is broader than validated identity · Confirmed checks, conditional exposure · M / medium

**Evidence.** `internal/client/panel/master.go:27-73` (`Targets`) trusts all eligible adopted remote records. `internal/client/panel/master.go:107-149` (`parseFeed`) checks UUID, key, port, SNI, short ID, query names and protocol, but any nonempty hostname qualifies. Optional flow/fingerprint values are not compared to a deployment contract. `internal/service/master.go:136-154` maps readiness by key alone. `deploy/panel.py:165-177` and `deploy/panel.py:207-210` use node name as inbound remark and location as node remark. Go publishes inbound remark. A correct key does not prove a correct advertised destination or a safe label.

**Change.** Keep one dedicated master and selected-tag enrollment. Require approved advertised hostname/address and unique REALITY key per location, explicit public remark, compatible flow and one variant per target. Validate catalog changes once before automatic fleet rollout. Use upstream data plus a small approval manifest or verified enrollment record, avoiding a second node inventory. Hold unexpected removals or mass changes for review. Reject unsafe hosts, ambiguous keys and unsupported variants. Classify availability as “configurations published”.

**Accept.** Fixtures cover wrong host with matching key, local/private fallback, duplicate keys, tag drift, hidden/excluded and malformed targets, extra managed-host links and renaming. One newly approved remote appears automatically with no per-user SQL edits. No unexpected detach or private label is published.

#### F09 · Revocation and entitlement changes share a slow queue · Confirmed structure, latency unmeasured · M / medium

**Evidence.** `internal/worker/expired.go:17-45` (`RunSubscriptions`) runs expiry, scheduling and a single batch of 100 then sleeps one minute. `internal/service/subscription.go:180-227` (`ReconcilePending`) processes sequentially. `internal/repository/node_client.go:58-73` sorts solely by due time and ID. A blocked master can delay the next expiration scan. A single 90-second attempt budget multiplied by 100 is 150 minutes of potential attempt time before the next rest, not an observed latency. The shared request mutex also admits waiting outside the request timeout's useful work.

**Change.** Separate cheap expiry scheduling from panel I/O within the same process. Prioritize revocation and changed grants over refresh, cap time per pass, back off shared master failures with jitter and alert on oldest due work. Preserve fairness for repair. Wake work after commit and recover by polling. Keep concurrency low until measured.

**Accept.** With slow, failing and then healthy synthetic master responses, expiry scans continue, overdue safety work runs first and routine jobs eventually drain. Measure worst and p95 delay with the target catalog. Report remote pending deletes independently of Go success.

#### F10 · Unsupported production expectations and incomplete recovery evidence · Confirmed qualification gap · M / high

**Evidence.** [Upstream README line 25](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/README.md#L25) explicitly describes personal use and advises against production. The [GPLv3 text shipped with it](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/LICENSE#L155-L167) addresses permission to run the program. The warning is material operational guidance and is not by itself a determination that commercial use is illegal. [Upstream issue #7391](https://github.com/MHSanaei/3x-ui/issues/7391) describes master-loss and stale-restore risks as an engineering investigation. `docs/amsterdam-staging.md:24-30` documents local copies and restart, not an off-site restore. `docs/deployment.md:48-61` covers an isolated PostgreSQL restore only.

**Change.** Require a named operator to accept patching and recovery responsibility, review applicable licensing/terms for actual use and distribution, and complete section 8 before sales. Test master loss using disposable systems only under future approval. If risk is unacceptable, qualify a replacement against the same tests.

**Accept.** A second operator can recover a fenced replacement with the same identities, address continuity and pending work within target times. Document support boundaries, unrecoverable cases and an escalation/exit plan. Record explicit approval before commercial use.

#### F11 · Startup, health and webhook responses are coupled to unrelated services · Confirmed · M / medium

**Evidence.** `cmd/bot/main.go:96-145` loads all credentials and constructs Telegram before HTTP or expiry starts. `internal/bot/bot.go:64-78` uses online [Telebot initialization](https://github.com/tucnak/telebot/blob/v3.3.8/bot.go#L53-L64). `docker-compose.yml:48-53` allows only three on-failure restarts. `internal/bot/webhook.go:104-126` waits for `internal/service/payment.go:179-195`, which detaches cancellation and performs receipt, panel and message edits for up to a nominal two-minute budget after commit. `/healthz` pings the database only.

**Change.** Keep one binary. Supervise polling, receipt and delivery loops independently. Allow authenticated stored feeds and expiry to function during Telegram initialization failure. Require known-safe business state. Acknowledge webhooks after durable acceptance or verified grant commit and let the workers handle side effects. Provide host-boot recovery, bounded restart with alerting, separate liveness, DB readiness and component freshness.

**Accept.** A synthetic cold start with unavailable Telegram can serve valid stored feeds. A healthy DB with stalled worker triggers an alarm. A slow panel does not delay an accepted webhook response or repeat a grant. Reboot recovery requires no manual Compose invocation.

#### F12 · Production edge and secret handling need enforceable defaults · Confirmed configuration gap · M / medium

**Evidence.** `internal/config/config.go:177-214` and `internal/config/config.go:239-248` (`Validate`, `httpURL`) permit HTTP public origins. `.env.example:12-30` combines local HTTP with a live provider example. `internal/bot/webhook.go:59-85` limits concurrent requests globally, not by origin. `docker-compose.yml:23-47` mounts the whole secrets directory and injects keys and tokens into environment variables. `deploy/bootstrap-node.sh:224-236` may allow all sources to SSH on initial UFW setup. `deploy/healthcheck.sh:21-34` checks selected UFW lines, not every effective packet path. Upstream node-token encryption defaults off (U12). No claim that a real secret leaked.

**Change.** Reject non-HTTPS production origins, validate provider environment/account and disable sales by default. Scope mounts, runtime roles and operator access. Enforce the route, TLS, logging, secret rotation and node protections in section 10. Verify the actual panel encryption mode and rehearse a key restore before requiring it.

**Accept.** An isolated release rejects unsafe origins and conflicting environments. Synthetic credentials are absent from proxy, application, database error and telemetry samples. Only approved listeners and sources are reachable in the future deployment acceptance test. Complete key rotation and rollback without losing paid access.

#### F13 · Tariff claims conflict with native quota semantics · Confirmed when enabled · S for time-only / low

**Evidence.** `internal/bot/screens.go:70-75` (`limit`) advertises finite GB **per server**. `internal/service/subscription.go:45-47` shifts configured units by 30 bits. `internal/service/master.go:77-85` pushes one total across a shared client and repairs `enable`. Upstream also considers fresh combined counters and can disable clients (U6). A global setting change applies to old grants on reconciliation. A renewal does not define a usage reset. Native automatic renewal can precede disablement. There is no end-device HWID in the server-side fetch.

**Change.** Keep `DEFAULT_SUB_TRAFFIC_GB=0` for the initial time-only product, require automatic renewal and unapproved reset rules off, check plan wording, cost and abuse policy, and reject unsupported finite or device-limited offers. Define future per-term policy, bytes, reset, upgrade, depletion and grace semantics before changing this gate.

**Accept.** No customer sees an unsupported per-node or device promise. Expiry never extends without an authorized grant. If limits are sold later, test simultaneous use across nodes, a partition, reset, renewal and no re-enable loop.

#### F14 · Remote-only topology is blocked by application validation · Confirmed, required for option B/C · S / medium

**Evidence.** `internal/service/master.go:31-42` (`EnableMaster`) requires exactly one record and nonempty local IDs. `internal/client/panel/master.go:39-45` already excludes unlisted locals while accepting remote inbounds. Upstream requires a binding but does not require that binding to be local (U2–U4).

**Change.** Allow an explicit remote-only policy with zero local IDs. Distinguish it from missing configuration. Require at least one approved eligible remote before writes, reject accidental local traffic and preserve HTTPS identity verification. Do not satisfy the check using a fake ID.

**Accept.** A fixture and then an authorized disposable installation create, renew, refresh, reattach and revoke a client with only remote locations. No user-facing listener or link points to the master. An empty or partial catalog cannot clear previously good membership. With option A, retain explicit local IDs and defer this placement change.

### P2 — simplify and harden incrementally

#### F15 · Transitional tables and APIs duplicate delivery state · Confirmed · M / high for schema removal

**Evidence.** `internal/model/model.go:15-55`, `internal/repository/payment.go:195-215` and `internal/repository/node_client.go:129-139` (`RefreshApplications`) represent controller delivery in server/client rows and rewrite payment history summaries. `internal/repository/payment.go:227-240` (`MarkAccessSync`) is a second summary writer. A still-provisioned old snapshot can be counted as synced before the new expiry is delivered. `internal/service/subscription.go:60-63` generates a private-ID lookalike ignored by `internal/service/master.go:73-105`. The actual native ID may change on recreation.

**Change.** Preserve application records as immutable evidence. Collapse current delivery to one job, derive current status there, keep the correct client email and UUID and archive old fields only after verification. Remove legacy runtime branches first. See section 5.

**Accept.** Compare all old and new identity tuples and access outcomes on a restored copy, including expired and reactivated users. Payment history remains queryable. One renewal updates one desired state, and existing URLs remain byte-for-byte unchanged.

#### F16 · Unused paths and unnecessarily broad interfaces · Confirmed · S / low

**Evidence.** `internal/repository/payment.go:15-32` and `internal/repository/payment.go:112-144` still expose `ClaimProcessing`, `MarkPaid` and `ReleaseProcessing`. Production uses `ApplyConfirmedPayment`. The old methods are exercised in `internal/repository/payment_integration_test.go:22-56`. `internal/bot/screens.go:377-401` (`formatTraffic`, `formatBytes`) depends on `internal/client/panel/client.go:47-47` for test-only output. `internal/bot/admin.go:56-105` and `internal/config/config.go:115-133` maintain a panel form and profiles hidden in native mode.

**Change.** Remove unused mutation paths after reconciling historical statuses, obsolete panel forms, unused formatter and unused interface methods. Retain the small provider contract where useful, avoid forcing Stars into a remote create/lookup model, and narrow receipt dependencies to what is called. Keep legitimate migration tooling and the Telegram raw-markup bridge.

**Accept.** Search confirms no production caller lost. Replace obsolete tests with historical settlement fixtures. Native admin cannot create infrastructure, payment replay and media/copy flows still pass.

#### F17 · Implicit UTC, lifecycle and progress semantics · Confirmed schema gap · M / medium

**Evidence.** `migrations/00001_init_schema.up.sql:15-34` uses timestamp without time zone while `migrations/00006_payment_checkout.up.sql:5-8` uses timestamptz. `internal/repository/subscription.go:25-32` compares against `NOW()` and `internal/service/access.go:38-42` uses application time. [PostgreSQL interprets unzoned values using session settings](https://www.postgresql.org/docs/16/datatype-datetime.html). `internal/repository/payment.go:246-259` (`scanSubscription`, `scanApplication`) omits `tariff_days`. `internal/model/model.go:104-111` replaces tariff days with the last purchase. No canonical start of the displayed paid window is stored. The schema allows multiple active rows per user even though normal writes serialize.

**Change.** Pin and assert UTC and clock synchronization now. Audit historical meaning before a forward-only conversion. Verify row uniqueness and legal state transitions before constraints. Define last purchased term separately from remaining prepaid time. See section 12 for progress.

**Accept.** Boundary, DST, early renewal, stacked payment, expired renewal, mixed-session and duplicate-history fixtures preserve instants. Missing historical start dates do not produce invented progress. UTC assertions and correct labels are required before launch.

#### F18 · Full catalog, repeated scans and retention costs · Confirmed shape, threshold unknown · M / medium

**Evidence.** `internal/client/panel/client.go:86-91` caps administrative responses at 8 MiB. `internal/client/panel/master.go:27-38` fetches full `inbounds/list`. `internal/service/master.go:47-61` releases the lock during refresh, permitting overlapping cold fetches. `internal/repository/node_client.go:119-139` scans active combinations and summaries each pass. `internal/repository/node_client.go:104-108` retains revoked configuration. `internal/repository/user.go:22-27` stores usernames on first sight. Unchecked invoices have no periodic cleanup.

**Change.** Measure body sizes, coalesce refreshes, prefer a verified small catalog plus selective details if needed, eliminate the summary scan, and purge stale credential material after verification. Define retention by data type. Do not blindly raise memory limits or archive unpaid orders before settlement reconciliation.

**Accept.** A realistic population test shows bounded memory and queue age, actionable alarms before size caps, one refresh per interval under contention, preserved recovery evidence and documented deletion/retention checks.

### P3 — optional after evidence

#### F19 · Extra infrastructure and platform migration · Proposal · L / high

**Evidence.** `cmd/bot/main.go:125-161`, `docker-compose.yml:1-56` and `docs/amsterdam-staging.md:24-30` establish a single poller, one database and a working native deployment. No measured bottleneck or contracted recovery objective establishes a need for multiple writers, a standalone gateway or another platform.

**Change and acceptance.** Defer until a trigger in sections 6, 8, 11 or 13 is observed. Require measured before/after benefit, single-writer fencing, cost comparison and a reversible identity-preserving rehearsal before adoption.

## 5. Responsibility and simplification decisions

### Responsibility matrix for 3x-ui 3.13.5

U references point to exact upstream sources in section 17. Current implementation evidence is in sections 2 and 4.

| Functionality | Current implementation | Native upstream capability | Recommended owner | Required changes | Risks and trade-offs |
|---|---|---|---|---|---|
| Users, plans, paid time | Telegram IDs, Go plans, PostgreSQL | Panel clients, renewal and limits, no matching settlement contract (U2, U6) | Go + PostgreSQL | Enforce commercial lifecycle and single current entitlement | Do not let two systems sell or renew time |
| Orders, duplicate control, receipts | Crypto adapter, locked application, receipt worker | Panel notifications do not prove external payment | Go + provider | F01, F05, decouple receipt | Unknown notifications need review |
| Client identity and UUID | Go chooses UUID and controller email, reads panel record | First-class client, UUID and native subId, many bindings (U2) | Go owns intended identity, master owns native row | Preserve actual values, guard drift | ID and UUID confusion can affect another client |
| Inbound adoption | Deployment enrolls selected tag, Go sees adopted IDs | Master polls, adopts and merges snapshots (U1, U3) | Master + enrollment tooling | Keep approval step and verify adopted address | Node and master numeric IDs differ |
| Central provisioning | Go add, update, attach, detach, delete on master | Client CRUD and grouped remote delivery (U2–U3) | Go expresses policy, master distributes | One desired set per grant, no direct remote writes | API success may precede remote apply |
| Go-to-master reliability | Leased job, retries, readback | Master cannot discover a PostgreSQL payment it never received | Go | Keep durable revisions, bounded retries and repair | Ambiguous HTTP outcome requires verification |
| Offline node and pending sync | Master owns retry and deletion lifecycle | Dirty generation, reconciliation, delete binding, quarantine (U3, U5) | Master, operator for exceptions | Monitor age, identity mismatch and backlog | Offline access can outlast revocation |
| Deadline and revocation | Go expires and requests delete | Panel deadline, disable, auto-renew, runtime removal (U5–U7) | Go authorizes, each panel enforces | Disable automatic renewals, add hold | Existing session cutoff is a separate test |
| Usage and quota | One global Go traffic setting | Local and recent master usage, expiry and reset (U6) | Panels count, Go defines sold policy | Time-only first | A partition prevents a strict shared budget |
| Devices and IPs | No direct device identity on private fetch | HWID on subscription request, source IP limit with Fail2ban (U8) | No paid guarantee yet | Keep off until a real device path is proven | Shared NAT, changing IPs, missing headers and copied UUIDs |
| Node health | Deployment probes, Go snapshot counts | Heartbeat, presence, metrics and accounting diagnostics (U1, U3) | Master plus operator monitoring | Distinguish published from online | Online does not mean accounting is current |
| Locations and host overrides | Go publishes inbound remark, matches public key | Node address, share strategy, sorting and managed hosts (U4) | Master metadata, Go validates publication | Require approved host and safe display name | Additional variants conflict with strict parser |
| Unified feed and format | Private plain/Base64 to validated public VLESS | Raw, JSON, Clash, UA negotiation, optional status links (U4, U9) | Master renders, Go narrows contract | Keep supported subset, remove manual legacy synthesis | New optional fields can break strict consumers |
| Caching and public authorization | PostgreSQL last-good copy plus Go token | Per-request data, shared settings cache, no-store responses (U9) | Go authorizes and retains bounded snapshot | F07 | Stale membership versus refresh outage |
| Page and client import | Telegram instructions and copy | Native HTML, usage, app links and custom templates (U9–U10) | Go for the public origin | Reuse interaction ideas and verified formats | Direct reuse discloses private identity or bypasses business gate |
| Panel authentication | Go cookie/CSRF, deployment bearer, node-sync | Sessions, admin, monitor, node-sync, node-admin, mTLS (U11) | Operator + panel | Separate credentials by purpose | node-sync does not cover the full Go route set |
| Backups and restore | Manual database copies and encrypted credential routine | Panel SQLite backup, import and optional chat export (U12–U13) | Operators orchestrate all stores | Use consistent backup primitives and off-site vault | Restoring one store cannot order distributed replay |

### Component decision matrix

Each verification is a condition for retiring the old path. The default recommendation is **no ongoing legacy runtime** for this one pre-commercial installation.

| Component | Decision | Replacement and benefit | Migration risk and verification |
|---|---|---|---|
| Modular monolith, pgx, migrations | KEEP | One build, one operational unit, transactional grants | Preserve ordered checksums and verify clean plus upgraded DB |
| `servers` table | SIMPLIFY | Initially enforce one controller. Ultimately use deployment-managed endpoint, approved local/remote policy and one protected credential reference. No runtime server inventory needed | Do not renumber the controller or lose its email suffix. Remove table only after FK, credential and rollback consumers disappear |
| `node_clients` and per-node states | SIMPLIFY | Reuse current row as one subscription delivery record with revision, action, lease, retry, observed expiry and snapshot. Removes cross product and redundant statuses | Preserve pending revocations and real identity. Compare counts and replay after crash before enforcing uniqueness |
| Per-node passwords and Telegram registration | REMOVE | Keep only node enrollment secrets in protected deployment state and the master. Keep owner-only statistics. Reduces credential exposure and duplicate inventory | Retire profiles and form after all instances are inventoried. Verify denied admin callbacks and no read of remote credentials by Go |
| Independent provisioning, factory and first-inbound URI builder | REMOVE | Native feed already produces the complete set. Eliminates drift between two writers | Keep shared HTTPS transport, UUID normalization, narrow missing classification, CRUD and membership sync. Verify all supported links and lookup failure behavior |
| Controller login adapter | SIMPLIFY | Consider a dedicated revocable API credential to remove browser login parsing after scope tests. Keep current adapter until proven | An admin bearer is broad. Deny missing scope, rotate without breaking deployment. Do not silently fall back to passwords |
| Legacy `subscription_url`, `server_id`, `client_email`, `sub_id` | SIMPLIFY | Store canonical public origin reference and token, one actual client email/UUID, optional observed private ID if needed for recovery | Compare real rows including historical exceptions. Do not derive a panel subId from the obsolete column |
| `status` and `is_active` | SIMPLIFY | One lifecycle plus deadline and explicit hold policy reduces contradictory combinations | Audit inactive rows backfilled with active status before dropping anything. Compare authorization and renewal decisions |
| Public route, validation, last-good cache | KEEP | Small Go read path survives master-only outages and preserves the contract | Bound staleness and invalidate on security events. Test denial and no empty feed |
| Location/availability tracking | SIMPLIFY | Cache only approved public metadata. Master owns operational telemetry. Avoid a second health system | Cold restart and partial catalog tests must show no invented online claims |
| Reconciliation, backoff and native retry | KEEP | Two distinct failure boundaries, no additional queue service | Validate lost response, delayed delete, fairness and remote lag separately |
| `payment_applications` | KEEP | Unique payment-to-entitlement evidence supports replay and disputes | Preserve IDs and receipt FK. Reconcile historical paid rows before any cleanup |
| Payment summary fields, `RefreshApplications`, old processing methods | REMOVE | Derive current delivery from the job. Keep immutable paid interval and application evidence | Replace dashboard queries and tests first. No history rewritten by subsequent access changes |
| Receipt outbox | KEEP | Crash recovery without repeating ambiguous sends | Provide manual review for uncertain/failed receipts. Never reapply the payment |
| Plans and provider seam | SIMPLIFY | Keep typed terms and provider-specific settlement intake with one confirmed-charge application service | Preserve original currency/precision. No forced lookup abstraction for Stars |
| Deployment scripts, firewall, timers | KEEP | Repeatable immutable node creation and scoped adoption | Pin versions and isolate schema-specific installer code. Rehearse renewal, recovery and drift refusal |
| Settlement reconciliation, hold/rotation, backups and alerts | ADD | Closes proven gaps without another always-on application | Require F04–F12 tests, named on-call ownership and signed-off restoration |
| Separate gateway, HA, decentralization, automatic routing | DEFER | Preserve small operational footprint until measured need | Revisit with quantified incident cost, load or availability contract |

### Reversible migration plan

1. **Inventory first.** On a future protected export, count installations, server records, pending work, duplicate active grants, historic paid/processing rows and unknown mappings. Compare token/origin, grant ID, expiry, UUID, actual controller email, panel GUID, native private ID, approved bindings and snapshot digest. Do not log raw secrets. Freeze if there are unmanaged users or identities. Confirm that there is no other supported independent installation.
2. **Make accidental legacy startup impossible.** Validate configuration before writes. Keep one poller and one controller writer. Archive a known-good native image plus configuration and rehearse backups before changing stored state. First release can retain schema 7.
3. **Retire legacy runtime.** Remove the independent factory branch, first-link synthesis, admin form and obsolete payment mutations. Leave the existing controller row, derived email strings, delivery keys and historical migrations intact. Compare read-only results on a restored fixture. Do not run competing panel writers.
4. **Only then consider storage contraction.** Use new forward migrations to add nullable revision/window fields, backfill in batches, compare shadow reads and atomically switch the one writer. Preserve or explicitly map historical inactive records. Create missing jobs transactionally, reconcile existing grants, then remove unused summaries and redundant fields after a rollback window. No reason to rewrite migrations 1–7.
5. **If multiple old panels exist**, resolve divergent UUIDs by grant with a manual exception list, approve a canonical identity, onboard empty target nodes or use a separately tested supported adoption procedure, and retain old access until the new feed is verified. `deploy/panel.py:247-261` (`register`) deliberately refuses new enrollment of a populated node. Do not bypass that guard, cascade-delete grants or assume native adoption merges arbitrary identities.
6. **Rollback.** Roll back behavior first using a compatible native reader of the expanded schema. `internal/migrate/migrate.go:181-215` (`history`) rejects a database newer than its files. Prepare a compatibility image carrying the same migration history *before* applying additive DDL. Keep the latest payment database. Stop and forward-repair incompatible changes. The independent binary is an access-reducing emergency fallback only, never a routine rollback.

## 6. Control plane, data plane and public interfaces

### Twelve topology decisions

| Question | Answer and basis |
|---|---|
| 1. Master with no local user inbound? | **Yes at source level.** U2–U4 separate adopted records from local Xray runtime. A running panel and its internal services can remain. No claim that all Xray processes should be disabled. Go's guard must change (F14). |
| 2. Only remote user-facing configurations? | **Yes.** Bind only approved remote IDs and verify their advertised hosts. A custom/listen override or fallback can otherwise point elsewhere (U4). |
| 3. Create clients without local binding? | **Yes**, with at least one valid adopted remote ID. `CreateWithContext` checks a nonempty ID set and groups by node. It has no requirement for group zero. Verify on an isolated installation. |
| 4. Subscriptions with remote locations only? | **Yes by query design.** U4 joins on client subId and enabled inbounds without requiring local membership. Disable extra status/managed-host variants for this parser. |
| 5. Public inbound services? | HTTPS for feed and connection page, route-specific webhook only if needed, each data node's Xray listener, TCP 80 while using HTTP-01. Use 443 for public HTTPS on a dedicated host. On the combined address preserve Xray 443 and HTTPS 8443 unless an independently validated binding plan changes it. SSH is operator-only. |
| 6. Outbound-only work? | Telegram polling/sends, provider lookup, master API requests to node panels, backup upload, DNS, time and updates require outbound access and replies. No public inbound Telegram listener with polling. PostgreSQL and Go workers need no direct Internet listener. |
| 7. Private management? | **Yes.** Master API and private feed only from authorized app/operations networks. Remote API accepts inbound management only from master egress or an approved private transport. The present setup uses public addresses with source filtering, not a private-address overlay. |
| 8. Separate public subscription service? | **Possible.** Proxy to the existing Go endpoint through authenticated TLS. A split read service must check current grants and denials against trustworthy state. A proxy alone cannot outlive an unavailable origin. |
| 9. Payment callbacks? | Permit only an explicit HTTPS POST path for each enabled verifier. Staging currently blocks it. Keep raw body, signature and lookup checks. Stars through the existing polling model needs no Crypto Pay webhook for new sales. |
| 10. Move master without changing identities? | **Conditional.** Restore the same DB, GUID, API credentials, keys, bindings, public origin and client UUIDs, update master egress permissions and private addresses, verify queues. Losing the literal public IP breaks the old URL regardless of restored token (F02). |
| 11. Network dependencies? | Direct mode uses master-initiated HTTPS for health, snapshots, configuration, accounting and deletes. Return traffic must work. There is no required independent node-to-master public callback here. Nodes require their own egress, time, DNS and applicable certificate/REALITY dependencies. A configured outbound-tag bridge additionally depends on master Xray (U1). |
| 12. Worth the complexity? | Isolation is valuable when a control failure must leave **both** locations usable, public HTTPS needs the same port or data traffic causes resource contention. It adds a host, backup, updates and firewall dependencies if keeping two locations. Otherwise keep A. |

### Deployment choices

| Option | Hosts for two VPN locations, assuming no legacy forwarding host | Failure boundary and cost | Decision |
|---|---:|---|---|
| A. Combined | 2 | One lost host takes business services and one exit. Other remote may continue. Shared CPU, disk, patch window and trust boundary | Lowest-cost initial choice after gates and measured capacity |
| B. Dedicated master and two nodes | 3 | Both exits can continue independently of control-host loss. Public Go HTTP still fails with that host. One extra VPS and management relationship | Preferred if preserving both locations during control failure is a requirement. Qualify during 4.2 |
| C. B plus independent public gateway | 4 | Useful for a retained IP, traffic isolation, external protection or independent maintenance. Adds two TLS hops, another logging surface and failure point | Only when an actual edge requirement demands it. A forwarding listener may be temporary |
| D. Redundant or decentralized control | Design dependent | Failover requires fencing, duplicate update protection, state consistency and revised operations. Multiple masters can fight over the same client (U1) | Defer. Never use concurrent unsupervised writers |

**Recommendation.** A is sufficient for a small service accepting one-location degradation and a bounded control outage. If the owner requires two surviving locations, choose B directly at migration after proving remote-only behavior. B does not make payments or subscriptions highly available.

## 7. Failure and recovery matrix

**Reading the matrix.** “Master” here means the panel process unless the host is specified. The table describes current option A, with differences for B. “Remote” means a reachable node with healthy local panel, persisted client, working Xray and correct clock. “Existing” means an established tunnel, “new” means a fresh handshake using a saved valid configuration. A new customer or device also needs delivery. “Local rules” means the node panel can apply its last stored expiry and local counters, plus any sufficiently recent master totals. It cannot know unseen changes. Cutoff timing and impact on other sessions require testing. Rows are source-based **inferences**, except the specifically marked staging evidence. Recovery steps are proposals for later authorized use.

| Event | Existing / new tunnels | Expiry and quota | Payments and entitlements | Automatic recovery, loss risk and operator action |
|---|---|---|---|---|
| Master process crash | Remote likely continues / saved remote works. Local Xray may stop or restart with its supervisor | Remote local rules. Local uncertain during restart | Go + PG can commit. Safe cached feeds may work. New delivery stalls | On process recovery both queues should retry. Check failed restarts, private TLS, bindings, dirty state and counters. Possible loss of in-memory traffic deltas |
| Master VPS unreachable | Frankfurt unavailable to affected clients / remote still usable. B leaves both exits | Remote local rules, cross-node usage stale | Bot, HTTP and DB availability depend on partition. Provider can be paid while app cannot observe it | Network recovery usually restores polling. Inspect queues, invoice gaps and stale deadlines. Alert independently of host |
| Master VPS permanently lost | Local exit gone / remote saved profiles likely work. No new central downloads | Remote local rules only | Local PG, master, public and poller lost together. Post-snapshot grants and keys at risk | Manual fenced cold restore, provider replay and identity checks per section 8. Recover IP or maintain compatibility proxy. No automatic election |
| PostgreSQL unreachable | Existing / new saved profiles generally work | Panels keep their existing limits | No dependable reads, grants, expiry queue or receipts. Endpoint may return misleading 404 | Reconnect pool or recover DB, inspect uncertain commits by charge, retry grants and work. No inherent data loss from temporary outage |
| PostgreSQL corrupted | Saved profiles may work / unsafe if wrong state propagates | Last delivered deadlines, possible wrong changes | Orders, tokens, holds and deadlines untrusted | Stop writes and deny unsafe reads. Restore clean point and reconcile provider and panel evidence. Manual, possible loss since clean point |
| Master SQLite corrupted | Remote generally works / saved remote usable. Local runtime and restart unsafe | Remote local rules | PG remains authoritative. Master writes and feed untrusted | Isolate master and pause delivery. Restore matching SQLite, identity and keys, compare with newer grants before reconnect. Lost queue/counter deltas possible |
| Master cannot reach one node | If user path survives, existing / saved new connections may work there. Other nodes continue | Isolated node local rules, aggregate stale | Grant may be committed and master readback may succeed without remote access | **Observed** remote reboot, deferred expiry update and catch-up. Retry on return, check accounting and pending deletes separately. Repair persistent ACL/TLS failures |
| Node cannot initiate traffic to master | No expected change / saved profiles work if replies to master requests succeed | Normal while polling succeeds | No expected effect in direct setup | No callback dependency identified. If reply path fails, previous row applies. Verify stateful return path, DNS and time. No intrinsic data loss |
| Public feed down | Existing / saved profiles work, new device cannot import | Unchanged on nodes | Business state intact if only this route fails. Same proxy may also block webhook | Restore route, TLS and validated snapshot. Do not rotate all tokens. Probe HTTP and synthetic import. No inherent data loss |
| Payment webhook lost | Existing / new only with prior paid access | Previous deadline remains until applied | Provider can be ahead of PG. No existing automated sweep | Provider retry or manual/return check may recover. Check webhook disablement, run trusted reconciliation. Charge evidence may outlive local order |
| Payment confirmed during master outage | Old users may work / new grant unavailable until applied | Old node state | Panel-only failure allows verified PG commit. Host loss leaves provider event pending or missed | Replay missing settlement by unique charge, then repair delivery. If no DB evidence, quarantine mismatch. Review compensation for delay |
| Expiry during master outage | Old session cutoff uncertain / new handshake should fail after local maintenance at delivered deadline | Local deadline, stale aggregate. Auto-renew must be off | With PG up token query expires immediately by DB clock. Host down cannot serve it | Go queues revoke when running. Panel catches up if delivery resumes. Verify runtime absence and stale cached copies. No guaranteed immediate disconnect |
| Renewal during master outage | Existing may continue until prior deadline / new may fail after it | Nodes cannot infer extension | PG can extend once if payment is seen. Old snapshot does not confer extended access | Reconcile newest revision and read back. Replay missing events on host recovery. Check stale delete race, service credit and downtime |
| Revocation while remote offline | If node itself is down, none there. If management alone is down, old session and new saved login may continue | Until stored expiry or local enforcement | Expiry path queues revoke. Manual business suspension currently missing (F04) | **Observed** eventual remote delete and cleanup in staging, not every partition. Verify queued generation and runtime after recovery. Investigate quarantine. Urgent revocation requires authorized local intervention if reachable |
| Certificate expiry | Public or API TLS failure does not itself revoke REALITY credentials. Existing / saved access may work unless service restarts | Local rules unless panel down | Edge cert fails downloads/webhooks. API cert blocks delivery. Shared cert may affect both | Renew and verify actual served chain, host, time and reload. Replay gaps. Never disable verification. No direct ledger loss |
| Application encryption key lost | Running process may retain values / saved tunnel still works | Nodes retain local rules | `PANEL_KEY` protects controller credentials, not PG grants. Cold startup currently aborts on decryption error | Recover matching version offline or provision replacement master credentials and carefully rebind original row. Ciphertext alone is unusable. Audit compromise separately |
| Node token/keyring lost | Remote established / saved credentials generally work | Local rules, aggregate stale if auth fails | PG unaffected. Master cannot deliver without usable credentials | Losing the enrollment copy alone need not interrupt a valid master. Restore keyring or issue a replacement scoped token via trusted node admin, update existing record, verify and retire old secret. Do not re-enroll blindly |
| VPS IP changes | Existing direct sessions to changed IP may drop / saved IP profiles fail until updated | Unchanged on healthy restored node | New master egress can lose node access. A changed public IP can strand users indefinitely | Preserve old listener, update DNS, certificates, UFW source, master address/trust and advertised endpoint as applicable. Republish and verify imports. Identity can survive, reachability may not |

### What autonomy actually means

[Local Xray VLESS](https://github.com/XTLS/Xray-core/blob/v26.12.22/proxy/vless/inbound/inbound.go#L302-L344) authenticates from its local validator. It does not synchronously authorize through the central Go application. The node panel persists clients and runs traffic maintenance. U6 shows the depletion predicate includes the local absolute deadline, local total and sufficiently recent master-pushed usage. The freshness window is **24 hours**, not a 24-hour grace period or a lease on VPN access. It does not add subsequent traffic on other isolated nodes. No hard aggregate ceiling is guaranteed across a partition.

Disabling a client, deleting its identity, removing the runtime user and terminating established sessions are different effects. U7 contains configurable depletion handling and potential restart behavior. Verify both the affected tunnel and an unrelated session. A running core without its panel may continue admitting its existing roster and cannot be trusted to enforce new panel decisions by itself. A clean restart with the same database is much less demanding than restoring an older master against newer nodes.

## 8. Backup and disaster recovery strategy

### Service objectives and schedule

Proposed initial objectives assume small databases, one trained responder with access to an independent provider account, recoverable addresses and an automated backup job. **RPO** is maximum tolerable state loss. **RTO** is time to restore service from incident declaration. Measure them before promising them.

| State | Capture and protection | Proposed objective |
|---|---|---|
| Business PostgreSQL | Consistent custom-format [pg_dump](https://www.postgresql.org/docs/16/app-pgdump.html) every 10 minutes if it finishes comfortably. Include schema history, users, pending orders, provider IDs, terms, applications, receipts, token/origin, holds, delivery and cached credentials. Save role/ownership recreation separately | Latest **verified off-site** recovery point ≤15 min. Require zero unexplained confirmed charges after settlement comparison. This is not zero-loss storage |
| Master SQLite | Every 10 minutes and before/after changes via U13 or [SQLite online backup](https://www.sqlite.org/backup.html). Capture settings, panel GUID, enrollment, bindings, client UUID/subId, queues, traffic baselines, templates and host settings | ≤15 min. Compare master to PG and nodes at restore, irrespective of matching timestamps |
| Each node SQLite and configuration | Hourly plus every enrollment, key, address or configuration change. Include independent GUID, inbound IDs/tags, REALITY private material, public settings, short IDs, certificates, node credential files and counters | ≤1 h for counters, preserve every approved identity/config revision before rollout. Increase cadence before any usage billing |
| Deployment and keys | Versioned protected export on change and daily inventory. Include `PANEL_KEY` versions, optional panel token keyring, controller secrets, Telegram and payment credentials/account IDs, TLS/ACME keys or reissue path, trust anchors, SSH recovery, DNS and provider access, images/digests, Compose/env, nginx, timers, systemd, UFW and deployment options | Recover current and historical keys for every retained snapshot. Avoid circular dependence on lost host or bot |
| Service restoration | Fenced replacement host, sufficient disk and known-good pinned images. Restore HTTP and ledger first if authorization is trustworthy, then writes and node convergence | Aim ≤2 h for verified control/read service and ≤4 h for full reconciliation or single-node rebuild. IP loss or unavailable provider control can invalidate these targets |

**Preserving the RPO.** A lost initial order can include a URL, UUID and tariff that an external receipt alone cannot reconstruct. A recovered charge is not a recovered identity. Prioritize a protected record of issued identities and holds, compare with surviving panel records and pause uncertain access. If even one issued URL or denial may never be lost, introduce durable off-host journaling or suitably synchronous replication before making that promise. Periodic dumps alone cannot guarantee it.

**Capture.** One scheduled job per host is sufficient. Stagger work, reject overlapping executions and alert on missed cycles. Create temporary owner-only artifacts, encrypt before leaving the host using an established authenticated backup tool, send to a separate account/region with restricted append rights and deletion protection, validate ciphertext and test decryption from a separately held recovery identity. Protect off-site account and key escrow with independent access and MFA. Do not send databases through chat. Keep encryption recovery keys outside the backup set. Do not copy a live SQLite main file in isolation or mix WAL/SHM sidecars from another generation.

**Consistency.** There is no distributed snapshot across PG and panel databases. Record capture start/end UTC, store ID, schema/version, panel GUID, image revision, encryption key version, high-water marks for orders/delivery, row counts, hashes and success of off-site verification in a protected manifest. For planned migration briefly quiesce application writers, account for in-flight native work, capture a final matched set and retain a window of provider history on both sides. A timestamp match does not prove that delayed RPCs settled.

**Retention proposal.** Keep intraday recovery points for 48 h, daily for 30 days, weekly for eight weeks and monthly for three months, subject to approved privacy and accounting policy. Keep transaction evidence separately as required. Limit access and expire secrets, prior TLS directories and revoked feeds when their recovery windows close. Alert on age, incomplete manifests, failed encryption, storage quota and inability to restore. Require an integrity check for each artifact, weekly isolated automated restore and a timed operator exercise before launch, quarterly thereafter and after material upgrades.

### Fenced recovery runbook for future implementation

1. **Declare scope and isolate.** Stop or fence the former writer and poller at the provider/network level before enabling a replacement. Preserve corrupted originals and sidecars privately. Recover with no Telegram, payment or node egress. Never start a restored master in reach of production nodes merely to inspect it.
2. **Restore into empty destinations.** Verify checksums, decrypt, match versions and secret generations. Provision roles and restore PG with failure-on-error. Check migration ledger, foreign keys, active-grant uniqueness, hold state, application-to-payment balance, receipts and pending work. Validate SQLite with integrity and foreign-key checks. Verify private key availability and derived public settings without printing them.
3. **Reconcile money and identity before writes.** Compare authoritative provider history across a generous overlap against committed charge IDs, resolve missing/ambiguous charges, replay once, handle refunds and suppress duplicate receipts. Historical `paid_at` records application time in `internal/repository/payment.go:212-216`. Do not blindly start a new full term at restore time. Compare grants, actual controller email, UUID, subId, delivered expiry, tags, address and keys. Include remote-only orphans and deletions missing from a stale backup.
4. **Inspect native pending state.** Check GUID continuity, owner and receiver identity, delivered generations, pending reset, detach, delete and accounting baselines. Compare to current read-only node evidence via an approved method before permitting automatic pushes. A restored queue can contain an already executed operation. Follow U5 for quarantined deletes. Do not clear dirty flags, modify panel tables manually or delete and re-enroll populated nodes as a shortcut. Keep ambiguous peers isolated for manual reconciliation.
5. **Replace master.** Bring up the pinned master with the same clean database, keyring, configuration and GUID. Restore host names, TLS and authorized egress. Open management paths in a controlled sequence after comparison. Verify one known peer first if isolation permits. Confirm one writer, no duplicate peer GUID, matching client memberships, accounting timestamps, pending age and runtime outcomes. Revalidate snapshots before publishing. Reinstate one poller and re-enable sales last.
6. **Replace node.** Fence the old peer. Prefer its own consistent DB and original keys, identity, port, tag, listener and address. Verify TLS and management permissions before reconnection. If unrecoverable, provision a clean new identity through normal empty-node enrollment, verify each approved replacement binding, refresh the public feed, retain overlap where possible and retire old bindings deliberately. Key or endpoint changes require refresh of downloaded profiles even when the subscription URL survives.
7. **Close recovery.** Test an unchanged synthetic URL, real protocol handshake on a disposable account, denied old identity, order replay, renewed deadline, no duplicated receipts, alerts and fresh off-site backup. Record actual RPO, RTO, unresolved counter deltas, customer impact and credits. Restore automation should default to isolated targets, compare manifests and require an operator release before any external writes.

**Can a restored master resume without recreation?** Plausible with intact GUIDs, compatible databases, enrollment secrets, client identities and safe pending work. U1, U5 and U12 support that path. There is no source guarantee of safe stale replay. A fresh empty master, even at the same IP, is not equivalent. The enrollment script does not implement disaster recovery of populated nodes.

### When to pay for redundancy

| Strategy | Benefit | Cost, remaining risks and trigger |
|---|---|---|
| Automated off-site copies and cold restore | Lowest operating cost, recovers corruption as well as loss | Launch choice after timed proof. Accept recovery window and replay |
| Warm standby | Removes host acquisition and installation from RTO | Pay for spare host when provisioning dominates measured outage. Keep writers, polling and master egress fenced |
| PG base backups + [WAL archiving/PITR](https://www.postgresql.org/docs/16/continuous-archiving.html), then replication | Smaller ledger RPO, optional faster promotion | Add archiving when dumps miss time/size targets. Replica can copy corruption, async replication can lose commits, neither restores master or old IP |
| Active-passive control | Faster service failover | Requires independent failure domains, single leader, PG promotion, master continuity, secrets, endpoint routing and rehearsed fencing. Justify against an availability target |
| Decentralized writers | Can reduce central dependency for certain operations | Conflicting commercial grants, deletes, quotas and identities need a new consistency model. Existing remote tunnel autonomy already covers the principal offline use case. Defer |

Compare additional monthly cost including on-call time with incident frequency times avoidable outage hours times affected contribution margin per hour, plus expected refunds, support, churn and contractual penalties. Escalate when repeated drills miss the approved budget or the risk-adjusted saving exceeds the incremental cost. A mandatory contractual RPO overrides a simple cost comparison.

## 9. Public subscription delivery

**Keep the Go endpoint.** The current public token and business authorization are valuable independent of the renderer. The master feed stays private and cookie-free. The public route should do one small, bounded database lookup and serve a prevalidated representation. It should never initiate provisioning or contact the control API on a customer's request.

| Property | Actual behavior and review |
|---|---|
| Token and identity | `internal/service/subscription.go:60-63` uses `uuid.NewString()` independently for token, subscription ID, panel UUID and legacy subId. [google/uuid v1.6.0](https://github.com/google/uuid/blob/v1.6.0/version4.go#L13-L56) provides 122 random bits in UUIDv4. `migrations/00005_unified_subscriptions.up.sql:11-17` supplies unique database tokens. `internal/bot/webhook.go:69-74` checks canonical UUID text, not version, then requires a grant lookup. Sufficient entropy for this use. Exposure, not guessing, is the main risk. |
| Entitlement | `internal/repository/subscription.go:30-32` requires active flags and future expiry, independent of cleanup. Unknown/expired/inactive tokens yield 404. `internal/service/master.go:114-134` filters delivery states. A revoked job under an otherwise active grant can produce empty 200. Fix F07. |
| Snapshot trust | `internal/client/panel/master.go:76-105` allows a narrow private ID alphabet, HTTPS only, no session cookies, a client-specific UA and 1 MiB maximum. `internal/client/panel/client.go:49-56` refuses redirects. The parser checks one VLESS link per eligible target and rewrites fragments. Cached reads perform weaker structural checks. Restrict write access, record validation revision and revalidate after restores or policy changes. |
| Cache timing | `internal/service/master.go:45-62` caches catalog for one minute between successful loads. `internal/repository/node_client.go:104-112` schedules success +1 h, configuration failure +6 h, transient backoff 1–60 min. These are due times, not guarantees. A changed catalog alone does not immediately wake every user. Auth failures, malformed bodies and partial lists can fall into different retry categories. |
| Refresh contract | For an initial policy allow last-good for up to 3 h since validation, only within the earlier of paid and last applied expiry and with an unchanged safe identity and no known unsafe membership. Measure and adjust. Keep a safe prior set during an additive rollout only if no old target is disallowed. Force prompt revision refresh on removal, key or address change. Fail closed if policy cannot be established. |
| HTTP | `internal/bot/webhook.go:53-92` has bounded headers, request timeouts, GET only, 32 in-flight requests, a 5 s DB budget, text/plain and `Cache-Control: no-store`. No shared cache, ETag or caching of error responses is needed. Keep the staging per-IP limit (2/s, burst 10) as a starting point, tune for shared NAT. Configure edge-generated errors and redirects to avoid URL reflection and storage. |
| Leakage and rotation | Public path and private feed are bearer credentials. DB URL, token, config URI, Telegram text/button, clipboard, browser history, screenshots, redirects, support tickets and request logs are separate exposures. Store only necessary fields, suppress paths in app/proxy/trace/error logging and disallow third-party previews. Restrict DB access and encrypt disks/backups. A token hash alone cannot regenerate a copyable URL. Use recoverable secret storage if stronger protection is needed. F04 handles rotation. |

### Delivery alternatives

| Option | Benefits | Rejection or condition |
|---|---|---|
| Direct native URL | Fewer application steps, native metadata, formats and page | Exposes another bearer, loses stable Go origin and independent checks, couples refresh to panel outage and native renewal behavior. Reject |
| Reverse proxy rewriting public ID to private ID on every request | Can preserve path with a mapping and authorization | Still must authorize, redact, transform and handle master failure. Header and format variants complicate validation. No demonstrated benefit |
| Existing Go HTTP with bounded persisted snapshot | Stable URL, panel-outage isolation, business gates, safe labels | Keep. Accept explicit bounded staleness and monitor refresh age. No separate subscription service |
| Separate public gateway | Useful if preserving an old address or isolating traffic | Adds operations. Does not grant origin independence without trustworthy authorization state. Defer outside F02 |

## 10. Security and operational release gates

The table maps controls to the findings above. Positive controls in source do not certify a running host. Tests below are future isolated checks. No external scan was performed.

| Area | Evidence and existing protection | Required before launch |
|---|---|---|
| Webhooks and replay (F01, F05, F11) | `internal/bot/webhook.go:104-126` POST, 1 MiB cap. `internal/client/crypto/client.go:73-89` verifies original bytes with constant-time comparison. `internal/client/crypto/client.go:130-178` uses provider lookup, token header and timeout. No event-age check. Duplicate valid requests can still consume resources | Preserve raw body, verified TLS, exact path/method, independent rate and concurrency budgets, no body logging. Deduplicate after authentication, reconcile late events even if quarantined. No IP-only trust. Alert on unmatched orders and repeated signature failures |
| Grants and abuse (F04–F07) | `internal/bot/bot.go:102-138` private-chat guard. `internal/bot/admin.go:14-21` allowlist. `internal/service/payment.go:113-155` manual owner and provider validation | Per-user checkout/check throttles, cap open pending orders and concurrent provider lookups, handle abuse holds and refunds with audit evidence. Avoid treating link fetches or NAT IPs as devices |
| Telegram legal/support text (F01) | `internal/bot/screens.go:346-346` and `internal/bot/screens.go:412-415` link to different policy/agreement URLs. `internal/bot/bot.go:86-93` registers no `/paysupport` | Confirm operator ownership, accurate and consistent terms, price, privacy, retention, support and refund policy. Obtain applicable business/regulatory review before sale. Do not infer the contents of linked pages |
| Panel/API (F03, F08, F12) | `internal/client/panel/client.go:94-188` authenticates via login, rotated CSRF, cookie jar, bounded reauthentication and conservative error parsing. `internal/client/panel/client.go:190-208` normalizes UUID. `deploy/panel.py:210-221` uses node-sync, `deploy/panel.py:225-261` verified TLS and selected tags | Restrict master API and feed by network, require verified HTTPS and protected paths. Separate enrollment admin, node sync, monitoring and app credentials. Rotate and revoke old tokens, remove enrollment copies. Verify scope with exact GET/attach/delete calls. Never use blanket TLS skip |
| Secrets and key recovery (F10, F12) | `internal/repository/credentials.go:20-58` uses authenticated AES-GCM with random nonce and server-ID binding. `internal/repository/credentials.go:64-109` rotates offline atomically. `internal/repository/server.go:40-61` decrypts every row. `.gitignore:1-27` and `.dockerignore:1-11` exclude sensitive build inputs | Limit process/host access. Use owner-only secret files or equivalent, narrow mounts and keep backups in a separate trust domain. Preserve key versions. Re-encrypting PG does not rotate a live password. Check upstream `NODE_TOKEN_ENCRYPTION`, plan migration with supported keyring and reversal before enforcing. Never store recovery keys solely beside ciphertext |
| Database and process (F11, F12, F17) | `docker-compose.yml:2-15` has no public DB port. Development uses initialization role. `docker-compose.release.yml:3-8` overrides DB credentials. `docs/deployment.md:24-46` provisions separate owner. `internal/repository/postgres.go:10-27` uses default pool | Use release role without superuser, private same-host network, tested DB connection budget, UTC and statement/lock limits. Require verified DB TLS across hosts. Prefer separate migration credentials and restricted runtime DML after decoupling startup migrations. Protect DB error logs from parameters |
| SSH, firewall and TLS (F12) | `deploy/bootstrap-node.sh:130-165` checks configuration drift and UFW boot dependency. `deploy/bootstrap-node.sh:224-262` applies source restriction and renewal timer. `deploy/firewall.sh:3-18` and `deploy/healthcheck.sh:15-50` check persistence and listener. `deploy/panel.py:65-101` seeds only the empty pinned SQLite install | Key-only SSH, limited sources or private operator access, verified host keys, provider MFA and rescue console. Restrict both IP families and Docker forwarding. Recheck bridge rules after recreation. Avoid permanent public root password access. Test version changes before using the schema-specific bootstrap |
| Certificate operation (F10–F12) | `deploy/renew.sh:13-37` verifies chain, key and remaining hour, swaps a symlink and may restart x-ui. [lego 5.10.3 run](https://github.com/go-acme/lego/blob/v5.10.3/cmd/cmd_run.go#L82-L108) handles existing material via renewal. `docs/frankfurt-staging.md:23-23` and `docs/amsterdam-staging.md:9-9` record short-lived certs | Observe a complete scheduled replacement, fingerprint served by each listener, failed reload alarm and effect on tunnels. Stagger nodes, bound old key-directory retention and warn well before expiry. Staging timer success alone is insufficient |
| Build, supply chain and releases (F10, F12) | `Dockerfile:1-19` pins builder, runs scratch/nonroot. `docker-compose.yml:17-24` read-only, no capabilities, no new privileges. `.github/workflows/ci.yml:36-66` vet, lint, govulncheck, unit/race. `.github/workflows/ci.yml:91-141` integration, smoke and Trivy. `.github/workflows/publish.yml:16-84` protected ref, archive digest and revision checks | The verified merge passed. Trivy filters unfixed issues and scans the bot image only. Pin the deployed digest, record current PG image, review upstream panel, bundled Xray, lego, OS and PostgreSQL updates independently. Track unfixed advisories, patch ownership and upgrade rehearsal. No clean bill of health for all dependencies |
| Rollback and logging (F03, F10, F11) | `internal/migrate/migrate.go:78-145` migration lock, per-file transactions, reduced SQL diagnostics. `internal/migrate/baseline.go:44-78` historical verification. `.github/smoke.sh:96-138` restart and receipt checks. `docs/deployment.md:75-79` compatibility caveat | Rehearse a compatible rollback and forward repair against a restored copy, including schema history, keys and multiline snapshot. Restrict registry writers and verify release-tag protections. Redact even failure traces, proxy errors and crash reports. Keep route templates, counters, durations and random correlation IDs only |

**Minimum monitoring.** Assign a human responder and an independent alert destination. Start with proxy, systemd/Compose and database checks plus native node diagnostics. Track business confirmation-to-grant delay, pending/ambiguous charges, unconfirmed receipts, time since worker success, oldest due action by type, expired-yet-enabled users, safe feed age, 4xx/5xx and latency by route, master auth failures, dirty/quarantined generations, heartbeat and **last successful accounting merge separately**, DB pool waits, disk, RAM, swap, bandwidth, certificate time and off-site recovery age. Avoid per-user metric labels. Add a low-privilege synthetic subscription with a designated operator, and monitor the content without recording it. Alert on sustained failures, any unresolved identity mismatch, stale backup or approaching certificate expiry.

## 11. Scalability and operating cost

**Definitions.** Registered users are all Telegram rows. Active subscriptions are paid, enabled, unexpired grants. Concurrently connected users are a time-varying subset and may have multiple devices or flows. A session, unique IP and paid user are different measurements. Stored users affect history size, active grants drive reconciliation, and concurrent traffic drives the data plane. Neither a staging reboot nor the small idle-memory observation in `docs/amsterdam-staging.md:5-10` is a throughput test.

### Illustrative demand model

Assume one active grant per buyer, two eligible targets each, one successful refresh per hour per grant, evenly spread client feed retrieval every six hours, 20% simultaneous users and 2 Mbit/s average payload per simultaneous user during the modeled interval. These are deliberately simple sensitivity inputs, not customer observations. They exclude bursts, protocol overhead, multiple devices, retries, updates and egress billing rules. Replace them with measured distributions. Registration count is independent and left unspecified.

| Active grants | Concurrent users at 20% | Total modeled payload | Required grant checks/min | Mean public GET/s | First questions to measure |
|---:|---:|---:|---:|---:|---|
| 10 | 2 | 4 Mbit/s | 0.17 | 0.00046 | Fixed VPS costs, support, recovery, endpoint retention |
| 100 | 20 | 40 Mbit/s | 1.67 | 0.0046 | Node skew, egress allowance, CPU steal, renewal spikes |
| 1,000 | 200 | 400 Mbit/s | 16.67 | 0.046 | Full catalog bytes and SQLite work, slow panel service time, bandwidth and connection churn |
| 10,000 | 2,000 | 4,000 Mbit/s | 166.67 | 0.463 | Current hourly schedule impossible for one worker. Measure node fan-out, memory, writer contention, traffic and recovery drain before scaling |

**Hard scheduling bound.** One worker, 100 jobs and at least 60 seconds of rest gives at most 6,000 completions/hour even if panel I/O took zero time. With mean sequential job time `t` seconds and phase overhead `h` seconds, a full batch yields about `360000 / (60 + 100t + h)` jobs/hour. At 1,000 grants, even with no other work or overhead, mean service time must be at most 3 seconds to sustain the hourly schedule. For 10,000 it is impossible at any nonnegative time. A steady unchanged master grant still normally needs lookup, readback and feed, plus amortized discovery. Extra API mutations and failures reduce headroom. New payments compete with the same serialized HTTP client. This is arithmetic from F09, not a benchmark.

| Component | Bottleneck and measurement | First remedy and escalation trigger |
|---|---|---|
| Go | Sequential delivery, serialized requests, catalog allocation, Telegram upload locks and 32 HTTP slots. Measure p95/p99, queue age, goroutines, heap, mutex wait, 429s | Split urgent scheduling, coalesce reads, bound concurrent work. Add parallelism by distinct grant only after correct ordering and panel tests |
| PostgreSQL | Three public reads, connection held during checkout creation, default pgx pool, growing orders, application summaries, due scans and joins | Use one indexed access query, transactional job and retention policy. Inspect plans, buffer I/O, lock waits and vacuum with realistic active-to-history ratios. Increase pool only when measured server headroom exists |
| 3x-ui master | Full list under 8 MiB app response cap, bounded 1 MiB feed, SQLite writes, client stats and link rendering. U14's catalog lacks some validation fields | Warn at 50% of parser limits and act before 75%. Test selected details or changed-catalog refresh, avoid extra reads only if verification is equivalent. Consider supported panel DB changes only if contention persists |
| Native synchronization | With A grants and L locations, potential A × L memberships. Dirty pushes, snapshot change bursts and offline catch-up dominate joins/removals | Measure per-peer merge age, RPC bytes, pending age, retries and deletes during catalog change. Stagger enrollment and isolate slow peers. Do not add a Go writer per peer |
| Public feed | Synchronized app refresh, reconnect herd and malformed requests matter more than mean requests | Load-test bursts, invalid UUIDs, database loss and retry behavior. Preserve no-store. Separate edge only for a demonstrated protection or placement need |
| Xray and VPS | Network port and monthly transfer, destination skew, packet/connection rates, CPU, RSS, descriptors, swap and reboot pressure | Measure concurrent tunnels and throughput on representative nodes, including one-node loss. Upgrade the saturated resource or add a location when remaining capacity misses policy |

**Proposed pilot thresholds.** Alert if a healthy-master grant or revocation is more than 5 minutes overdue, any unreviewed payment discrepancy persists for 15 minutes, snapshot refresh exceeds 90 minutes, or a peer's accounting is stale for multiple expected polls. Investigate sustained CPU or link use above 70% for 15 minutes, memory pressure/swap, disk above 75%, forecast monthly transfer above 80% of allowance, PG pool waits or recurring 429/5xx. Reserve headroom for failover when required. Recalibrate against measured peaks and paid-service commitments. Warning thresholds do not authorize an automatic purchase.

Monthly cost equals control and node VPS fees, metered transfer, retained IP/forwarding, backups, DNS, monitoring, payment costs and operator time. Model bytes from the integral of actual bit rate over time divided by eight. Do not extrapolate the simultaneous-use example to continuous monthly billing. Test CPU and bandwidth separately from API throughput.

## 12. Stage 4.1 — Telegram UX and connection-page plan

No UI or runtime change is part of this audit. Preserve the current language, private-chat constraint, photo/text fallback and the user's existing URL. `internal/bot/screens.go:144-194` already shows status, expiry, remaining time, server count, a personal URL, copy, renewal and home. `internal/bot/screens.go:244-252` has a separate long instructions screen. Replace the active user's instruction route with the page and keep brief help for blocked or unsupported clients.

### Screen contract

- Display paid state, last purchased term in **days**, UTC expiry, remaining days rounded up for a partial day, a ten-segment bar and a short list of published location names. If a location count is large, use the existing paginated view (`internal/bot/screens.go:196-242`). Never promise all locations are online from cached links.
- Extend the read model with tariff and period evidence. Distinguish the last purchase from the whole prepaid interval. Proposed progress is elapsed fraction of uninterrupted paid access since activation or last lapse, `clamp((now - start) / (expires - start), 0, 1)`, recomputed on render and refresh. Preserve start on early renewal, reset on lapse and label stacked terms. If start is unknown or interval invalid, omit the bar and show the truthful deadline. Do not infer start by subtracting the last term after stacking.
- Render active, configuring, delayed renewal, temporarily unavailable, expired, held and never-purchased states explicitly. Show the stable URL and **Connect device** only when a valid snapshot is available. Keep **Copy**, **Renew subscription** under an approved sales policy, and **Main menu**. Provide refresh/support for pending and denied cases. Do not ask a paid customer to pay again to fix provisioning.
- Prefer existing escaped HTML and native inline keyboard. [Bot API formatting](https://core.telegram.org/bots/api#formatting-options) supports HTML, MarkdownV2, block quotations, expandable quotations and code/preformatted text. HTML already has escaping and tests. MarkdownV2 would add a second escaping convention. Keep the URL in its own monospace block, separate from quotation formatting. A blockquote is presentation, not a copy guarantee.
- **Retain the copy button.** [CopyTextButton](https://core.telegram.org/bots/api#copytextbutton) specifies 1–256 characters. Client-specific tap, long-press and selection behavior for code is not guaranteed by the formatting API. Preserve the long-URL fallback and test old and new clients. `internal/bot/screens.go:15-34` and `internal/bot/render.go:225-275` justify the raw keyboard and multipart workaround for the pinned SDK.
- Use short opaque navigation actions (the [inline keyboard](https://core.telegram.org/bots/api#inlinekeyboardbutton) allows 1–64 bytes of callback data), acknowledge callbacks promptly, re-authorize the sender on each navigation and edit current media/caption or text where supported. Respect [caption](https://core.telegram.org/bots/api#editmessagecaption) and [text](https://core.telegram.org/bots/api#editmessagetext) limits of 1,024 and 4,096 characters after entity parsing. Preserve unchanged-message handling and the existing full-text fallback in `internal/bot/render.go:60-129`. No scheduled edit loop for progress.

### Minimal public page

1. Serve one small responsive HTML document, local CSS and a self-hosted script using Go `embed` and the existing HTTP mux. Update future Docker build inputs because `.dockerignore:1-11` currently excludes new static file types. Allow just this route and its assets through the proxy. Use semantic buttons, keyboard focus, large touch targets, accessible status feedback and a manual fallback with JavaScript disabled.
2. Open an HTTPS URL such as `https://service.example/connect#<opaque-token>` from a deliberate button. Use a fixed trusted public base to construct the canonical subscription URL. For old-origin cohorts preserve the original base explicitly, for example by serving the page at that origin. Never accept an arbitrary destination or token-bearing query. Validate the token shape, read the [fragment locally](https://developer.mozilla.org/en-US/docs/Web/URI/Reference/Fragment), immediately [replace the history entry](https://developer.mozilla.org/en-US/docs/Web/API/History/replaceState) with the clean page path and keep the value in memory only. Do not fetch the VPN feed merely to show instructions.
3. The fragment still exists in the source Telegram message and can be seen by the browser or installed application. A fragment reduces HTTP leakage, it does not prevent screenshots, clipboard history or a malicious URL-scheme handler. For higher assurance use a short-lived single-purpose exchange code backed by the existing DB. Add that only if the threat model warrants the extra request and expiry UX.
4. Use `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, no indexing, no redirects on the sensitive route, `nosniff` and a restrictive CSP limiting scripts/styles/assets to self and forbidding framing, base changes, forms and unneeded connections. No analytics, service workers, third-party fonts, storage, external QR encoders, tokenized links to download sites or automatic app launches. Installation links are fixed HTTPS destinations with no opener/referrer. Never emit bearer data into error telemetry.
5. Preselect Android, iOS/iPadOS, Windows, macOS or Linux using client-side hints only. Make manual selection always visible, including unknown desktop and iPad desktop mode. Offer **Install → Import → Choose a location → Connect**. Use explicit user gestures for imports, [clipboard writes over HTTPS](https://developer.mozilla.org/en-US/docs/Web/API/Clipboard/writeText) and external-browser help. Always allow manual select/copy, paste into the client's subscription URL field and refresh. Opening another app is not evidence that import succeeded.

### Verified client choices

Here **U** is the exact public HTTPS feed URL, not a VLESS line, a private native subId, or the connection webpage. **E(U)** is a URL-component encoding of that URL. Test current OS/client builds and Telegram's in-app browser before enabling each button. The official download hubs below are proposed installation destinations. Do not mirror app packages.

| Client and pilot platforms | Evidence and proposed action |
|---|---|
| [Happ downloads](https://github.com/Happ-proxy) · mobile and supported desktops | The [client documentation](https://github.com/Flyfrog-LLC/Happ-docs/blob/e407a667e7b265b2ac70c41bd48d6effe5914c8f/faq/adding-configuration-subscription.md#L53-L66) verifies a normal web subscription, clipboard, QR and deep-link support. 3x-ui's own U10 generates `happ://add/U`. The exact plain URI was not independently specified in the reviewed client documentation. Treat it as a candidate only, ship manual copy first and require vendor confirmation or verified client source plus a device test. The paid Happ refresh confirms the feed, not this deep link |
| [INCY downloads](https://github.com/INCY-DEV/incy-platforms#downloads) · Android, iOS, Windows, macOS, Linux | [Official deep links](https://docs.incy.cc/en/deep-links/) explicitly illustrate `incy://import/U` with an HTTPS subscription and document the add alias. Prefer the documented import form, check per-platform handler registration |
| [v2RayTun](https://v2raytun.com/) · Android and iOS first | [Official deep-link contract](https://docs.v2raytun.com/deep-link) gives `v2raytun://import/U`. Test preserving the old port and HTTPS path. Gate desktop options on current official availability and testing |
| [v2rayNG releases](https://github.com/2dust/v2rayNG/releases) · Android | [Manifest](https://github.com/2dust/v2rayNG/blob/e20a08af60cdf2fe6675421ddc7991f94b23e8e6/V2rayNG/app/src/main/AndroidManifest.xml#L249-L258) and [receiver](https://github.com/2dust/v2rayNG/blob/e20a08af60cdf2fe6675421ddc7991f94b23e8e6/V2rayNG/app/src/main/java/com/v2ray/ang/vm/UrlSchemeViewModel.kt#L22-L56) accept `v2rayng://install-config?url=E(U)` or the `install-sub` host. Test decoding once from the page with the simple canonical URL, including refresh after import |
| [v2rayN releases](https://github.com/2dust/v2rayN/releases) · Windows, Linux, macOS | [ConfigDbHandler](https://github.com/2dust/v2rayN/blob/fe2afb850014acefae075b6fc20d93da394b4c6f/v2rayN/ServiceLib/Handler/Data/ConfigDbHandler.cs#L1427-L1438) recognizes pasted HTTP(S) subscriptions and [stores URL entries](https://github.com/2dust/v2rayN/blob/fe2afb850014acefae075b6fc20d93da394b4c6f/v2rayN/ServiceLib/Handler/Data/ConfigDbHandler.cs#L2016-L2048). Use manual subscription import and update. Internal share formats are insufficient evidence of an OS subscription installer |
| Other clients | U10 also lists V2Box, Shadowrocket and Streisand. Defer these buttons until the client vendor or source confirms their exact subscription syntax and the plain multi-link feed works. The five clients above already cover the requested platforms |

**Can the native page be reused?** U9–U10 provide a browser page, status, usage, links, QR-oriented interaction and app choices. The bundled platform detector is Android/iOS-centric. Its URLs are built around the native subscription origin/ID. Serving the page directly would require exposing the private identity or a mapping and potentially rewriting outputs and access policy. Reuse the interaction pattern and verified client contracts, implement a small independent static page and avoid copying upstream frontend code. No React, Node, separate service or new database is justified.

**4.1 acceptance.** With synthetic data test active, delayed, held, expired, stacked and historical-unknown terms. Verify copy bytes, link length extremes, callback replay, caption fallback, fragments, denied clipboard, missing app, wrong platform, app already installed, manual import and refresh without duplicate subscription. Record client version and result on Android, iOS, Windows, macOS, Linux and Telegram mobile/desktop/web where supported. Check server logs, history, browser network requests and third-party navigation for leakage. Use no paid token.

## 13. Management platform comparison

This comparison uses public architecture and source evidence. It does not infer a commercial vendor's private production design, uptime or throughput. A platform that centralizes control can still use independently operating data nodes. Central provisioning, independent session admission and recovery of commercial state are separate capabilities.

| Dimension | Current 3x-ui 3.13.5 | Remnawave | Marzban |
|---|---|---|---|
| Separation and enrollment | Full panel on each node, master polls and manages selected inbounds. Local traffic optional | [Control panel and separate node API](https://docs.rw/install/remnawave-node/) restricted to panel source | [Panel and remote node service](https://gozargah.github.io/marzban/en/docs/marzban-node) with certificate and Xray/service ports |
| Client provisioning | Shared client with inbound memberships. Go selects eligible locations | [User expiry and internal squads](https://docs.rw/learn-en/users/) map access, [nodes](https://docs.rw/learn-en/nodes/) run assigned configuration | [Central users, host and Xray settings](https://gozargah.github.io/marzban/en/docs/introduction) propagated to managed runtimes |
| Subscription boundary | Native feed and page plus stable Go authorization | [Optional separate subscription page](https://docs.rw/install/remnawave-subscription-page/), separate-server option | Native multi-client subscription support and [host settings](https://gozargah.github.io/marzban/en/docs/host-settings) |
| Limits and traffic | Local deadline, local usage and fresh master totals, node accounting merge | User expiration, squad policy and centrally reported [node and usage statistics](https://docs.rw/learn-en/quick-start/) | [Periodic usage collection](https://github.com/Gozargah/Marzban/blob/7f396db3e703d71a28060bc9ce4a532ec64cb1f4/app/jobs/record_usages.py#L130-L225) and [scheduled expiry review](https://github.com/Gozargah/Marzban/blob/7f396db3e703d71a28060bc9ce4a532ec64cb1f4/app/jobs/review_users.py#L54-L120) |
| Monitoring and failure | Heartbeat, independent snapshot freshness, queued and quarantined deletes. Stale restoration requires review | [Metrics and dependencies](https://docs.rw/install/environment-variables/). Test reconciliation and disconnected enforcement before treating as equivalent | [Core health job](https://github.com/Gozargah/Marzban/blob/7f396db3e703d71a28060bc9ce4a532ec64cb1f4/app/jobs/0_xray_core.py#L11-L68). Test offline deadlines, distributed counters and replay |
| Scale and operating cost | Reuse installed Go binary panels, SQLite, native jobs and existing deployment. Measure roster and mutation limits | Adding nodes follows the panel model. [Panel setup](https://docs.rw/install/remnawave-panel/) plus PostgreSQL and Redis-compatible service adds operations. More attractive for complex access groups | Central Python panel, remote node processes and periodic jobs. Different backup, enrollment and API contract. More exits do not by themselves remove scheduler limits |
| Commercial ledger | Existing Go authority remains needed | Preserve own settlement, tariff, support and stable URL requirements | Same. A panel switch does not solve Telegram sales policy |

**Decision.** Stay with 3x-ui conditionally. Two-node staging established that the core distribution requirement works. Most excess implementation is transitional Go code. A durable payment-to-controller path and an authorized public endpoint are product requirements on any of these platforms. An upstream objection to production use, failed recovery drill, unsupported isolation, recurring synchronization failures, a measured scaling wall or a hard device/usage contract can justify reconsideration. No equal guarantee of autonomous cutoff or lossless replay has been established for the alternatives.

**Replacement cost.** Before migration prove import of UUID, actual email, deadlines, assigned hosts, protocol settings and keys, subscription refresh under the old path, counter/reset semantics, held identities and rollback. Budget for new provider adapter, node bootstrap, operational training, backups, delayed settlements, two temporarily maintained fleets and device support. Use isolated synthetic comparisons followed by a controlled cohort. Do not have two masters write the same clients. A feature comparison alone is insufficient.

## 14. Test coverage and release evidence

The tree contains 19 Go test files and 62 top-level `Test...` functions, plus deployment and container fixtures. Counts are an inventory, not proof of coverage. The merge CI results were reused. The database, signed test provider, panel fixtures and staged installations prove different things.

| Existing evidence | What it establishes | Missing high-value case and finding |
|---|---|---|
| `internal/repository/payment_integration_test.go:22-166` (`TestPaymentApplicationPostgres`), `internal/service/payment_test.go:124-265`, `internal/client/crypto/client_test.go:19-72` | Transactional application, concurrent duplicate handling, ownership, mismatch, retry and signature checks | Two distinct concurrent first purchases, restart between external create and order save, missed-event reconciliation, Stars pre-checkout, duplicate charges and refund (F01, F05) |
| `internal/service/payment_integration_test.go:24-209` (`TestCheckoutToUnifiedAccess`) | Checkout to access, partial delivery, later enrollment, expiry and recovery with simulated panels | Same PG flow with native-only catalog, paid time preserved over delayed catch-up and restart (F06–F09) |
| `internal/repository/operations_integration_test.go:25-212` | Encryption/rotation, receipt claims, failure isolation and stale SQL completion rejection | A stale external side effect after renewed readback, rollback after key rotation and restored stale queues (F06, F10) |
| `internal/client/panel/client_test.go:138-325`, `internal/client/panel/master_test.go:11-63`, `internal/service/master_test.go:19-176` | Conservative missing detection, session, parsing, membership changes and simulated cache eligibility | Wrong destination with matching key, unexpected catalog contraction, shared keys, missing prefix, real remote-only startup and age-bounded feed (F03, F07, F08, F14) |
| `internal/bot/flow_test.go:124-227`, `internal/bot/render_test.go:53-319`, `internal/bot/screens_test.go:34-123` | Webhook guard, receipt delivery, invalid token, overload, UI and fallback behavior | Full valid-token HTTP sequence, no usable snapshot, expired/held state, DB errors and devices. Test stale callbacks near simultaneous receipt edits (F04, F07, F17) |
| `internal/migrate/migrate_integration_test.go:67-236`, `internal/config/config_test.go:13-155`, `internal/worker/expired_test.go:28-59` | History, restart, environment precedence, phase cancellation and batch bound | Rollback compatibility, UTC equality, disabled-provider historical settlement, no starvation under sustained timeout (F05, F09, F17) |
| `deploy/test.sh:1-55`, `deploy/test_panel.py:48-111`, `.github/smoke.sh:82-138` | Isolated plans, firewall boot helper, registration replay/drift, Telegram fixture, migration and restart smoke | Entire scheduled certificate replacement, powered-off host recovery, lost controller, credential rotation and remote data-plane independence (F10–F12) |
| `TESTING.md:63-111` and `docs/amsterdam-staging.md:22-30` | Manual checklist, two-host staging evidence and known limitations | Checklists require dated outcomes, device versions and redacted evidence. A simulated third inbound is not a third hosted node |

## 15. Proposed roadmap and implementation sequence

This is a proposal for [ROADMAP.md](../ROADMAP.md), not a change to that file. Keep completed stages and their evidence. Amend `ROADMAP.md:12-22` to distinguish historical independent-panel completion, current native delivery and owner-confirmed Happ refresh. Update `ROADMAP.md:24-41` with the verified merge workflow, conditional platform decision, retirement of legacy support and payment/recovery gates. Preserve the existing open points on invoice creation and load.

**Dependencies before development.** Approve the sales model, exact URL obligation and acceptable outage. For all future stages block new unsupported sales, preserve old settlement and avoid production writes until backups exist. The sequence below retains the requested stage numbers. Pull the fail-closed configuration guard forward and make recovery proof a prerequisite for irreversible simplification or infrastructure movement.

| Stage | Scope and order | Exit gate |
|---|---|---|
| **4.0 — Architecture and simplification audit** | This decision record, review of F01–F19 and selection of launch policy | Owner decisions recorded. No production changes |
| **4.1 — Telegram UX and connection page** | First close accidental mode selection and sales exposure (F01, F03). Define period/identity contract and safe HTTP states (F07, F17). Then implement the small screen/page and client matrix using synthetic data | No new unsupported checkout. Accurate tariff and remaining days, usable copy/import, privacy checks. Stable existing URL |
| **4.2 — Control plane isolation** | Make native the sole writer, retire runtime legacy controls, qualify conditional remote-only support (F08, F14–F16). Design revisioned intent, add hold and fix mutation ordering before destructive tests (F04, F06). Do not buy hosts just to complete this stage | A and selected B policy verified in disposable fixtures. Unapproved catalog cannot detach bindings. No schema contraction until restore is proven |
| **4.3 — Backup and disaster recovery** | Automate protected exports and isolated restore, verify identity/secret escrow, old IP continuity, stale queue reconciliation, full loss and replacement (F02, F10, F12). Start basic backups before earlier changes | Timed, redacted rehearsal passes, rollback image works with current history, recovery ownership assigned |
| **4.4 — Production readiness** | Complete approved Stars or service-only decision, settlement/backfill/refund, queue priority, startup isolation, monitoring, rate limits, credential rotation, UTC, resource budgets and release evidence (F01, F04–F13, F17–F18). Execute low-risk cleanup when reversible | P0/P1 safety gates met in isolated test. No paid launch on a service-only design. Review cost and support risk |
| **5.0 — Production infrastructure migration** | Choose A or B from measured needs. Stage alongside old hosts without competing writers, keep the old URL, fence, migrate and verify. Upgrade deploy artifacts by digest | Same synthetic saved subscription and credentials, no duplicate grant, real issued URL preserved by design, certificates/alerts and rollback ready |
| **6.0 — Closed beta** | Invite-only, capacity-controlled validation of approved checkout, entitlement latency, device experience, recovery and operations. Use simulated payments until commercial controls are authorized | Actual user-facing and recovery objectives met, discrepancies resolved, support response demonstrated and owner signs off |
| **7.0 — Commercial launch** | Gradual opening with incident owner, support, capacity and explicit pause criteria | No unresolved critical findings, recurring recovery tests and regular reconciliation continue |

### Required versus postponed

- **Required** — approved payment channel and support, outstanding charge recovery, no accidental legacy mode, tested emergency denial/rotation and ordered delivery, valid snapshots only, original-origin continuity, verified remote operations and conditionally remote-only binding, least-privilege deployment, real restore, expiration and certificate rehearsal, alerting, capacity evidence and rollback. The physical removal of tables is not a launch gate.
- **Postpone** — dropping all old columns, switching auth solely for elegance, broad client coverage, hard quotas or device products, usage billing, new server just for the page, message broker, replication, multi-master, orchestration platform and panel replacement. Reopen against measured need.
- **Pause paid intake** if charge reconciliation is failing, new grants cannot be delivered inside the agreed window, holds do not converge, secure backups lapse, publication identity is uncertain or critical credentials may be compromised. Preserve authorized reads and settlement of already-paid orders where safe.

## 16. Open questions and approval record

### Decisions reserved for the owner

1. **Sales policy.** Approve Stars and integer XTR prices for bot sales or a service-only bot pending separate review. Decide who handles refunds, support, disputes and downtime credits. Keep legacy settlement available until reconciled.
2. **URL continuity.** Confirm private inventory of the issued origin, control over its IP, TLS renewal and the cost of retaining it. Choose canonical DNS for future grants. No breaking move is approved by this audit.
3. **Product promises.** Approve time-only access, the proposed progress definition, no hard device/global quota guarantee, expiry behavior, maximum snapshot age and abuse/hold authority.
4. **Infrastructure and cost.** Accept A's loss of one location during a control-host failure or fund B for two surviving locations. Accept the self-supported 3x-ui risk and ongoing patch responsibility or commission a bounded platform comparison.
5. **Compatibility and recovery.** Confirm no separate installation needs the legacy writer. Approve staged retirement, backup destination/retention, recovery access holders and 15-minute business RPO, 2-hour control and 4-hour full recovery objectives.
6. **Execution.** Authorize future implementation and any isolated infrastructure drills separately. Nothing here approves a migration, live fault exercise or commercial release.

### Questions that require later evidence

| Question | Future safe verification and pass condition |
|---|---|
| Does a remote-only master work end to end under this exact build? | Disposable master with no local user inbound and two approved remotes. Verify creation, readback, two remote-only URLs, renewal, detach/reattach, expiry and deletion including restart. No dummy listener |
| What survives master loss? | On isolated replicas distinguish panel process stop, full host loss and management partition. Check existing stream, new login, fresh import and an unrelated session before and after stored expiry and after a node restart. Measure time to enforcement |
| Can a restored master safely regain control? | Rehearse current and deliberately stale protected copies against synthetic newer node state, lost response and pending delete/reset. Verify fencing, same GUIDs and client credentials, no lost renewal, no repeated reset, no extra usage or unintended re-adoption |
| Is node enforcement autonomous enough? | Compare clocks, local quota, combined usage and behavior after the 24-hour freshness window, including simultaneous traffic, enable flags and renewal switches. Test runtime cutoff separately. Do not sell guarantees before evidence |
| Can the issued endpoint be retained? | Check address retention/forwarding rights, certificate renewal and synthetic unchanged URL through old and new routing. If impossible, stop and escalate the requirement |
| Can payments be recovered without user action? | Approved test provider environment, missed settlement, PG failure, duplicate update, overlapping refund and downtime longer than notification retention. Require exact settlement-to-grant reconciliation |
| Can operators run it? | Timed restore from off-site storage by a second operator, tested keyring rotation, service boot without Telegram, scheduled cert replacement, protected release tag/rollback and independent alert delivery |
| What load and UX are supported? | Synthetic population and request bursts, node backlog catch-up and catalog sizing, plus the versioned client acceptance matrix in section 12. Do not repeat previous provider connectivity investigations |

## 17. Source index and interpretation

The [official documentation](https://docs.sanaei.dev/), [multi-node guide](https://docs.sanaei.dev/docs/operations/multi-node) and [client guide](https://docs.sanaei.dev/docs/config/clients) are useful orientation. The links below use the audited tag, including its documentation, to avoid assuming behavior from another release. Client, payment, Telegram, PostgreSQL, SQLite and platform-specific references are linked beside their respective decisions.

| ID | Version-specific upstream evidence | What it establishes |
|---|---|---|
| U1 | [multi-node.mdx 11–54](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/operations/multi-node.mdx#L11-L54) and [multi-node.mdx 88–115](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/operations/multi-node.mdx#L88-L115) | Master-initiated polling, verified transport, selected tags, stable identity, node-local changes and multi-writer conflict behavior |
| U2 | [model.go 1178–1208](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/database/model/model.go#L1178-L1208), [client.go 60–89](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/client.go#L60-L89), [client_crud.go 276–335](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/client_crud.go#L276-L335), [client_crud.go 385–465](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/client_crud.go#L385-L465) | ClientRecord UUID, subId and limits, master routes, nonempty binding, per-node grouping and dispatch without a required local group |
| U3 | [node_heartbeat_job.go 155–182](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/job/node_heartbeat_job.go#L155-L182), [node_traffic_sync_job.go 724–789](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/job/node_traffic_sync_job.go#L724-L789), [node_config_sync.go 55–111](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/job/node_config_sync.go#L55-L111), [client_create_dispatch.go 159–203](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/client_create_dispatch.go#L159-L203) | Heartbeat, adoption and snapshot merge, dirty-node recovery and grouped pushes. Remote apply is separate from master storage |
| U4 | [xray.go 738–757](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/xray.go#L738-L757), [service.go 1077–1095](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/service.go#L1077-L1095), [service.go 2168–2212](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/service.go#L2168-L2212), [host_scope.go 131–167](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/host_scope.go#L131-L167) | Remote records skipped by local runtime, subscription join without local-only restriction, address precedence, fallback and possible variants |
| U5 | [client_crud.go 2816–2836](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/client_crud.go#L2816-L2836), [node_client_delete_queue.go 85–142](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/node_client_delete_queue.go#L85-L142), [node_client_delete_queue.go 222–275](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/node_client_delete_queue.go#L222-L275), [multi-node.mdx 258–341](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/operations/multi-node.mdx#L258-L341) | Delete by identity, persisted generations, binding recovery and quarantine. Ordinary and quarantined probes have different schedules (30 s and 5 min respectively). A clean dirty flag alone cannot rule out quarantined work |
| U6 | [xray_traffic_job.go 224–252](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/job/xray_traffic_job.go#L224-L252), [inbound_traffic.go 112–164](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/inbound_traffic.go#L112-L164), [inbound_disable.go 63–177](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/inbound_disable.go#L63-L177), [inbound_disable.go 204–245](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/inbound_disable.go#L204-L245), [inbound_traffic_global.go 34–109](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/inbound_traffic_global.go#L34-L109) | Local sample processing and renewal before disabling, expiry, fresh combined versus local thresholds, disabled state persisted and runtime removal planned |
| U7 | [client_depletion_settings.go 9–23](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/client_depletion_settings.go#L9-L23), [setting.go 244](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/setting.go#L244), [xray_depletion_restart.go 112–156](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/xray_depletion_restart.go#L112-L156), [xray_depletion_cutoff.go 46–83](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/xray_depletion_cutoff.go#L46-L83), [Xray inbound user manager](https://github.com/XTLS/Xray-core/blob/v26.12.22/proxy/vless/inbound/inbound.go#L263-L281) and [validator](https://github.com/XTLS/Xray-core/blob/v26.12.22/proxy/vless/validator.go#L28-L83) | Validator membership and session cutoff are separate. Depletion inherits the disable switch if unset. Its upstream default is true. The targeted path shown is restricted to a specific Shadowsocks configuration. Test actual VLESS behavior and restart impact |
| U8 | [clients.mdx 17–24](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/config/clients.mdx#L17-L24), [clients.mdx 47–95](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/config/clients.mdx#L47-L95), [controller.go 515–557](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/controller.go#L515-L557), [controller.go 587–621](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/controller.go#L587-L621) | Device header gating and documented limitations, IP/Fail2ban and resets. The Go worker fetching one private feed is not a device proxy |
| U9 | [controller.go 416–444](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/controller.go#L416-L444), [controller.go 466–490](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/controller.go#L466-L490), [controller.go 622–665](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/controller.go#L622-L665), [controller.go 801–829](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/controller.go#L801-L829), [controller.go 958–965](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/controller.go#L958-L965), [settings_cache.go 16–28](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/settings_cache.go#L16-L28), [service.go 146–151](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/service.go#L146-L151) | Raw/JSON/Clash routes, HTML negotiation, page rendering, no-store and ten-second invalidatable settings cache. This cache does not provide durable entitlement-aware outage delivery |
| U10 | [subPageModel.ts 14–89](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/frontend/src/pages/sub/subPageModel.ts#L14-L89) | Native status, progress model, mobile platform choices and generated client import strings. Evidence for the panel's output, not proof of every external client's parser |
| U11 | [api.go 59–102](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/api.go#L59-L102), [api.go 122–171](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/api.go#L122-L171), [api.go 175–225](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/api.go#L175-L225), [multi-node.mdx 164–203](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/operations/multi-node.mdx#L164-L203) | Bearer, session and mTLS handling, restricted routes and scope checks. Ordinary GET by email and attach used by Go are absent from node-sync. Its special delete binding probe is narrower |
| U12 | [README.md 172–174](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/README.md#L172-L174), [keysource.go 13–43](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/crypto/nodetoken/keysource.go#L13-L43), [setting.go 1145–1167](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/setting.go#L1145-L1167), [node_instance.go 92–115](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/node_instance.go#L92-L115) | Node token encryption modes, external keyring and persisted panel GUID versus runtime instance. Preserve these across recovery |
| U13 | [backup-restore.mdx 17–46](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/operations/backup-restore.mdx#L17-L46), [server.go 1954–1977](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/server.go#L1954-L1977), [db.go 4405–4440](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/database/db.go#L4405-L4440), [server.go 2185–2228](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/server.go#L2185-L2228), [upstream recovery issue](https://github.com/MHSanaei/3x-ui/issues/7391) | Panel export/import facilities and limits of distributed restoration. Prefer online consistent snapshots to an uncoordinated live file copy |
| U14 | [inbound.go 155–160](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/inbound.go#L155-L160), [inbound.go 237–259](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/inbound.go#L237-L259), [inbound.go 311–331](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/inbound.go#L311-L331), [inbound.go 453–473](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/inbound.go#L453-L473) | Full, slim and catalog routes differ. The catalog projection lacks full stream/REALITY, expiry and publication details. Do not substitute it untested |

**End state of this audit.** This audit adds only this document. The technical changes, payment policy selection, infrastructure work, roadmap edits and live verification remain subject to review.
