# Stage 4.1.1 staging validation

See [Stage 4.1.2](#stage-412-panel-session-recovery) for the current image and session evidence.

## Baseline and recovery checkpoint

31 December 2026 UTC. PR #7 merged at `1bf9081f536e4234166fa98a214cb6fe129295f3`. [Merged CI and publication](https://github.com/Hetsunya/vpn-bot/actions/runs/53014510057) passed. Verified the OCI revision label of `ghcr.io/hetsunya/vpn-bot@sha256:bb12a60f02e3829f234c9ca423e53afbdd225fbd34b4a929388cf48e5bb74ec7`. Previous local image `vpn-staging-bot:534ca68`, Docker image ID `sha256:a22cd52ce2174b0dcf025c03ef51497efda3751cdd43041c592a61c4bcbfdcf8`. PostgreSQL 16 at v7, one current paid grant through 29 January 2027 UTC, one applied payment and application, one encrypted controller selecting local ID 1. Master ID 2 maps to Amsterdam ID 1. Both panels active, node online, TLS verification enabled, no pending native deletes.

Before cutover the sole delivery job was retrying a configuration error. The original public HTTPS route returned **200 with an empty body**. The protected comparison therefore uses the exact original origin, token, stored URL, panel email, UUID, private ID, bindings, payment and deadline records plus both stored configuration fingerprints checked against the working native feed. No client refresh required during this discrepancy.

Root-only backups on each host under `/root/vpn-stage411`. SQLite online backup and integrity checks passed on both hosts. Configuration archives include panel and Xray configuration and associated key material. Frankfurt additionally holds the application environment, Compose files, previous image archive and PostgreSQL custom dump. SHA-256 manifests verified. Dump catalog and full archive decoding passed. These local recovery copies do not provide off-site disaster recovery.

## Rehearsal and configuration checkpoint

Restored the initial dump without privileges or ownership into a disposable PostgreSQL 16 container using the same database image, tmpfs and no external network. Ran the digest-pinned release in migration-only mode inside that network namespace using dummy credentials. Migration 9 reached, original history 1–7 unchanged. Compared original order columns, applications, grant fields including UTC timestamps and public tokens, encrypted controller, job identity, status and stored feed. Matched. One retry due with no lease. No open historical orders. No account backfill.

Prepared combined mode, master IDs 1 and 2 at the existing advertised IPv4 addresses on 443. Verified Crypto Pay testnet app ID using authenticated read-only getMe. Candidate Compose validation passed with only MASTER_TOPOLOGY, MASTER_TARGETS and CRYPTO_APP_ID added to the application environment. No key or public origin change. Private listener source rules retained.

## Live cutover checkpoint

Read-only Go preflight using the merged validator, stored key and real HTTPS catalog passed before stopping the writer. Stopped the sole bot container. No other client database sessions. Final dump decoded and checksummed, same historical data as rehearsal. Applied v8 and v9 via release migration-only command, repeated the comparison before restarting, then recreated only the bot. Both containers healthy. Liveness, DB readiness and worker freshness returned 204. No panel restart or firewall change.

First delivery cleared the existing retry. Exact paid identity and pre-upgrade configuration checks passed on the original HTTPS URL with 200, no-store and two links. Matched master and node UUID, expiry, enablement and zero quota. Verified 2 of 2 in the real subscription renderer using read-only service access without sending a Telegram message. The first testnet sweep created one cursor and quarantined 39 unmatched settlements and one unbound historical account. Existing application count stayed one. No evidence of a new grant.

## Synthetic and restart checkpoint

A temporary Go test harness compiled from the merge with a test-only overlay ran in a one-shot container with Telegram and payment tokens disabled. It used the real subscription draft service and a reserved negative synthetic user, isolated by ID and marker. No payment or notification was generated. A controlled transaction extended the test deadline and later set it just in the past. The deployed Go worker drove all panel writes. CLI owner actions used only this fixture.

Provisioned one synthetic client with two bindings. Restarted only the application while renewal revision 2 was pending over delivered revision 1. Both databases converged on the extended deadline and UUID. Repeated reconciliation by moving only job due times forward. The paid job also passed two further validations without changing business state. Suspension returned 404 immediately while revoking. The master confirmed removal before the native queue finished. Amsterdam dropped the binding and subsequently removed the client. A forced absence check did not recreate it. Restoration retained the paid deadline and UUID. URL rotation invalidated only the old token. Credential replacement invalidated the previous token and replaced both tunnel and private feed identities. The master and remote client sets matched after convergence. Expired downloads returned 404 before and after the expiry sweep. A harness assertion for a held grant was initially used on the expired fixture. The corrected expiry-specific checks passed. No hold was applied to the expired grant.

## Extended observation · 1 January 2027 UTC

The staging baseline ran overnight. A paid delivery had 36 consecutive configuration failures and the public endpoint correctly refused a stale snapshot with 503. All three probes still returned 204. A fresh, read-only authenticated panel check succeeded. The failure pattern is consistent with session expiration. The precise upstream status on that attempt was not logged. The [3.13.5 API middleware](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/api.go#L91-L104) masks unauthenticated non-XHR calls with 404. The client refreshed on 401/403 only. The regression fix requests an explicit 401 on panel API routes. TestExpiredNativeSessionReauthenticates covers recovery and a genuine 404. Targeted panel race and lint checks passed.

To recover the failed delivery, restarted only the Go container to discard cached session state and brought its existing retry forward. No subscription row, token, UUID, tariff or deadline was edited. Public 200, no-store, full identity comparison and the two-location renderer passed again. **The code fix is in the validation PR, not the deployed image.** A verified follow-up release and an observation period past session expiry are required. No durable availability guarantee follows from the immediate recovery.

After credential replacement and expiry, the native master removed the client and Amsterdam removed its inbound binding. Amsterdam retained an unbound row and the master quarantined the ticket as `receiver_identity_mismatch`. The v3.13.5 [recovery procedure](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/docs/content/docs/en/operations/multi-node.mdx#L276-L310) protects other client incarnations. Compared the orphan's email, final UUID, private identifier and expiry against the protected synthetic record. Excluded the original paid client and verified no bindings. With explicit one-time owner authorization, took an additional consistent receiver backup and removed only that exact record through Amsterdam's authenticated HTTPS panel API. No queue edits or re-enrollment. Never automate this exception based on email alone.

## Settlement review

The worker resumed after restart. Observed the durable testnet cursor updating, with 39 unmatched settlements and one unbound historical account review. Separate testnet history from local proof of purchase. Leave all 40 unresolved pending independent reconciliation of account, invoice, buyer, amount, asset, term, payload and prior application. The original payment remains applied exactly once. No new payment was created. Mocked settlement and transient delivery checks ran against isolated PostgreSQL. Provider failure and invoice creation were not induced on staging.

## Qualification register

| Finding | Status | Stage 4.1.1 evidence and limits |
| --- | --- | --- |
| F01 | Accepted risk | Crypto Pay testnet retained. Telegram digital payment policy remains a commercial blocker. No Stars. Platega unscheduled. |
| F02 | Deferred | Same literal IP, port and URL. No move or continuity rehearsal. |
| F03 | Partially resolved | Native-only combined startup and full catalog verified. Old binary has no safe downgrade path after new writes. |
| F04 | Partially resolved | Immediate HTTP denial, remote removal, restore and both rotations exercised. Expiration after replacement required an operator exception for an unbound replica. |
| F05 | Partially resolved | Verified testnet account, recurring cursor, 40 held reviews, one original application. Mocked retry and idempotency passed. Historical attribution and end-to-end sandbox creation remain open. |
| F06 | Resolved | Pending renewal survived restart. Repeated master deliveries preserved identities. Native replica deletion is separately tracked under F04. |
| F07 | Partially resolved | Original route served two correct links. Synthetic 404 and no-store passed. A real stale snapshot returned 503. Recheck client refresh across session expiry after the fix ships. |
| F08 | Partially resolved | Both labeled destinations, UUID, ports and independent REALITY values validated. Expansion and malformed catalog cases remain fixture evidence. |
| F09 | Partially resolved | Expiry, revocation and scheduled work observed. Healthy worker probes coexisted with a failing job. Load, age alerts and native mismatch monitoring remain. |
| F10 | Deferred | Local protected copies and isolated PostgreSQL rehearsal only. No off-site recovery or master-loss drill. |
| F11 | Partially resolved | One writer, successful application restart and resumed delivery and settlement. No host reboot or prolonged Telegram outage. |
| F12 | Partially resolved | Management source restrictions retained, verified HTTPS and protected configuration. Sampled bot logs found no tested secrets. Proxy and database logging, rotation and edge qualification remain. |
| F13 | Resolved | Unlimited policy, zero quotas and matching deadlines across both hosts. No device promise. |
| F14 | Partially resolved | Combined topology qualified. Remote-only remains fixture-only. |
| F15 | Partially resolved | Real v7 restore and v9 upgrade preserved identities, history and existing delivery. No historical schema removal or old-image rollback test. |
| F16 | Resolved | Existing native controller used throughout. No independent application provisioning or Telegram registration. |
| F17 | Partially resolved | Original exact UTC deadline and unknown historical start preserved. Synthetic renewal propagated. Historical timestamp provenance beyond this installation remains open. |
| F18 | Partially resolved | Bounded polling and shared catalog retained. No capacity or long-term retention qualification. |
| F19 | Not applicable | Existing two hosts and native 3x-ui retained. No extra services or HA. |

## Recovery limits

Preserve the final pre-upgrade dump, original environment and image with matching keys and native backups. Stop writers and capture current state before recovery. Use a reviewed v9-compatible native build or fix forward. A v7 binary can reject the migration ledger and cannot enforce holds. Do not remove history, switch to independent mode or restore a stale ledger over subsequent payments. Coordinated restore requires reconciliation of all intervening business and panel changes. Still require tested encrypted off-site recovery, endpoint continuity, security and load qualification before launch.

## Final checkpoint · PARTIAL

On 1 January 2027 at 09:24 UTC, the scheduled master probe had cleared the pending deletion without a queue edit. Each host held exactly one client with the matching paid UUID, deadline, enablement and zero quota. Two master bindings and one receiver binding. No pending deletes. Archived the four synthetic operator events outside Git and transactionally removed only the expired fixture's actions, revoked job, grant and marked user after checking for zero financial references. Removed the temporary harness and disposable environment copies.

Final read-only verification matched the protected baseline. Original HTTPS URL returned 200 with no-store and two valid VLESS links, expected location labels, distinct REALITY parameters and no native ID. The existing Happ subscription can be refreshed without reimport or repurchase. No device-side refresh was required or observed. One active unsuspended paid subscription, one payment and one application. Schema version 9, healthy bot and database, three 204 probes, one provisioned delivery at revision 1/1 with zero consecutive failures, no pending work or lease. Native node online, Xray running and settlement cursor advancing. No panel or host restart. No real payment.

The applied staging upgrade is operational. Classification remains partial because session recovery requires a follow-up deployment and observation, one synthetic deletion required manual intervention, and testnet accounting exceptions remain open. No commercial launch approval. Stage 4.2 remains queued.

## Stage 4.1.2 panel session recovery

**PARTIAL · 1 January 2027 UTC.** Live adapter recovery passed. Natural expiration inside the deployed poller process has not been observed. This update supersedes the earlier image and undeployed-fix notes.

- PR #8 merged as `a883e7ff7d906cfd5bfcdafe6486f67c76d0899b` including `92a5245`. [CI and publication](https://github.com/Hetsunya/vpn-bot/actions/runs/53119451678) succeeded. Pulled `ghcr.io/hetsunya/vpn-bot@sha256:8015634e67b8558d06e4472b9dae451fbbb887e4cf2005c401f9ce6c3e2f9b06` and checked the OCI revision.
- Kept the previous v9-compatible digest from the baseline locally. Protected configuration, rollback image reference and consistent custom-format PostgreSQL dump under `/root/vpn-stage412` on Frankfurt. Verified the dump catalog, archive decoding and checksums. Roll back only the bot using the saved configuration and previous digest with the current database, fencing the current poller first. The previous image retains the session defect. Never rewind payment data to roll back this image.
- Changed only the image selection. Stopped the sole writer before starting its replacement at 09:35:14 UTC. No panel or Xray restarts. One bot container and one database container. Schema still 9. Liveness, readiness and worker freshness each returned 204. Advanced only the next validation time of the provisioned job. Successful validation at 09:35:25 UTC, attempt 79, revision 1/1, zero consecutive failures, no pending delivery or deletion.
- Protected comparison matched the original URL, token, UUID, panel email, private identity, deadline, payments and application. Public 200, no-store, two validated links for Frankfurt and Amsterdam. One client per panel, matching UUID, deadline, enabled status and quota. No duplicate bindings.

### Controlled live check

The [3.13.5 session store](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/web.go#L250-L264) uses client cookies. No targeted revocation control for the running bot was identified. A disposable Go test overlay compiled from the merge used the same panel client against Frankfurt over verified HTTPS, with no Telegram, payment or delivery workers. It discarded only its own cookie jar while retaining its cached CSRF token. The transport observed actual responses without substituting status codes. Only the deliberately missing GET used a different API route.

| Request | HTTP | Cumulative logins |
| --- | --- | --- |
| Initial catalog | 200 | 1 |
| Catalog after cookie loss | 401 | 1 |
| Automatic retry in the same call | 200 | 2 |
| Genuine missing route | 404 | 2 |
| Subsequent catalog | 200 | 2 |

The three successful catalogs were identical. No process restart during the test. The bot container retained its start timestamp and zero restarts. This is live evidence for the adapter, distinct from observing the running worker cross the six-hour boundary. No unrelated session was invalidated.

### Bounded worker observation and diagnostics

No session lifetime override was present. The [default](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/setting.go#L85) is 360 minutes. For this uninterrupted run, inspect shortly after 15:35 UTC and again by 16:45 UTC on 1 January. If interrupted, use a fresh baseline and observe through hour seven plus ten minutes. Do not restart or modify the job for this check.

```sql
SELECT id, status, last_sync_error, consecutive_failures, sync_attempts,
       now() - validated_at AS snapshot_age, validated_at, next_sync_at,
       pending_since, lease_until, desired_revision, delivered_revision
FROM node_clients;
```

Keep job identifiers private. Check unchanged container start time and restart count, advancing validation and attempts through expiry, zero sustained failures, current revisions and original two-link HTTP 200. Correlate with sanitized panel authentication events where available. Healthy probes alone do not prove session renewal. If authentication evidence is missing, record uninterrupted delivery separately from a confirmed 401 and retry. Investigate on the first repeated configuration failure or missing scheduled refresh before the three-hour snapshot cutoff. Existing database diagnostics and categorized worker logs suffice for this stage.

F07 and F11 gain live adapter evidence. Retain the prior qualification limits. Native deletion mismatch, 39 unmatched settlements and one account review, recovery, production monitoring, endpoint continuity, physical isolation and Telegram policy remain deferred or open. No financial review was changed.
