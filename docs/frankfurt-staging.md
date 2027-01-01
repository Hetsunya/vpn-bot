# Frankfurt staging

**Historical Stage 2 evidence.** For current state and procedures use [Stage 4.3](stage-4.3.md), [paired ingress](operations.md#device-guide-ingress) and [release and rollback](staging-release.md).

One temporary host runs the bot, PostgreSQL, nginx and 3x-ui. This is a manual staging rollout. Stage 2 was conditionally accepted for [multi-node staging](amsterdam-staging.md). Keep payments on testnet. Keep the host address, management path, passwords, customer identifiers, keys and private links out of Git and incident logs.

## Deployed build

The [staging CI run](https://github.com/Hetsunya/vpn-bot/actions/runs/52723602279) verified revision `4383902c956aed84327adfa92da8db8520a6f84a`. The image was loaded from the scanned `verified-image` artifact after all three jobs passed. There was no GHCR publication from the branch.

| Record | SHA-256 |
| --- | --- |
| GitHub artifact ZIP | `ed38becd47e3b90599a48bb451cda45011679dfe204ec1fe00b69f11338701c5` |
| Docker archive | `d4b99e7928f21e4ef0dc32ecc61646910059f5ada67317864092c70fbb359e2b` |
| OCI manifest | `701fed650f15b29d3947cc66e6a63567cee09c2da233be6d0e8a17ead2cd0cfb` |

For a subsequent staging build, review the branch diff and the exact push SHA. Wait for the complete CI run to succeed. Download that run's artifact within one day, compare the ZIP hash to GitHub's artifact digest, then transfer the extracted archive over authenticated SSH. Compare its SHA-256 at both ends. Use a host where the temporary tag `vpn-bot:verified` is free. Load the archive with `docker load -i image.tar`, check the OCI revision label, then tag the verified image `vpn-staging-bot:<full-sha>`. Set `BOT_IMAGE` to that local tag in the host's protected environment. Keep the archive for recovery. Use the [release procedure](deployment.md) for trusted GHCR releases.

## Host configuration

- Ubuntu 24.04, nginx 1.24, PostgreSQL 16, 3x-ui 3.13.5 and Xray 26.12.22. Compose project `vpn-staging` in `/opt/vpn-bot` uses `vpn-staging_postgres_data`. The release overlay disables builds.
- Host `.env` is root-only. Use the Crypto Pay testnet and one Telegram poller. `PUBLIC_BASE_URL=https://<public-ip>:8443`. Preserve the existing `PANEL_KEY`, DB credentials and tokens. Keep `PANEL_PROFILES_FILE` empty after registration. The bot reads encrypted credentials from PostgreSQL without the import file. The separate root-only panel installer record remains under `/etc/x-ui/`.
- UFW denies unsolicited inbound traffic except TCP 22 (SSH), 80 (standalone ACME), 443 (Xray) and 8443 (HTTPS feed). Panel HTTPS on 2053 is restricted to local management and Docker bridge rules. The panel feed on 2096 is blocked externally. Check the bridge interface and subnet again if Compose recreates its network. Keep the HTTPS panel hostname equal to the public IP in the certificate and the VPN address.
- nginx listens on 8443 only. `/etc/nginx/conf.d/vpn-staging.conf` sends GET requests matching `^/subscription/[a-fA-F0-9-]{36}$` to `http://127.0.0.1:8080`. The bot validates the canonical UUID and entitlement. nginx disables access and request error logging for this listener and limits requests per IP to 2/s with a burst of 10. All other paths, including health and webhook routes, return 404. Use payment return or manual verification on staging.
- nginx and 3x-ui use the same IP certificate under `/root/cert/ip/`. The panel's `.xui-ip-ssl/renew-v1` runs hourly at minute 19. Leave port 80 free. The root cron entry `/etc/cron.d/vpn-staging-tls` invokes `/usr/local/sbin/vpn-staging-tls` every ten minutes. It compares the served and installed certificate fingerprints, tests nginx and reloads on change. Monitor expiry independently. The current short-lived certificate expires on 6 January 2027 at 00:31 UTC. The next renewal was scheduled for 2 January at 17:52 UTC when inspected. A passing due check does not prove a future issuance.

## Start and verify

Run in Bash on the host. Back up PostgreSQL and the separate panel key before a change. Never display the expanded Compose environment.

```bash
cd /opt/vpn-bot
dc=(docker compose -p vpn-staging -f docker-compose.yml -f docker-compose.release.yml)
"${dc[@]}" config --quiet
"${dc[@]}" up -d --wait postgres
"${dc[@]}" up -d --no-deps --no-build --pull never --wait bot
"${dc[@]}" ps
docker inspect vpn-staging-bot-1 -f '{{.Image}}'
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/healthz
systemctl is-active nginx x-ui cron
nginx -t
/usr/local/sbin/vpn-staging-tls
openssl x509 -in /root/cert/ip/fullchain.pem -noout -dates -issuer
ufw status verbose
```

Expect 204 from loopback. Use `"${dc[@]}" restart bot` for a restart without configuration changes. Repeat the `up` commands after a host reboot or an environment change. The bot uses a bounded on-failure policy. Preserve the named volume and the Compose network. For rollback, select the last compatible image in the host environment and repeat the bot `up` command. The pre-fix image cannot provision against this panel. Do not roll back grants, remove clients or reset migrations.

## Diagnose and recover a failed provisioning attempt

The original worker found the client absent. The panel rejected the add with HTTP 403 before URI generation. Login rotates the secure session cookie and invalidates the anonymous CSRF token. A read-only POST failed with the old token and succeeded with the new one. The adapter now fetches `GET /csrf-token` under the same management prefix with the authenticated cookie. A failed refresh stops the operation.

The real inbound has ID 1, VLESS on TCP 443 and a public key at `streamSettings.realitySettings.settings.publicKey`. A successful lookup returns a numeric storage ID in `client.id` and the VLESS identity in `client.uuid`. Updates send the UUID as `id`. Verify the inbound mapping, UUID, expiry and key match without printing credentials. See the [sanitized regression cases](../internal/client/panel/client_test.go).

Open an administrative SQL session with the existing Compose array.

```bash
"${dc[@]}" exec postgres sh -c 'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

```sql
SELECT server_id, status, sync_attempts, consecutive_failures, last_sync_error,
       next_sync_at, COALESCE(length(config_uri), 0) > 0 AS has_uri
FROM node_clients WHERE server_id = 1;
SELECT sync_status, count(*) FROM payment_applications GROUP BY sync_status;
```

After fixing the cause, reschedule only the confirmed failed row. This example applies to the single-subscription staging database. It aborts on zero or multiple matches. Never reapply the payment or change the global retry interval.

```sql
DO $$
DECLARE target node_clients.id%TYPE;
BEGIN
  SELECT n.id INTO STRICT target FROM node_clients n
  JOIN subscriptions s ON s.id = n.subscription_id
  WHERE n.server_id = 1 AND n.status = 'retry'
    AND n.last_sync_error = 'configuration' AND n.next_sync_at > now()
    AND s.is_active AND s.status = 'active' AND s.expires_at > now()
  FOR UPDATE OF n;
  UPDATE node_clients SET next_sync_at = now() WHERE id = target;
END $$;
```

The worker runs at startup and between one-minute rests. In Frankfurt the second attempt created one client. After removing the matching plaintext profile and restarting, a third attempt updated the same UUID with zero consecutive failures. One payment application remained synced. The stored URL for the affected subscription was changed only where it exactly matched the old localhost base plus its own token. The bot builds fresh links from the current base and unchanged token. Old Telegram messages and saved localhost links need to be reopened or reimported.

## Acceptance record

On 30 December 2026 the staging database had seven migrations, one active subscription, one synced payment application and one provisioned Frankfurt client. Telegram reported **1 из 1**. The pre-recovery comparison confirmed the same token, UUID, expiry and payment identity. The public feed returned exactly one matching VLESS URI with verified TLS. Invalid tokens returned 404 and a burst of test requests triggered 429. No subscription paths appeared in nginx logs.

**Direct browsing is unresolved.** Happ imported Frankfurt but browsing timed out. A Windows Xray 26.12.22 client also timed out on a direct connection. On the observed path TCP established and only one 1,440-byte data segment reached the host. A temporary MSS test reduced that to 1,188 bytes and stalled again. A temporary high-port forward to the same inbound also stalled. Both test rules were removed. The observations do not establish which network component caused the interruption.

An isolated Xray 26.12.22 client on the VPS bridge successfully used the same public IP, port and VLESS settings for HTTPS with verified Frankfurt IPv4 and IPv6 egress. The Windows client also completed HTTPS over a temporary SSH forward. Neither test establishes direct Internet reachability for a subscriber. Preserve the normal client settings while comparing a different external network against the same feed. The later Amsterdam rollout is recorded separately.

## Client acceptance

1. Reopen **Моя подписка**. Confirm **1 из 1** and copy the refreshed private link. Never paste the link in a ticket or command line. The feed should return HTTP 200 with `Cache-Control: no-store` and one plain-text VLESS URI. A random UUID should return 404.
2. On an independent network with no competing VPN, import the link. Verify TCP 443, REALITY, SNI, short ID, public key and client UUID against the panel privately. Open an HTTPS site, compare the exit address to the host's IPv4 or IPv6 and check the client's traffic counters.
3. If HTTPS on 8443 works but traffic fails, check whether the direct TCP handshake and data reach port 443. Check for another active tunnel, local DNS or routing interference, the certificate chain and the REALITY target. Keep TLS verification enabled. A successful test through a management forward only confirms the client and server configuration. Direct mobile browsing remains a separate infrastructure limitation.
