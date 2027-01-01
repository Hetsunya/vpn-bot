# Telegram and device setup

Stage 4.2 adds Russian screens and one embedded page. It uses the existing bot, public origin, database schema 9 and subscription token. Staging deployment requires separate approval.

## Screens and navigation

- Private `/start` opens the main menu. New users see purchase and setup help. Subscribers get status, overview, device setup when ready, renewal and optional `SUPPORT_URL`. The menu also links to service information and the last available invoice.
- Overview shows the deadline in UTC, last purchased term when known, remaining time and the number of locations in the validated feed. The location list describes published configurations. It cannot measure reachability. Refresh reads current authorization again.
- Pending delivery shows retry guidance. A still-safe snapshot may remain available during renewal. Expired users can renew. A suspension directs the user to support and hides the key. Paying cannot release a hold.
- Purchase and renewal lead to term, provider, invoice and verification. Crypto Pay accepts the bot return link with an opaque `pay_<reference>` payload. Both return and manual check verify ownership and settlement through the same service. An expired invoice offers a recheck without a payment link. An uncertain result warns against paying twice. A confirmed payment can precede provisioning. The independent receipt worker still sends durable confirmations.
- The bot acknowledges callbacks, ignores simultaneous taps on a busy message, and stops on stale queries and inaccessible messages. It edits media, captions or text where possible, tolerates unchanged content and uses a fresh message for known edit limitations. Use `/start` to recover an old menu. The UI guard is process-local. Database reservation and application uniqueness still enforce payment safety.

### Time and copying

`internal/bot/screens.go` uses the migration 8 period start and current paid deadline. Early renewals extend the same period. An expired renewal starts a new one. The tariff field describes the last purchase, independent of total remaining time. For a known active period show `ceil(10 × remaining / period)` filled segments, clamped to 1–10. At expiry hide the bar. Also omit it for suspended, missing, future, inverted or unrepresentable periods. Never infer a historical start. Show whole days, then whole hours, minutes or less than a minute.

The exact public feed URL is escaped as inline code. [Telegram Desktop behavior](https://github.com/telegramdesktop/tdesktop/issues/24784) can vary with formatting. Keep the compact [copy_text button](https://core.telegram.org/bots/api#copytextbutton) for keys up to 256 characters. For longer keys select the text or copy from the guide. Caption overflow uses text or a separate overview action on a receipt. Test copying in actual supported Telegram clients before rollout.

## Device guide

`GET /connect/{canonical-uuid}` renders `internal/bot/connect.html` through Go's embedded template. Users install an app, import the existing `/subscription/{canonical-uuid}` URL, then choose a location. The guide never imports its own page URL. User-agent detection is a hint. All five platform buttons remain selectable. Without JavaScript, use the two official download directories and the expanded manual instructions.

| Platform | Happ, preferred | INCY |
| --- | --- | --- |
| Android | [Google Play](https://play.google.com/store/apps/details?id=com.happproxy) | [Google Play](https://play.google.com/store/apps/details?id=llc.itdev.incy) |
| iOS | [App Store](https://apps.apple.com/us/app/happ-proxy-utility/id6504287215?platform=iphone) | [App Store](https://apps.apple.com/ru/app/incy/id6756943388) |
| macOS | [Mac App Store](https://apps.apple.com/us/app/happ-proxy-utility/id6504287215?platform=mac) | [Apple listing](https://apps.apple.com/ru/app/incy/id6756943388) |
| Windows and Linux | [Desktop releases](https://github.com/Happ-proxy/happ-desktop/releases/latest) | [Publisher downloads](https://github.com/INCY-DEV/incy-platforms#downloads) |

- [Happ](https://github.com/Happ-proxy) supports [clipboard subscription import](https://github.com/Flyfrog-LLC/Happ-docs/blob/e407a667e7b265b2ac70c41bd48d6effe5914c8f/faq/adding-configuration-subscription.md#L53-L66). Its exact plain automatic scheme remains unverified and is omitted.
- [INCY's documented syntax](https://docs.incy.cc/en/deep-links/) embeds the HTTPS URL directly after `incy://import/`. Preserve the port and already-escaped path without encoding the whole nested URL. Only a deliberate user action hands it to the registered handler. Browser construction was verified with synthetic data. Registration and successful import need device tests. An OS may route a custom scheme to another handler. Use manual import if the handler is unexpected.
- Store region, device architecture, clipboard permissions and Telegram's in-app browser can affect installation or handoff. Select the key manually when copying is denied. Reopen from Telegram in an external browser if necessary. See the [audit comparison](architecture-audit.md) for v2RayTun, v2rayNG and v2rayN. Two options cover the selected platforms with fewer instructions to maintain.

## Authorization and privacy

Both routes share the handler, 32 concurrent read slots and `UnifiedConfigurations`. The SQL access read checks entitlement and snapshot together. Denial returns 404, missing safe delivery or backend failure 503 with a retry hint, saturation 429. Only the feed emits configurations. Only the configured HTTPS base supplies the page key. Request host, forwarded headers and caller-supplied destinations do not control it.

Treat both paths as bearer secrets. The page uses no-store, no-referrer, no framing, no indexing, per-response script and style nonces and a deny-by-default CSP. No third-party assets, analytics, token-bearing downloads or redirect service. Template escaping and DOM text operations preserve the exact key. The handler emits no request-path logs. Suppress request paths in the proxy, tracing and support tooling too.

JavaScript attempts to replace the current history entry with the tokenless `/connect`. Reload may return 404. Reopen the original button. This cannot erase prior history, clipboard sync, forwarded chat content, browser extensions or cached screenshots. Never share real samples. Recheck authorization on each fetch. Revocation does not erase previously delivered bytes.

## Preview and deployment

From the repository root in PowerShell, run

```powershell
$env:VPN_CONNECT_PREVIEW = '1'
try { go test -count=1 -timeout=15m -v -run '^TestConnectionPreview$' ./internal/bot }
finally { Remove-Item Env:VPN_CONNECT_PREVIEW }
```

Open the [loopback guide](http://127.0.0.1:18442/connect/00000000-0000-4000-8000-000000000042), [long-key variant](http://127.0.0.1:18442/long/connect/00000000-0000-4000-8000-000000000042) or [gallery](http://127.0.0.1:18442/docs/telegram.html). The opt-in fixture uses synthetic data, listens on loopback and closes after 12 minutes. It needs no credentials, provider, panel or database.

**Rendered Telegram previews** use the real screen builders and an inert HTML gallery. They are not Telegram client captures. The three locations and amounts are synthetic.

[Main menu](previews/menu.png) · [Subscription](previews/subscription.png) · [Payment](previews/payment.png)

**Local browser screenshots** show the rendered guide in Edge with synthetic data. Platform selection and expanded instructions are visible in the desktop capture.

[Mobile, iOS and Happ](previews/mobile.png) · [Desktop, Windows and INCY](previews/desktop.png) · [Manual without JavaScript](previews/manual.png) · [Long key at 320 px](previews/long.png)

For Stage 4.2.1 follow the [ingress checklist](operations.md#device-guide-ingress). No migration, new service, credential or public origin change is required. Verify real Telegram layout, copy behavior and app imports with synthetic accounts after approval.
