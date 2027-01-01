# Stage 4.2 implementation checkpoints

Baseline 7ae52fb, after PR #9. Preserved the native control plane, subscription URL, payment and receipt paths. Stage 4.1.2 observation window had not elapsed at baseline (09:44 UTC on 1 January). Read-only observation showed the same process, revision delivered and zero consecutive failures. No worker changes.

1. Russian Telegram overview, private navigation, copy fallback and period indicator. Keep a plain manual path because copying inline code varies by Telegram client. Next, exercise render fixtures and implement the authorized page. No feature deployment.

Telegram unit tests passed, including prepaid and unknown periods, long URLs, HTML escaping, media edits and receipts. Gallery regenerated with synthetic values.

2. Added embedded /connect/{token} and shared feed authorization. Focused page and denial tests passed. Local Edge rendered manual fallback, five platforms, light and dark layouts and a long synthetic key at 320 px. Next, finish checkout and navigation tests, regenerate previews, run full gates and document proxy requirements.
