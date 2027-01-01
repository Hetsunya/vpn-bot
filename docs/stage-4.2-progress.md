# Stage 4.2 implementation checkpoints

Baseline 7ae52fb, after PR #9. Preserved the native control plane, subscription URL, payment and receipt paths. Stage 4.1.2 observation window had not elapsed at baseline (09:44 UTC on 1 January). Read-only observation showed the same process, revision delivered and zero consecutive failures. No worker changes.

1. Russian Telegram overview, private navigation, copy fallback and period indicator. Keep a plain manual path because copying inline code varies by Telegram client. Next, exercise render fixtures and implement the authorized page. No feature deployment.

Telegram unit tests passed, including prepaid and unknown periods, long URLs, HTML escaping, media edits and receipts. Gallery regenerated with synthetic values.

2. Added embedded /connect/{token} and shared feed authorization. Focused page and denial tests passed. Local Edge rendered manual fallback, five platforms, light and dark layouts and a long synthetic key at 320 px. Next, finish checkout and navigation tests, regenerate previews, run full gates and document proxy requirements.

3. Checkout creation, confirmation, renewal and error screens complete. Callback tests exercise missed edits, stale queries, simultaneous taps and inaccessible messages. Updated the media fixture to include a valid Telegram message date. Gallery and sanitized browser captures refreshed.

Local verification completed on 1 January 2027. LF-normalized tracked Go files passed gofmt (Windows CRLF checkout), module tidy diff empty, modules verified, vet and unit tests passed. Race-enabled integration suite passed with isolated PostgreSQL, including migration, payment and native delivery tests. Temporary cluster stopped. Lint including integration tests and govulncheck passed. No local Linux Docker engine. Use PR CI for image and smoke checks.

At 14:34 UTC the 15:35–16:45 UTC natural panel session observation was still pending. No new staging action. Next, preserve the existing images, complete operator notes and submit for review.

4. Added the screen and client guide, synthetic visual evidence, restricted ingress and rollback instructions, test notes and Stage 4.2.1 approval gate. Feature implementation complete. Track PR-specific Actions on the review head for container and Linux checks. No Stage 4.2 deployment or live client qualification.
