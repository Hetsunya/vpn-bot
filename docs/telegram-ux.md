# Telegram and device setup

Stage 4.2.2 refines the Russian screens and embedded guide. It uses the existing bot, public origin, database schema 9 and subscription token. Staging deployment requires separate approval.

## Screens and navigation

- Private `/start` opens the main menu. New users see purchase and setup help. Subscribers get status, overview, device setup when ready, renewal and optional `SUPPORT_URL`. The menu also links to service information and the last available invoice.
- Escape and compact the sender's first name. Omit the name when blank. Welcome users with no previous entitlement and greet known subscribers as returning. Reopening the overview re-reads current access. Show status, deadline, time remaining, progress when reliable, and one key. Old location callbacks reopen the overview. Location inspection stays in the VPN client.
- Pending delivery shows retry guidance. A still-safe snapshot may remain available during renewal. Expired users can renew. A suspension directs the user to support and hides the key. Paying cannot release a hold.
- Purchase and renewal lead to term, provider, invoice and verification. Crypto Pay accepts the bot return link with an opaque `pay_<reference>` payload. Both return and manual check verify ownership and settlement through the same service. An expired invoice offers a recheck without a payment link. An uncertain result warns against paying twice. A confirmed payment can precede provisioning. The independent receipt worker still sends durable confirmations.
- The bot acknowledges callbacks, ignores simultaneous taps on a busy message, and stops on stale queries and inaccessible messages. It edits media, captions or text where possible, tolerates unchanged content and uses a fresh message for known edit limitations. Use `/start` to recover an old menu. The UI guard is process-local. Database reservation and application uniqueness still enforce payment safety.

### Time and copying

`internal/bot/screens.go` uses the migration 8 period start and current paid deadline. Early renewals extend the same period. An expired renewal starts a new one. The tariff field describes the last purchase, independent of total remaining time. For a known active period show `ceil(10 × remaining / period)` filled segments, clamped to 1–10. At expiry hide the bar. Also omit it for suspended, missing, future, inverted or unrepresentable periods. Never infer a historical start. Display the UTC date without a clock. Floor positive time to complete 24-hour days. Below one day use “менее суток”. In Russian, endings 11–14 take “дней”, otherwise final 1 takes “день”, 2–4 take “дня” and the rest take “дней”. At the exact deadline suppress active access. Invoice payment deadlines retain their precise timestamps.

The original feed URL appears inside escaped `<code>`. The owner confirmed tap-to-copy on their client. [Other clients](https://github.com/telegramdesktop/tdesktop/issues/24784) can differ. The guide retains clipboard and manual selection. An oversized caption falls back to text or a separate overview action in a receipt.

### Telegram compatibility

Use the [native inline button style](https://core.telegram.org/bots/api#inlinekeyboardbutton) for connection, purchase and payment (`success`) and renewal (`primary`). Navigation and support use the client default. There are no destructive subscriber actions. Clients [choose the rendering](https://core.telegram.org/api/bots/buttons#button-styles), so labels explain each action independently of color. Pinned telebot v3.3.8 lacks this field. The existing `button` JSON type and `messageFields` carry it on sends and edits, covered by `TestMediaNavigationAndCache`.

Keep HTML captions and text. The [Rich Messages overview](https://habr.com/ru/companies/amvera/articles/1055670/) and [Bot API](https://core.telegram.org/bots/api#sendrichmessage) describe structured headings, paragraphs, quotations and expandable sections with keyboard support. [editMessageText](https://core.telegram.org/bots/api#editmessagetext) can edit rich content. The pinned library lacks these types. Introducing a separate send path, conversion from photo menus and fallback for older clients would add compatibility work with no proven copy benefit. Longer instructions already live on the web.

## Device guide

`GET /connect/{canonical-uuid}` renders `internal/bot/connect.html` through Go's embedded template. Users install an app, import the existing `/subscription/{canonical-uuid}` URL, then choose a location. The guide never imports its own page URL. User-agent detection is a hint. All five platform buttons remain selectable. Without JavaScript, use the two official download directories and the expanded manual instructions.

| Platform | Happ, preferred | INCY |
| --- | --- | --- |
| Android | [Google Play](https://play.google.com/store/apps/details?id=com.happproxy) | [Google Play](https://play.google.com/store/apps/details?id=llc.itdev.incy) |
| iOS | [App Store](https://apps.apple.com/us/app/happ-proxy-utility/id6504287215?platform=iphone) | [App Store](https://apps.apple.com/ru/app/incy/id6756943388) |
| macOS | [Mac App Store](https://apps.apple.com/us/app/happ-proxy-utility/id6504287215?platform=mac) | [Apple listing](https://apps.apple.com/ru/app/incy/id6756943388) |
| Windows and Linux | [Desktop releases](https://github.com/Happ-proxy/happ-desktop/releases/latest) | [Publisher downloads](https://github.com/INCY-DEV/incy-platforms#downloads) |

- [Happ's FAQ](https://www.happ.su/main/faq/adding-configuration-subscription) confirms deep links and clipboard import. The FAQ does not specify the plain prefix. The [provider documentation](https://docs.happ-proxy.com/) covers separate managed features. We use none.
- Build `happ://add/https://vpn.example:8443/subscription/<uuid>` on demand. Append the original HTTPS URL verbatim, preserving its port, escaped path and UUID. [3x-ui 3.13.5](https://github.com/MHSanaei/3x-ui/blob/v3.13.5/frontend/src/pages/sub/subPageModel.ts#L14-L89) uses this form for Android and iOS. [Remnawave](https://github.com/remnawave/backend/blob/6853666801d6d1925b6aec55824106100485777a/src/modules/subscription-page-configs/constants/default-subpage-config.ts#L292) also provides [macOS](https://github.com/remnawave/backend/blob/6853666801d6d1925b6aec55824106100485777a/src/modules/subscription-page-configs/constants/default-subpage-config.ts#L1153), [Android](https://github.com/remnawave/backend/blob/6853666801d6d1925b6aec55824106100485777a/src/modules/subscription-page-configs/constants/default-subpage-config.ts#L1681) and [Windows](https://github.com/remnawave/backend/blob/6853666801d6d1925b6aec55824106100485777a/src/modules/subscription-page-configs/constants/default-subpage-config.ts#L2818) examples. Linux has [official builds](https://github.com/Happ-proxy/happ-desktop) but no verified handler here. Keep Happ manual on Linux.
- Android needs a registered intent handler. iOS may prompt for permission to open the app. Windows and macOS depend on installed protocol registration. An external browser is a fallback when a Telegram webview blocks custom schemes. No launch or import success is inferred from the click.
- [INCY's documented syntax](https://docs.incy.cc/en/deep-links/) embeds the HTTPS URL directly after `incy://import/`. Preserve the port and already-escaped path without encoding the whole nested URL. Only a deliberate user action hands it to the registered handler. Browser construction was verified with synthetic data. Registration and successful import need device tests. An OS may route a custom scheme to another handler. Use manual import if the handler is unexpected.
- Store region, device architecture, clipboard permissions and Telegram's in-app browser can affect installation or handoff. Select the key manually when copying is denied. Reopen from Telegram in an external browser if necessary. See the [audit comparison](architecture-audit.md) for v2RayTun, v2rayNG and v2rayN. Two options cover the selected platforms with fewer instructions to maintain.

## Authorization and privacy

Both routes share the handler, 32 concurrent read slots and `UnifiedConfigurations`. The SQL access read checks entitlement and snapshot together. Denial returns 404, missing safe delivery or backend failure 503 with a retry hint, saturation 429. Only the feed emits configurations. Only the configured HTTPS base supplies the page key. Request host, forwarded headers and caller-supplied destinations do not control it.

Treat both paths as bearer secrets. The page uses no-store, no-referrer, no framing, no indexing, per-response script and style nonces and a deny-by-default CSP. No third-party assets, analytics, token-bearing downloads or redirect service. Template escaping and DOM text operations preserve the exact key. The handler emits no request-path logs. Suppress request paths in the proxy, tracing and support tooling too.

Keep the original authorized path across refresh, tabs and platform changes. Platform state stays in the DOM and can reset on reload. No query parameters are required or accepted. The key can remain in browser history or synced tabs. Use a private window on shared devices and close it afterwards. Do not share links or screenshots. Revocation prevents future access but cannot retract delivered bytes or clipboard history. See the [staging diagnosis](stage-4.2.2-validation.md).

## Preview and deployment

From the repository root in PowerShell, run

```powershell
$env:VPN_CONNECT_PREVIEW = '1'
try { go test -count=1 -timeout=15m -v -run '^TestConnectionPreview$' ./internal/bot }
finally { Remove-Item Env:VPN_CONNECT_PREVIEW }
```

Open the [loopback guide](http://127.0.0.1:18442/connect/00000000-0000-4000-8000-000000000042), [long-key variant](http://127.0.0.1:18442/long/connect/00000000-0000-4000-8000-000000000042) or [gallery](http://127.0.0.1:18442/docs/telegram.html). The opt-in fixture uses synthetic data, listens on loopback and closes after 12 minutes. It needs no credentials, provider, panel or database.

**Rendered Telegram previews** use the real screen builders and an inert HTML gallery. They are not Telegram client captures. Names, keys and amounts are synthetic.

[Main menu](previews/menu.png) · [Welcome](previews/welcome.png) · [Subscription](previews/subscription.png) · [Payment](previews/payment.png)

**Local browser screenshots** show the rendered guide in Edge with synthetic data. Platform selection and expanded instructions are visible in the desktop capture.

[Mobile, iOS and Happ](previews/mobile.png) · [Desktop, Windows and INCY](previews/desktop.png) · [Manual without JavaScript](previews/manual.png) · [Long key at 320 px](previews/long.png)

For the next approved rollout follow the [ingress checklist](operations.md#device-guide-ingress). No migration, new service, credential or public origin change is required. Verify real Telegram layout, copy behavior and app imports with synthetic accounts after approval.
