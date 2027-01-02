# Disaster recovery runbook

## First response

1. Record incident UTC, last trustworthy event, affected hosts, known subscription and payment changes and the on-call decision maker. Measure RTO through verified user service. Measure data loss from the most recent **validated** business and infrastructure observations, including missed uploads.
2. Fence the original writer, restored hosts and replacement endpoints before bringing up any replacement. Request approval for interruption. Block public traffic, Telegram, payments, node sync, DNS changes and automatic service starts. Disable scheduled effects including receipts, pruning and credential rotation. Keep evidence of the fence. An unreachable machine can return later.
3. Preserve newer surviving data, including corrupt originals and WAL sidecars together, without modifying it. Preserve newer PostgreSQL and receiver copies, provider statements, deployment logs, administrative actions and quarantines. Never restore an earlier ledger over later payments. Do not retry unknown invoice creation.
4. Obtain escrowed recovery credentials, reviewed recovery code, release pins, host profiles, inventory and certificate renewal access from independent custody. Use a clean, restricted Linux workstation with encrypted scratch, protected swap, Docker and restic. Do not trust programs or service units from a compromised archive. Preload verified images and panel binaries. Close management ingress and egress before opening recovered services.
5. For each host separately, verify its repository ID against the incident record, inspect snapshots and run a full read check. Select explicit full snapshot IDs near the last known good point. A newer healthy database takes precedence over an older recovered copy. Record rejected points and the reason. Where available, compare object versions with an independently protected snapshot inventory.

## Retrieve and compare

Use the [operator setup](backup-and-recovery.md) on the recovery workstation, never a live VPS. Use each host's protected profile under `/etc/vpn-dr` in turn and its corresponding transport environment. Use the same recovery directory across both retrievals. Keep it outside Git. Supply fresh target names that must not exist.

```bash
set -euo pipefail
umask 077
tools=/usr/local/lib/vpn-dr/dr
work=$(mktemp -d /secure-recovery/incident.XXXXXXXX)
repo=(restic --no-cache --repository-file /etc/vpn-dr/repository --password-file /etc/vpn-dr/password)
"${repo[@]}" cat config
"${repo[@]}" snapshots
python3 -EsB "$tools/backup.py" check
# With the master profile and verified full MASTER_ID
python3 -EsB "$tools/backup.py" recover --snapshot "$MASTER_ID" --target "$work/master"
# After switching to the receiver profile and verifying its repository and RECEIVER_ID
python3 -EsB "$tools/backup.py" recover --snapshot "$RECEIVER_ID" --target "$work/receiver"
```

An interrupted or failed recovery directory is untrusted. Quarantine it and use a new empty destination. Never activate files based solely on their presence. Each `bundle` contains an encrypted-at-rest repository's **decrypted** recovery files. Confine these to the incident workspace, restrict access to the recovery team, then destroy the encrypted workspace key per policy. Never publish SQL, raw diagnostic output, URLs, credentials or manifest details.

Prepare mode 0600 `policy.json` from independently approved inventory. Substitute the actual PostgreSQL image digest, registered management address, node ID and native master IDs. The two-host assessment expects the existing combined topology.

```json
{
  "master": "frankfurt", "receiver": "amsterdam",
  "pg_image": "postgres@sha256:<approved digest>",
  "node": {"id": 1, "address": "ams.example", "port": 2053},
  "targets": {
    "1": {"node": null, "host": "fra.example", "port": 443},
    "2": {"node": 1, "host": "ams.example", "port": 443}
  }
}
```

Use mode 0600 `confirmed.json` containing verified provider, account and invoice string triples as a JSON array of arrays. Build it on a separate authorized system from authenticated external statements covering the restore gap plus overlap. Compare account, amount, asset, owner, payload, term, UTC settlement and refunds separately. An empty list requires evidence of no settlements. Omitting the file raises a conflict. The tool cannot prove statement completeness or validate historical attribution.

```bash
python3 -EsB "$tools/assess.py" "$work/master/bundle" "$work/receiver/bundle" \
    "$work/policy.json" --confirmed "$work/confirmed.json"
```

This restores PostgreSQL to a newly created Docker instance with no external network, no published ports and temporary storage. The bootstrap connection exists only inside this sandbox. Restore uses the original unprivileged role, transactionally. Both panels open as immutable SQLite files without running Xray, the master or Go. Exit 1 means verification failed, 2 means conflicts or excessive capture span, 0 means the implemented comparisons passed. **No exit status authorizes cutover.** The sandbox is discarded. Review older points, missing provider evidence and manual actions regardless of the result.

## Resolve discrepancies before starting any writer

| Observation | Required response |
| --- | --- |
| Missing payment or application | Compare surviving journal, intakes, provider export and immutable evidence. Preserve unmatched entries for owner review. Only verified attributable settlements with a trusted order can enter the normal transactional confirmed-payment path after authorization. Never manufacture an order or extend a deadline manually. |
| Already applied, duplicate or disputed | Match provider/account/invoice to original order and application. Preserve uniqueness and evidence. Do not redeliver ambiguous receipts, reapply payments, clear cursors or infer historical accounts. Keep the 39 unmatched testnet settlements and single attribution review unresolved. |
| Missing or newer hold, revocation or URL rotation | Treat a restored active flag as unsafe until the post-snapshot action history is checked. Keep public routes and affected tunnels fenced. Preserve original actors and timestamps. Escalate gaps, including absent evidence after a complete loss. |
| Revision, lease, paid deadline or snapshot differs | Compare desired and delivered revisions, paid term, UTC deadline, catalog, last validation and delivered deadline. Wait for old leases only after fencing. Preserve pending work. Do not reset jobs, reuse stale snapshots or mark delivery complete by hand. |
| Missing client, extra binding, key mismatch, offline replica | Compare PostgreSQL UUID and delivery email/native ID with both copies. Inspect native node registration, link mappings, REALITY key material, endpoints, pending operations and affected receiver state. Keep sync blocked. Never automatically delete, recreate, adopt or re-register clients. Escalate `receiver_identity_mismatch`. The previous synthetic exception does not authorize receiver writes. |

Keep a protected incident journal with each conflict, evidence source, decision, actor, time, before/after hashes and approval. The automated comparison is conservative and may flag legitimate in-flight work. Review pending receipts, historical unmatched payments, server keys, subscription URLs, deployment policy and hashes against independent records. The public token, tunnel UUID, delivery email and native ID are distinct. Never reconstruct native IDs from the historical PostgreSQL sub_id field.

## Recovery paths

### A. PostgreSQL loss

Run the sandbox assessment first. On a replacement **empty isolated** PostgreSQL 16 instance from the verified digest, provision the original owner separately from bootstrap using the [database procedure](deployment.md). Grant USAGE and CREATE on public and verify non-superuser login. Use a protected socket or password file. Restore only after independently verifying the destination is new, fenced and empty. Use `pg_restore --exit-on-error --single-transaction --no-owner --no-acl -U "$APP_DB_USER" -d "$NEW_DB" < "$work/master/bundle/postgres.dump"`. Never pass a live host or use clean, reset or downgrade. Check owner, migration filenames and checksums, triggers, unique constraints, sequence values and all row proofs. Use the same proof SQL as [the sandbox](../deploy/dr/state.py) with unaligned tuples-only output. Restore no unrelated globals. Do not grant the bot bootstrap rights.

### B. Master panel loss

Retain the latest healthy PostgreSQL state. Disable startup and network access. Verify panel archive SHA-256 against the [pinned installer](../deploy/bootstrap-node.sh), install the same 3.13.5 binaries and compare Xray hashes. On a **fresh** volume with no DB or stale sidecars install the checked `panel.db` as `/etc/x-ui/x-ui.db` with original owner and tight permissions. Review all configuration and TLS references from the host archive before copying individual files. No whole-root extraction. On an expendable offline copy check panel startup, clients, membership, remote credentials, native feed prefix, registration and pending operations. Never start a restored master against current receivers before settling conflicts. Never install an old master over a healthy replica.

### C. Receiver loss

Use the receiver's own SQLite, enrollment metadata, TLS files and symlink targets, ACME and renewal configuration. Reinstall the pinned panel/Xray and lego binaries. Do not run first-time onboarding. Rebuild the reviewed firewall before enabling any listener. Compare receiver UUIDs, deadlines, native IDs, short IDs, private/public REALITY key pairs and the master's remote inbound, registration and source-specific access policy. Validate generated runtime configuration on a fenced copy. No public SSH or panel exposure for the drill.

At the same endpoint, reuse valid identities and TLS material subject to compromise review. At a different address, require approval for new certificate identity, source allowlists, existing master node address, advertised destination and Go publication policy together. Preserve client identity. Verify one synthetic binding and receiver readback before releasing synchronization. Cached profiles can require refresh.

### D. Complete control host loss

Recover A and B together. Preserve surviving receiver evidence. Reconstruct the approved checkout and digest, Compose project, key versions, protected environment, nginx, certificates, UFW and boot units on a clean host. Inspect host tar members privately for absolute paths, links, ownership, unexpected executables and secret placement. Never execute recovered cron or systemd content without review. Maintain console access through firewall reconstruction. Keep PostgreSQL unpublished, Go loopback-only and management paths private. Validate Compose silently, `nginx -t` and [network isolation](control-plane-isolation.md). Verify escrowed key decryption and route identity before traffic.

The bot begins polling, payments and reconciliation on startup. A second writer can mutate restored records immediately. Keep the real bot stopped until conflict resolution, prior-host fencing and owner approval. For drills use only [synthetic startup](../deploy/dr/drill.py) with a disposable DB, no routed network, synthetic token and disabled payments. Restore a single writer in a supervised window. Check all three 204 probes, both 200 no-store routes, exact two destinations, UUID and native identity, reconciliation lag, snapshot time, payment history, receipt state and receiver queues. Treat discrepancies as a stop condition and preserve evidence.

### E. Deployment failure

Follow [release rollback](staging-release.md). If schema 9, key format and all migration hashes match, pin the previous verified image and matching configuration. Stop the faulty writer first and retain the newest business state. On incompatible schema or changed keys, prefer a forward fix and an isolated compatibility rehearsal. Do not rewind the ledger or launch an independent-panel writer.

## Public endpoint continuity

The current URL uses a literal IP and port. Recover that exact URL only if the original address can be retained or routed to the replacement, with trusted TLS for the IP and the same token/path. Reissue expired or compromised certificates. Losing the IP permanently breaks that saved address even with intact tokens. DNS cannot redirect a literal IP. Do not assume Happ will follow redirects or that an exported profile updates itself. If the origin is lost, plan authenticated redelivery and a one-time import, keeping the tunnel UUID where safe.

For a future approved domain transition, establish HTTPS first, serve both origins while the old IP is controlled, test actual client refresh and manual import, monitor adoption without token logs, plan conservative TTLs, verify DNS and certificates on both sides and retain rollback until migration is confirmed. No address or domain change is part of this stage.
