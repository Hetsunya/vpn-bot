# Backup design and operation

Stage 4.4 qualifies the Linux tooling with disposable data. Neither live host has a backup timer or independent restic destination yet. Use the [incident runbook](disaster-recovery-runbook.md) for recovery and the [drill record](stage-4.4.md) for measurements.

## Recovery sets

Run the same [collector](../deploy/dr/backup.py) separately on each host. Use independent credentials, passwords and dedicated repositories per host. A receiver must never be able to read or erase the master repository. Keep both repositories off both VPN servers, preferably outside the hosting account. A replica on the other node alone leaves correlated loss and compromise risks.

| Authority | Mandatory recovery material | Rebuild or review |
| --- | --- | --- |
| Frankfurt PostgreSQL 16 | Full custom dump, schema history, users, servers and encrypted controller, subscriptions, public tokens, deadlines, periods, suspensions, actions, job identities, revisions, leases and snapshots, payments, applications, receipts, cursors, reviews and evidence | Reprovision the separate bootstrap login and application owner. Review grants, external settlement history and in-flight work before activation. |
| Master 3x-ui 3.13.5 | Online copy of `/etc/x-ui/x-ui.db` with users, credentials, sessions/settings where stored, clients, native sub IDs, inbounds, bindings, node API material, link mappings and pending work | Go remains authoritative for paid time and holds. The master controls infrastructure. Revalidate native state separately. |
| Receiver 3x-ui | Independent online SQLite copy and `/etc/vpn-node` with enrollment, admin, TLS, ACME and renewal data | Reinstall checksum-pinned binaries including lego. The master cannot safely reconstruct missing receiver secrets by inference. |
| Both hosts | TCP REALITY keys, target, short IDs and endpoint settings in SQLite, generated Xray configuration, installed binary fingerprints, systemd units/timers, UFW files/defaults, SSH policy and OS metadata | Regenerate runtime Xray from validated panel data. Reinstall binaries from trusted releases. Review host-specific paths, bridge addresses, SSH access and cloud ACLs. |
| Frankfurt ingress and app | `/opt/vpn-bot/.env` including matching panel key versions, payment and Telegram credentials, both Compose files, migrations, deployment tools, nginx tree, `/root/cert/ip`, ACME account and renewal cron | Restore checkout and pull the bot by recorded digest. Audit renewal jobs and certificate identity before enabling. |
| Independent operator custody | Provider console and DNS access, new-host SSH keys, GHCR access, reviewed release digests and recovery code, backup locations, repo IDs, passwords, transport credentials and external payment evidence | Keep an offline copy and a separately administered encrypted vault. Verify access from a clean workstation. Do not rely on a key stored only inside the backup it decrypts. |

[Exact paths](../deploy/dr/state.py) follow the current two hosts. Account for new mounts, alternate TLS locations and links before changing layouts. The archive preserves symlinks. Check their targets and include any new external dependencies explicitly. System logs, metric files, Docker layers, OS accounts, SSH host keys, provider resources, prior local backup directories and restic credentials are outside the set. Protect configuration files that can contain old keys. Never place backend passwords in a unit or script. Keep the approved policy, version inventory and historical key mappings in escrow. Follow [credential rotation](credential-rotation.md).

## Consistency and capacity

At baseline PostgreSQL occupied about 9 MB. A [logical dump using an exported snapshot](https://www.postgresql.org/docs/16/app-pgdump.html) is simple to restore and verify at this size. The existing app login owns all twelve tables, uses the database container's local socket and requires no new grants. The proof covers every row at the same snapshot with UTC normalized JSON and ordered SHA-256 digests, the nine migration checksums, owner and major version. pg_restore decodes the archive before upload. Roles, cluster settings and custom ACLs are outside this single-owner model. Re-evaluate the strategy before changing it.

Each panel uses the [SQLite online backup API](https://www.sqlite.org/backup.html), converts the destination to a standalone file and checks integrity. Never copy a live main file alone. PostgreSQL, both panels and file trees advance independently. Avoid concurrent deployment, credential rotation and certificate replacement during capture. Record the UTC interval and inspect skew, even when both sets pass checks. No distributed transaction or automatic entitlement repair is implied.

Restic encrypts data and metadata before upload. The encrypted manifest contains host and role, UTC epoch capture boundaries, bundle ID, key and panel versions, image pins and revision on the master, table counts, file inventory and checksums. Every successful upload is restored to another private directory and verified against the original manifest. A failed or partial upload, missing payload, bad proof, stale point or changed repository is an incident. The newest point must pass. Never silently skip to an older one.

The default interval is ten minutes. To meet a 15-minute objective, capture to independently durable verification **plus** scheduling delay must stay below five minutes with no missed interval. Monitor age from the oldest capture start across both hosts. Test upload delays, retries, repository growth, RAM, swap and time synchronization. Full logical dumps, sorted proofs and full readback suit this small installation. Budget at least two uncompressed working sets plus temporary restic space, PostgreSQL dump buffers and headroom. Exclude regenerable lego binaries. Use encrypted scratch or unswappable tmpfs and disable or encrypt swap before real use. Measure actual storage deltas for 144 daily points per host. If time or memory approaches the budget, evaluate PostgreSQL physical base backups and continuous WAL archiving for PITR. That requires an uninterrupted WAL chain, additional privileges, more storage and major-version-specific restore tests. It cannot rewind the panels atomically.

## Provisioning after approval

No commands here have been applied to staging. Obtain approval for each destination, spending, persistent service installation, sensitive transfer and retention. Use Python 3.11+ on Linux, Docker with Compose on the master and a reviewed restic release compatible with 0.16.4. Use root-controlled scripts since Docker access is privileged. Do not install a writable checkout into a trusted service path.

1. Choose [S3-compatible HTTPS or SFTP](https://restic.readthedocs.io/en/stable/030_preparing_a_new_repo.html). S3 allows separate administration and versioning. Restrict each account to one prefix and keep deletion of protected versions outside the writer account. Test object retention and lock operations together. SFTP needs strict pinned host keys, batch authentication and receiver-side protected snapshots. A password alone cannot stop a compromised writer from deleting accessible objects. Verify a separate recovery principal can read a protected version. Never expose a public bucket.
2. As root create `/etc/vpn-dr` mode 0700. Use a protected editor and umask 077 for regular mode 0600 files `repository` (one locator, e.g. `s3:https://storage.example/bucket/master` or `sftp:backup-host:/vault/master`), `password` (unique high-entropy restic password), `host.json` and optional `backend.env` (systemd AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY and optional AWS_SESSION_TOKEN / AWS_DEFAULT_REGION). No credentials in URLs. Use root SSH config for SFTP. Keep the host backup keys outside captured directories. Never source untrusted files in a shell.
3. Only for approved **new empty** storage, initialize once with `restic --repository-file /etc/vpn-dr/repository --password-file /etc/vpn-dr/password init` using the protected backend environment. Read the full id via `cat config` with the same options. Record and independently verify it. The automation never initializes or unlocks a repository. Test retrieval using escrowed credentials before depending on it.
4. Configure one protected profile per host. Substitute verified values from the release ledger and Docker RepoDigests. Never use a tag. Use `kind` equal to `receiver` on Amsterdam with a different host, repository ID and key version. Omit project, image, revision and pg_image on receivers.

```json
{
  "host": "frankfurt", "kind": "master", "repository_id": "<64 lowercase hex>",
  "panel_version": "3.13.5", "key_version": "escrow-generation-01",
  "project": "vpn-staging", "revision": "<40 lowercase hex>",
  "image": "ghcr.io/hetsunya/vpn-bot@sha256:<approved digest>",
  "pg_image": "postgres@sha256:<running database image digest>",
  "max_age": 900, "hours": 48, "daily": 14, "weekly": 8, "monthly": 6,
  "allow_forget": false
}
```

5. From a reviewed copy, install the following after approval. Verify no preexisting units or files would be overwritten. Protect the script path from unprivileged edits. The host runner checks the actual release checkout and running services independently of the recovery tooling.

```bash
set -euo pipefail
umask 077
install -d -m 0700 /usr/local/lib/vpn-dr/dr
install -m 0600 deploy/release_check.py /usr/local/lib/vpn-dr/
install -m 0600 deploy/dr/{backup,state,assess}.py /usr/local/lib/vpn-dr/dr/
install -m 0644 deploy/dr/vpn-dr@.service deploy/dr/vpn-dr-*.timer /etc/systemd/system/
systemctl daemon-reload
systemctl start vpn-dr@backup.service
systemctl start vpn-dr@fresh.service
journalctl -u vpn-dr@backup.service -u vpn-dr@fresh.service --since today
```

6. Confirm the verified size and age, recover a point independently and verify the two authorities. Only then enable `vpn-dr-backup.timer`, `vpn-dr-fresh.timer` and `vpn-dr-check.timer` with `systemctl enable --now`. Review `systemctl list-timers 'vpn-dr*'`, unit failures and journal events from an independent monitoring location. Alert on any failed verification or missing success, warn at 12 minutes and page at 15. Host-local logging cannot report a lost host. Resolve old locks by investigating the holder, never by automatic unlock.

The service uses a private runtime directory and one nonblocking lock. It retries failed uploads twice with 2 and 4 second delays. A partial source read fails immediately. Logs expose event class, timing, age and size only. Exit 75 means overlap, 1 means failure. An external 5-minute systemd deadline limits a stuck operation. Clean up after forced termination and check for abandoned repositories or locks. Change UTC schedules via timer drop-ins that clear `OnCalendar=` before replacing it. Offset the hosts slightly and verify the measured span.

## Retention and deletion controls

The [retention policy](https://restic.readthedocs.io/en/stable/060_forget.html) keeps every point for 48 hours plus 14 daily, 8 weekly and 6 monthly representatives by default. Consider 72 hours, 30 days, 12 weeks and 12 months after production privacy, cost and legal review. Calendar buckets overlap. The oldest available point can also be retained. Use `vpn-dr@plan.service` to see removal counts. Review exact IDs in a protected restic dry run with the same host, tag and policy. Mixed repositories, stale points and unsafe values fail closed.

Enable `vpn-dr-retain.timer` only under a separate deletion approval and after a protected restore. Set `allow_forget` true only for the authorized maintenance operator. The daily task previews, runs a [full repository check](https://restic.readthedocs.io/en/stable/045_working_with_repos.html), checks for changes and applies scoped forget. Prefer doing this on a separate maintenance host with the same profile and no concurrent writers during that window. No automatic prune. Forget removes snapshot references. Space reclamation requires a separately approved, exclusive restic prune window, protected independent copy, prior check, dry run and post-check. Do not let maintenance or weekly full checks crowd out fresh backups. Move long checks to a recovery host before the window is exceeded.

If a timer fails, keep the last verified repository and original services. Disable only the affected timer if necessary, investigate locally, fix the configuration and run a verified catch-up. Never delete the only recovery copy, reuse a lost password or reinitialize a repository during an incident.
