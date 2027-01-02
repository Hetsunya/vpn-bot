# Bootstrap a dedicated VPN node

This procedure installs one independent 3x-ui 3.13.5 panel with its bundled Xray and one empty VLESS TCP REALITY inbound. Registration with another 3x-ui panel is a separate, optional action. Neither script updates Telegram, PostgreSQL, payments or bot subscriptions.

[Amsterdam staging](../docs/amsterdam-staging.md) verified this procedure on Ubuntu amd64, including reboot, remote registration and real traffic through the node. External mobile access remains unreliable.

## Prerequisites

Use a **fresh, dedicated** Ubuntu 24.04 or Debian 12 systemd VPS with OpenSSH, at least one vCPU, 1 GB RAM and space for the requested swap. The release pins cover amd64 and arm64. Only amd64 binaries have been exercised. Keep an SSH session open and have a provider console available during firewall changes.

- Use a stable public IPv4 with direct routing or one-to-one NAT. Allow incoming TCP 80 for HTTP-01 and the selected Xray port. Allow the panel port **only** from the controller's actual IPv4 egress address. Retain SSH in both host and provider firewalls.
- For a domain certificate, use a dedicated lowercase DNS name with only the node's A record. Remove proxying, other addresses and AAAA records for this IPv4-only workflow. An IP certificate needs no DNS. Supply the public address explicitly on NAT or multi-address hosts.
- Outbound access must include the OS repositories, GitHub releases, Let's Encrypt and the selected TLS target. Check the clock. The scripts require free listener ports, standard UFW defaults with IPv6 protection, and no competing firewall manager, Docker port mappings, existing panel or ACME listener. UFW does not manage the hosting provider's firewall.
- Copy the entire reviewed `deploy/` directory to a root-controlled directory on the new VPS. Bash handles the host. The bundled Python helper handles JSON, HTTPS, protected credential files and SQLite initialization. The bootstrap installs its dependencies with apt, including `python3-bcrypt`. No Go build or Telegram administrator action is required.

## Plan and install

These documentation addresses are placeholders. Replace them with real addresses for a live run. Use the same arguments each time. A dry run validates syntax and prints the plan without contacting a host, installing packages or generating credentials.

```bash
args=(--name edge-01 --location "Test Region" --controller-ip 192.0.2.10
      --public-ip 192.0.2.20 --xray-port 443 --swap-size 1G)
bash deploy/bootstrap-node.sh "${args[@]}" --dry-run
```

Read the [Let's Encrypt subscriber agreement](https://letsencrypt.org/repository/). After accepting it, run on the new host.

```bash
sudo bash deploy/bootstrap-node.sh "${args[@]}" --accept-tos
sudo bash deploy/healthcheck.sh
sudo ufw status numbered
```

| Option | Meaning |
| --- | --- |
| `--name` | Required. Unique lowercase letters, digits and hyphens, up to 48 characters. Used as the inbound remark and native node name. |
| `--location` | Required public label, up to 64 ASCII characters. Used as the node remark. |
| `--controller-ip` | Required single IPv4. UFW permits panel traffic from this source only, in addition to local access. |
| `--public-ip` | Override the default HTTPS IPv4 lookup at `api.ipify.org`. |
| `--domain` | Optional panel certificate hostname. Without it the public IPv4 is the certificate identity. |
| `--email` | Optional ACME account contact. |
| `--panel-port` | HTTPS panel and API, default 2053. No public port for the native panel subscription service. |
| `--xray-port` | TCP listener, default 443. Keep it distinct from panel, SSH, ACME and internal service ports. |
| `--reality-sni` | TLS target name, default `www.microsoft.com` as in the reference node. Preflight verifies TLS 1.3 and HTTP/2 on the target's port 443. Confirm target suitability from the deployment region. |
| `--ssh-port` | Extra existing SSH port to preserve. The bootstrap also inspects sshd, socket activation and the SSH connection when available. It never edits sshd configuration. |
| `--swap-size` | `0`, `1G` (default), `2G` or `4G`. Existing active swap is retained. Otherwise a dedicated swap file and fstab entry are created on supported filesystems. |
| `--accept-tos` | Required for a live run. Allows unattended ACME registration. |

### Installation and recovery boundaries

The script verifies SHA-256 pins for the [3x-ui release](https://github.com/MHSanaei/3x-ui/releases/tag/v3.13.5) and [lego 5.10.3](https://github.com/go-acme/lego/releases/tag/v5.10.3) before extraction. It installs the bundled panel service unit, Xray binary and geodata. It never runs a moving upstream installer. Review both architectures, the database initialization contract and the API before changing a pin.

On an empty installation, the panel's `migrate` command creates SQLite. One offline transaction inserts the first administrator with a bcrypt hash and the initial HTTPS listener settings. The CLI's password flag would expose the value in process arguments. This version-specific seed avoids passing it there or printing the generated first login. Subsequent operations use the panel API. Each new inbound gets an independent Xray key pair and short ID. Only an empty inbound list on first setup authorizes creation. No client is created by the bootstrap.

`/etc/vpn-node/` is root-only. It contains the public setup options in `config`, the protected panel login and path in `admin.json`, scoped enrollment data in `node.json`, progress markers, ACME account data and certificate material. Back this up securely together with the complete `/etc/x-ui/` directory, including the panel's database and encryption material. Use a consistent SQLite backup or stop the service for a cold backup. Treat both directories as secrets. Never post file contents, dumps, signed URLs, private paths or raw panel logs. Keep the setup directory and scripts writable only by trusted administrators.

A provider image can mask `ufw.service` even when the live rules work. Bootstrap unmasks and enables the unit and installs `20-vpn-node-firewall.conf` under the x-ui unit drop-in directory. Every panel start requires UFW and runs the installed firewall check first. If startup fails, inspect `systemctl is-enabled ufw`, `systemctl is-active ufw`, `/etc/ufw/ufw.conf` and the ordered rules from an SSH or console session. Restore the controller allow rule and general panel deny before restarting. Keep the entire deploy directory together, including `firewall.sh`.

Rerunning the same command checks the installation instead of rotating credentials, replacing inbounds or registering another node. It refuses unrelated installations, missing state, changed arguments and conflicting records. It does not implement upgrades or automatic adoption. If interrupted, correct the cause and rerun with identical arguments. If files or markers disagree, inspect and restore the matching backup. Do not delete the database, registration file or key to make a retry pass.

## Register with a native master

Run this on the **controller** after reviewing the sync policy. Use a dedicated compatible 3.13.5 master for the first integration test. The controller host and master panel process both need verified HTTPS access to the node, including the source address allowed by UFW. The script needs Python 3.11+ and a trusted CA store. The master must also be reachable by its certificate name. A local connection must still use the proper name and trust chain.

1. On the isolated master, use **Settings → Security → API Tokens** to create an administrator token for managing nodes. The narrower remote `node-sync` scope cannot add master records. Protect this token and revoke it when onboarding ends. Do not put a token in a shell command.
2. Prepare `/root/vpn-enroll/` with mode 0700. Create a mode-0600 `master.json` owned by the invoking user using a secure editor. Use the master's HTTPS base URL including the trailing management path, without `/panel/api`. The shape below uses placeholders.
3. Transfer **only** the node's `/etc/vpn-node/node.json` over authenticated SSH with a verified host key. Use a separate destination directory for each node. The file contains the scoped node token and sensitive base path. No panel password, REALITY private key or ACME key is needed on the controller.

```json
{"url":"https://controller.example.org:2053/management-path/","token":"<master-admin-token>"}
```

Example for a root SSH session on the controller, using a verified SSH alias named `edge-01` and a new destination.

```bash
umask 077
install -d -m 700 /root/vpn-enroll
mkdir -m 700 /root/vpn-enroll/edge-01
scp -o StrictHostKeyChecking=yes edge-01:/etc/vpn-node/node.json /root/vpn-enroll/edge-01/node.json
reg=(--master-file /root/vpn-enroll/master.json --node-file /root/vpn-enroll/edge-01/node.json)
bash deploy/register-node.sh "${reg[@]}" --dry-run
bash deploy/register-node.sh "${reg[@]}"
```

Repeat only the last command for verification. Dry run validates protected files without API calls. A live run checks node access, reads the master's list and enrolls only an empty, single-inbound node. It selects that inbound's actual tag, enforces normal TLS verification, checks the readback and requires an online probe. Matching registrations are probed again. Name or endpoint conflicts stop the operation. Use one controller and the same master file to serialize runs. If an add response was lost, inspect **Nodes** before retrying. The script never calls native node update or delete. A write-only stored token cannot be compared with the enrollment token after creation.

Verify that exactly one direct node is online and its remote inbound appears on the master after synchronization. Confirm its tag, advertised address and client bindings. Do not enable a second writer for a bot-managed client. Restoring lost token material or changing a controller address requires deliberate operator action. Create a replacement scoped token in the remote panel if needed and update both the master and the protected file together.

## TLS, service management and troubleshooting

[Let's Encrypt IP certificates](https://letsencrypt.org/2026/01/15/6day-and-ip-general-availability) use the short-lived profile. Domain issuance uses the normal profile. The systemd timer checks hourly with jitter using `lego run` and its renewal policy. Keep TCP 80 available. The renewal helper verifies the chain, SAN, lifetime and key match before switching the `tls` symlink. It restarts an active panel on change, which can interrupt Xray briefly. Old certificate directories contain private keys. Protect them and retire obsolete generations under your retention policy.

```bash
sudo systemctl is-enabled x-ui vpn-node-renew.timer
sudo systemctl is-active x-ui vpn-node-renew.timer
sudo systemctl list-timers vpn-node-renew.timer
sudo openssl x509 -in /etc/vpn-node/tls/fullchain.pem -noout -issuer -dates
sudo systemctl start vpn-node-renew.service
sudo systemctl restart x-ui
sudo bash deploy/healthcheck.sh --firewall-only
sudo bash deploy/healthcheck.sh
```

- **Certificate failure**. Check A and AAAA records, NAT, port 80 ownership, clock, CA chain and issuance limits. The oneshot checks whether renewal is due. Avoid repeated forced issuance. Monitor expiration and timer failures independently.
- **Panel login or token failure**. Confirm the installed version, matching backup, TLS name and port. Login uses a secure cookie and a fresh post-login CSRF token. A token created just before an interruption cannot be read back in plaintext from the panel. Recover the protected file or arrange an explicit token replacement.
- **Access failure**. Use the provider console if necessary. Confirm an independent SSH connection before closing the original one. Verify external panel denial from a non-controller address and successful HTTPS from the controller. Inspect provider firewall rules separately. Never disable certificate checks or open the panel to the world.
- **No traffic**. Health checks verify the local listener, configured protections and authenticated API. Test an independent client, the native subscription's advertised endpoints and actual external HTTPS egress. Check versions, time, target reachability, IPv4 and IPv6, traffic limits and conflicting VPNs. A successful local test does not establish external reachability.

## Native capability findings

The [upstream multi-node guide](https://docs.sanaei.dev/docs/operations/multi-node/), [authentication reference](https://docs.sanaei.dev/docs/reference/api/authentication/) and [nodes API](https://docs.sanaei.dev/docs/reference/api/nodes/) describe the current product. The implementation below was checked against the pinned 3.13.5 source and isolated release binaries.

| Capability | Evidence and boundary |
| --- | --- |
| Master and remote nodes | [Router and authentication](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/api.go) and [node controller](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/controller/node.go) expose `/panel/api/nodes/list`, `add`, `probe/:id` and administrative operations. Enabled adds probe the node first. A successful probe envelope can still carry `status=offline`. |
| Authentication | Sessions use login and CSRF. Bearer tokens have explicit scopes. Verified mTLS can supply node-sync identity. [Token issuance](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/panel/api_token.go) returns the secret once. The bootstrap uses the session to issue `node-sync`, which includes powerful inbound and client write permissions. The [node request contract](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/service/node_contract.go) supports a verified TLS mode and selected tags. |
| Inbounds and clients | The node-sync allowlist covers inbound and client creation, updates, deletion and traffic operations. The [traffic sync job](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/job/node_traffic_sync_job.go) can adopt selected remote inbounds. IDs are panel-local. The master can attach a client to local and remote inbounds. |
| Recovery | [Heartbeat](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/job/node_heartbeat_job.go), [configuration retries](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/job/node_config_sync.go) and [ambiguous push handling](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/web/runtime/inbound_reconcile_retry.go) track health and reconcile drift. Cross-panel changes can conflict. No exactly-once guarantee or complete outage recovery is assumed. |
| Unified links | [Subscription lookup and address selection](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/internal/sub/service.go) match `subId` members across inbounds and resolve node addresses. The [upstream README](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/README.md) also describes JSON and Clash. Plain VLESS and Base64-encoded VLESS lists were exercised. Native subscription serving stays disabled on these new nodes. |

[Native controller mode](../docs/operations.md#native-controller) uses this master for distribution, remote recovery and link generation. After registration verify the master has adopted the selected inbound. Each active grant receives it on reconciliation. Keep the enrollment token on the node and in the master, remove temporary transport copies and leave remote panels out of the bot database.

## Verification and remaining checks

Run `bash deploy/test.sh` and `shellcheck deploy/*.sh` on Linux. [CI](../.github/workflows/ci.yml) runs syntax checks, offline CLI and Python tests and pinned ShellCheck. CI requires no VPS or production credentials.

Local isolated tests used a Debian 12 master and Ubuntu 24.04 remote, 3x-ui 3.13.5 and Xray 26.12.22 on amd64, with locally trusted test certificates. Registering twice left one online record. The master adopted one remote inbound. A synthetic client attached to both inbounds appeared on the remote. A test-only master HTTPS feed returned two VLESS entries with the same UUID and the remote address. A stopped node probed offline and recovered on restart. A separate 1 CPU, 1 GB container exercised repeat setup and key preservation with simulated host services, firewall, preflight and ACME issuance.

See [live validation](../docs/amsterdam-staging.md) for the two-host results. Scheduled certificate replacement, arm64 and conflicting master changes still need independent tests.

## Control host

These node tools do not provision the control host. Use the [network policy](../docs/control-plane-isolation.md), [nginx template](nginx-staging.conf) and [release checker](../docs/staging-release.md). Keep management, native subscription and health routes private. The [rotation guide](../docs/credential-rotation.md) covers enrollment cleanup and scoped tokens.
