# Control plane isolation

## Supported placements

| Policy | Controller local IDs | Approved master IDs and published addresses |
| --- | --- | --- |
| `combined` | `[1]` | `1=fra.example:443,2=ams.example:443` |
| `remote-only` | `[]` | `2=ams.example:443,5=par.example:443` |

Examples only. Use actual master row IDs, never receiver-local numbers. Keep exactly one encrypted controller in `servers`. On a new installation initialize it with the [existing operator command](operations.md#native-controller) and explicit `InboundIDs`. `MASTER_SUB_URL` is the master's private HTTPS feed prefix. It remains required even if there is no master-local VPN inbound.

`EnableMaster` checks the local ID set against `MASTER_TOPOLOGY` and `MASTER_TARGETS`. `Targets` verifies catalog ownership, protocol, label, public keys and ports. `parseFeed` additionally binds each configuration to its approved destination, UUID and REALITY parameters. A remote-only master must return at least one approved, eligible remote row. A local row cannot satisfy that requirement. Unapproved additions, incomplete approved sets, ambiguous keys and unexpected client bindings must be resolved at the master. Never relax checks to publish a partial feed.

```mermaid
flowchart LR
  User -->|GET 8443| Edge[nginx]
  Edge -->|loopback| Bot[Go control plane]
  Bot --> PG[(PostgreSQL)]
  Bot -->|verified private HTTPS| Master[3x-ui master]
  Bot -->|outbound| APIs[Telegram and Crypto Pay]
  Master -->|TLS node-sync| Nodes[Remote 3x-ui]
  Nodes --> Xray[Remote Xray]
  User -->|VPN traffic| Xray
  Master -. combined only .-> Local[Local Xray]
  User -. combined only .-> Local
```

Go persists and retries one entitlement job up to the master. Native 3x-ui manages the remote inventory, synchronization and recovery. Never add a second node writer or use the receiver panel to resolve delivery drift. A successful master readback alone cannot establish remote enforcement.

## Network policy

Default deny incoming on both IP families. Preserve established sessions, loopback and outbound access. Stage 4.3 retained the two-host topology.

| Listener | Frankfurt | Amsterdam |
| --- | --- | --- |
| SSH TCP 22 | Retain access and a tested recovery channel | Same |
| TCP 80 | Standalone certificate renewal | Same |
| TCP 443 | Original local Xray in combined mode only | Remote Xray |
| TCP 8443 | Restricted [nginx template](../deploy/nginx-staging.conf) | Closed |
| Panel TCP 2053 | Local administration and approved Docker bridge paths only | Allow the master source first, deny others including IPv6 |
| Native feed TCP 2096 | Controller bridge and local administration only | No public service |
| Go TCP 8080 | Docker host binding only on 127.0.0.1 | Absent |
| PostgreSQL TCP 5432 | No published port, Compose network only | Absent |

Do not publish management ports through Docker. Published ports can bypass host UFW policy. Frankfurt currently also allows the default Docker bridge to its gateway on 2053. Treat both bridge memberships as privileged. Verify need and remove the extra exception in a separately approved tightening window. Use an SSH tunnel or trusted local access for management. No public webhook on this listener. Polling, return links and settlement lookup continue over outbound HTTPS. External DNS, certificate renewal and time sync remain necessary.

### Recreate or check controls

1. Save current UFW files, unit state, Compose inputs and listener inventory privately. Establish a second SSH session and console rollback. Check `sshd -T`, `ssh.socket` and the real session port. Preserve every required SSH allow before changing defaults.
2. On a fresh control host allow the verified SSH port, TCP 80 and 8443. Allow TCP 443 only when serving a local Xray. Confirm IPv6 enforcement. Determine the real project bridge interface, source subnet and TLS destination using Docker network inspection. For each of 2053 and 2096 use `ufw --dry-run allow in on <bridge> proto tcp from <project-cidr> to <master-ip> port <port>` with reviewed values. Apply only after validating the diff, removing the dry-run flag. Do not copy bridge names across hosts. Recheck on network recreation.
3. For receivers reuse [bootstrap](../deploy/README.md) and its source-specific 2053 rules. Verify TLS mode, adoption, online status, client readback, dirty flags and pending queues. Verify SSH again before closing the original session. Never flush a working firewall. Reverse only changed rules if a required path fails.
4. Check `ufw status verbose`, persistent IPv4/IPv6 rules, `ENABLED=yes` and `systemctl is-enabled ufw` separately. A mask can coexist with live enforcement. After review, unmask and enable the vendor unit without `--now` when only boot persistence is missing. Do not reload merely to test boot. To undo that unit change before reboot, disable and restore the prior mask without stopping live rules. Require a future supervised reboot test.
5. Both hosts currently allow root password login by policy. Verify separate named sudo/key access and console recovery first. Then plan SSH source restrictions and disabling password/root login with `sshd -t` and a second independent login before closing existing access.

## Dedicated placement qualification

Use an isolated restored fixture. Preserve identifiers, the original public origin and the native master database. Enroll and verify remote TCP REALITY inbounds first. Prove a synthetic user works with no local inbound. Drain any former local binding in a separately approved migration. Changing the mode alone cannot detach it. There is no existing-controller topology edit command. Rehearse a reviewed change of the controller's local-ID list together with the deployment policy and a matching rollback before touching a real controller.

Check one canonical client, no master-local published address, unchanged private ID, UUID, deadline and token, complete feed and actual receiver state. Simulate loss and recovery on synthetic infrastructure only. Include backlogged renewal and offline removal. Do not declare remote autonomy or physical isolation qualified from a mock panel.
