# Staging release and rollback

Use the single existing Compose project `vpn-staging` in `/opt/vpn-bot`. Keep one bot writer. This guide covers an existing database with **no pending migrations**. For a schema change first follow [isolated rehearsal and recovery](deployment.md). Do not use the base build alone on a live host. It selects PostgreSQL bootstrap credentials and can replace a verified release with an unlabelled local image.

## Recovery gate

Use the [Stage 4.4 backup design](backup-and-recovery.md) and [incident runbook](disaster-recovery-runbook.md). The CI drill uses synthetic fixtures. Live timers and independent storage require separate approval. Before a release, identify a recoverable point for both authorities and record its age, hash evidence, key generation, latest confirmed settlements and pending work privately. Hold deployment and investigate if backups or integrity checks fail.

Keep the pin in the protected backup profile aligned with the release overlay, including a rollback. A changed revision, digest or migration chain intentionally stops the scheduled collector. After cutover check a new encrypted recovery point and age once the approved service exists. Do not copy the incident workspace into the checkout or start a restored bot against live integrations.

## Before changing a running service

1. Confirm owner approval for interruption. Record the current digest, revision, effective project files, start times and health. Back up the protected environment, TLS, firewall and panel configuration. Use SQLite online backup plus integrity check for each impacted panel. Save untagged/local images with `docker image save`, verify the archive, and keep the original Compose inputs. Capture a consistent PostgreSQL custom dump and read it with `pg_restore -f /dev/null`. Verify checksums. Preserve a restricted identity baseline and payment evidence. Keep these files outside Git.
2. Select the reviewed merged commit. Verify the protected main publication run, including trust, tests, PostgreSQL, smoke, image scan, archive identity and successful push. Take the manifest digest for `sha-<full revision>` from that run, independently of local tags. Verify checkout and migration history. OCI labels alone do not authenticate an image.
3. Keep the existing origin, node policy, controller key, payment account and database. Pin `BOT_IMAGE` to the full approved GHCR digest in the root-only environment. Use the existing non-superuser `APP_DB_USER` and `APP_DB_PASSWORD`. Verify login, database grants and migration ownership privately. Check for shell variables overriding the file. Never print expanded Compose settings.

On the deployment checkout set `REV` and `IMAGE` from the reviewed run. Use a protected operator copy of the checker when validating an older revision without these tools.

```bash
set -euo pipefail
umask 077
dc=(docker compose -p vpn-staging -f docker-compose.yml -f docker-compose.release.yml)
"${dc[@]}" config --quiet
docker pull "$IMAGE"
python3 -B deploy/release_check.py vpn-staging "$REV" "$IMAGE"
```

The checker compares the approved pin, checkout and local image, detects unsafe bindings or shared database credentials, and requires exact migration filenames and SHA-256 values. A mismatch stops the same-schema procedure. It cannot infer approval, validate passwords or prove a provider account. Keep the reviewed rollback inputs ready before stopping anything.

## Cutover and smoke

Check for unrelated pollers and active writes. Pause checkout intake as appropriate and allow current deliveries and receipts to settle. Stop only the bot, verify no competing writer, and preserve a final consistent dump if changing schema or state.

```bash
"${dc[@]}" stop bot
test -z "$("${dc[@]}" ps --status running -q bot)"
"${dc[@]}" up -d --no-deps --no-build --pull never --force-recreate --wait --wait-timeout 100 bot
python3 -B deploy/release_check.py vpn-staging "$REV" "$IMAGE" --live
for route in healthz workersz livez; do
    test "$(curl -fsS -o /dev/null -w '%{http_code}' "http://127.0.0.1:8080/$route")" = 204
done
python3 -B deploy/check_public.py 2
```

Use the actual approved count and a designated public feed URL entered at the hidden prompt. The smoke check validates TLS, feed shape, a repeated guide fetch, private headers and blocked unrelated paths. It does not import a profile or establish a VPN session. Separately compare the protected baseline, active subscriptions, payment applications, job revisions, snapshot age, native memberships and node queues. Monitor worker backoff and poller conflicts. No synthetic transaction should touch a paid grant.

## Rollback

On health failure stop the replacement, preserve redacted diagnostics and confirm there is no second writer. If schema and secrets remain compatible, restore the prior verified digest with its matching checkout and configuration. Repeat preflight, bot-only start and smoke checks. Keep the original PostgreSQL volume and both panel databases. Never rewind payment history, call `down -v` or replay migrations.

The Stage 4.3 pre-switch environment still names the stale 4.1.2 digest. **Do not use it as an image selector.** For emergency same-schema recovery load the protected local image archive, verify its recorded ID and supply an isolated rollback overlay selecting that exact local tag with `--pull never --no-build` and the release role. Do not lose the non-superuser override. Retain the working two-route proxy. Prefer a verified forward fix if credentials, schema or client state have changed. Rehearse rollback offline before relying on it.
