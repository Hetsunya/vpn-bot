# Amsterdam staging record

## Stage 3.1 · 30 December 2026 UTC

Amsterdam is a dedicated Ubuntu 24.04.4 amd64 node with one vCPU, 961 MiB RAM and a 58 GiB root filesystem. The initial listeners were SSH and local DNS. IPv4 is the advertised address. No additional IPv6 configuration was needed. The bot, payments and PostgreSQL remain on [Frankfurt](frankfurt-staging.md).

- Used the [bootstrap procedure](../deploy/README.md) from `/root/vpn-stage31` with `--name amsterdam-01 --location Netherlands`, explicit public and controller IPv4, `--xray-port 443 --swap-size 1G`, first with `--dry-run` and then `--accept-tos`. Installed 3x-ui 3.13.5, Xray 26.12.22 and lego 5.10.3. Independent REALITY material, credentials and the single inbound survived repeat runs.
- SSH 22, ACME HTTP-01 80 and VLESS TCP REALITY 443 are public. UFW allows management HTTPS 2053 from the controller IPv4 only. External denial and authenticated controller access both passed. The provider had masked the UFW unit. The corrected automation enabled persistent firewall enforcement before reboot. SSH, the firewall, x-ui, the renewal timer and the 1 GiB swap file survived reboot.
- Let's Encrypt issued an IP certificate valid until 6 January 2027 12:32 UTC. The hourly renewal timer and a manual due check passed. Confirm a new certificate and served chain after scheduled replacement. Run `bash /root/vpn-stage31/deploy/healthcheck.sh` after maintenance.
- Under light testing, roughly 360–370 MiB of RAM was used with about 596 MiB available, no swap in use and a measured x-ui service peak around 167 MiB. This was a short functional test.

### Native proof

The controller backup under `/root/vpn-stage31/backup` includes a consistent SQLite copy and the corresponding configuration. At this point the Go worker was explicitly limited to local inbound 1. Repeating native registration with verified HTTPS and a scoped `node-sync` token produced one online node. Master inbound 2 represents Amsterdam inbound 1. IDs are local to each panel.

An isolated master client retained one UUID across two bindings. The private master HTTPS feed returned two VLESS entries with distinct addresses, public keys, short IDs and the expected SNI and ports. Repeated expiry updates produced no duplicates. During reboot the probe went offline. An expiry change accepted during the outage propagated automatically on recovery. Detaching and reattaching the remote binding changed the feed from two links to one and back. Deletion revoked the test feed (404) and tunnel access. A pending remote deletion cleared asynchronously. Amsterdam returned to zero clients. Temporary enrollment copies and test identity files were removed. The paid grant and original Frankfurt-only feed matched the pre-test snapshot at this point.

An Xray client in Frankfurt carried HTTP and HTTPS directly through Amsterdam before and after reboot. The IPv4 exit matched Amsterdam and an IPv6-capable target saw the assigned IPv6. Ten successive post-reboot HTTPS requests succeeded. A Windows test and cellular Happ browsing timed out despite successful phone import of the single Amsterdam profile. The external network limitation remains unresolved. Frankfurt-to-Amsterdam traffic satisfies staging acceptance. Full Happ refresh remains unobserved.

For infrastructure rollback, stop new enrollments, check active grants and remove remote bindings through the master before disabling the native node. Preserve the local inbound and verify the original feed. Never restore an old panel database over newer entitlements. For disaster recovery, stop x-ui, preserve the current SQLite files including sidecars, and restore a consistent database and matching keys/configuration together after reviewing intervening changes. Keep backups root-only and off Git.

## Stage 3.2 · 31 December 2026 UTC

The original paid URL now serves **Frankfurt and Amsterdam**. The paid user, subscription record, bearer token, stored URL, expiry, payment records and UUID matched their pre-cutover values. PostgreSQL remains at migration 7. No customer payment or token change was needed.

- Root-only backups under `/root/vpn-stage32` on each host include the corresponding consistent SQLite and configuration copies. Frankfurt also has an application settings archive, a custom-format PostgreSQL dump and an entitlement comparison digest. Checksums and the dump catalog were checked. A full restore was not exercised.
- The existing encrypted controller row selects local ID 1. Go also discovers adopted inbound 2. Frankfurt allows the private native HTTPS listener on TCP 2096 only from the staging Docker bridge and locally. Its protected prefix goes in `MASTER_SUB_URL`. The public nginx listener stays on 8443. If the Docker network is recreated, recheck the bridge name, subnet and source rules for both 2053 and 2096.
- A local Docker build was transferred over SSH and its digest compared on the host. The operator stopped the previous poller, advanced only the existing provisioned job's `next_sync_at` and started the replacement. The worker attached the missing binding. The original HTTPS response contained two VLESS links matching the native feed, including each node's own key, SNI, short ID, address and port. Only public location labels are retained.
- A controlled master restart and bot restart followed by repeated delivery left one client on each panel and the same two links. A read-only staging check using the paid grant rendered **2 из 2** on both Telegram screens. This checked the renderer, not a message sent to the customer. Refresh the existing subscription in Happ to request the two links. The device refresh was not tested.
- A temporary test process used the Go service with an isolated PostgreSQL container, a new synthetic grant and the live master. Creation, renewal, replay, expiry and revocation passed. Remote expiry and UUID matched after renewal. The test client and pending deletion cleared. The previous live reboot demonstrated native outage recovery. Automated tests simulate an additional adopted inbound. No third VPS was enrolled.

Operate from `/opt/vpn-bot` on Frankfurt. Use the protected staging environment and keep the local image until a reviewed release is selected.

```bash
dc=(docker compose -p vpn-staging -f docker-compose.yml -f docker-compose.release.yml)
"${dc[@]}" ps
"${dc[@]}" restart bot
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/healthz
```

Expect HTTP 204. For a stale feed, inspect job status and retry category without selecting tokens or URIs. Check the controller catalog, subscription visibility, master-to-node queue and private TLS reachability. For rollback follow the [controller procedure](operations.md#native-controller) and use the saved Compose and environment settings. The previous worker selects only Frankfurt. Restoring that worker removes Amsterdam access on reconciliation.

**Decision.** Use the native master as the only panel writer for this deployment. Keep PostgreSQL grants, the delivery lease and cached public feed. Production still needs restore drills, quota and failure testing at scale, scheduled certificate replacement and an independent client check on suitable infrastructure.
