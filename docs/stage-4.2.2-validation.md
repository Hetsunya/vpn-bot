# Stage 4.2.2 validation

**Historical incident.** [Stage 4.3](stage-4.3.md) confirmed both proxy routes and replaced the local build with the CI-published release.

## Frankfurt, read-only on 1 January 2027 at about 15:16 UTC

Repository HEAD `7c62bbf81c953edf3708185cf7c86bc94ccfd67a` (PR #10), no tracked edits. The owner reports a local build. Docker showed project `vpn-staging`, base `docker-compose.yml` only, healthy bot and PostgreSQL. The bot started at 14:54:34 UTC. Running tag `vpn-staging-bot`, **local image ID** `sha256:f0934b01271578595051050d4b957f0820018464e5ac7f59a85fee0a620287ad`. No OCI revision label, so HEAD alone cannot attest the binary. This restart also interrupts the earlier Stage 4.1.2 observation baseline.

The environment and release overlay still select the previous Stage 4.1.2 GHCR digest `sha256:8015634e67b8558d06e4472b9dae451fbbb887e4cf2005c401f9ce6c3e2f9b06`. Reconcile this before future recreation. No deployment, config edit or restart performed in Stage 4.2.2.

## Two independent failures

Probes used a read-only token lookup and suppressed request URLs, headers containing secrets and bodies. The nginx access log was disabled and error log discarded. No matching route or response entries were present in the sampled bot logs. The request comparison, configuration and response fingerprints establish the origin.

| Request | Public TLS 8443 | Go loopback 8080 |
| --- | --- | --- |
| First GET and reopening `/connect/<uuid>` | 200 HTML, no-store | 200 HTML, no-store |
| Reload of `/connect` after history rewrite | 404 HTML without no-store | 404 text, no-store |
| Guide with `?os=android` | 404 text, no-store | 404 text, no-store |
| `/subscription/<uuid>` | **404** | 200 no-store, two VLESS entries |

1. The old script called `history.replaceState` with `../connect`. The initial GET succeeded without a redirect. The browser then requested the bare path on reload, hitting nginx's catch-all before authorization. The direct application also rejects a missing token. The unchanged original URL worked repeatedly. No 429 or 503 was observed. Normal platform selection never needed a query. An explicit query is independently rejected by Go. The fix removes the history rewrite and leaves all authorization, snapshot checks and capacity limits in place.
2. The current nginx configuration passed `nginx -t` but forwards only the tokenized guide. It defines a rate-limit zone with no active `limit_req` on that route. **Public feed refresh and new import are blocked until the restricted feed route is restored.** Follow the [two-route checklist](operations.md#device-guide-ingress). Avoid refreshing the paid device until the feed is verified. Do not rotate credentials or replace the subscription.

## Local checks and remaining evidence

A synthetic Edge fixture using the merged HTML reproduced the initial tokenized request followed by bare `/connect`. The updated loopback guide retained the path in a second tab and returned 200 on reload after each of five platform selections. Verified constructed Happ and INCY URLs using an HTTPS port, an escaped path and a synthetic key. No local VPN client was invoked. [Screens and import evidence](telegram-ux.md) include long-key and no-JavaScript previews.

The bot tests cover repeated GETs, invalid, suspended, expired and revoked grants, temporary failures, privacy headers, button serialization, renewal, progress and compact screens. Unit, race-enabled isolated PostgreSQL integration, vet, module verification, lint and vulnerability checks passed locally. No schema, panel integration or payment processing changes. CI supplies the container gates.

After review, qualify both proxy routes, Telegram webview refresh, real button rendering and imports on synthetic devices. Confirm that the VPN client retrieves the original unified feed. Client registration and device import remain unverified. No new panel session qualification is claimed.
