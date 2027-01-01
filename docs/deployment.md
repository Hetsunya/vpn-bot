# Image delivery and future deployment

No production host is configured. This is a manual runbook for a future Linux host with Docker Compose, a local HTTPS proxy and a tested backup destination. See the [Frankfurt staging runbook](frankfurt-staging.md) for the temporary IP certificate, private panel and separate subscription port.

For the existing two-host deployment use the [staging release and rollback guide](staging-release.md). The [verified pin](stage-4.3.md) supersedes the older local-build instructions. Keep both [restricted routes](operations.md#device-guide-ingress).

## GitHub setup

1. Enable Actions, allow the pinned GitHub and Docker actions, and keep the default token read-only. Allow the publish job to request `packages: write`. Confirm that the repository can write the target GHCR package, especially if a package already exists. The workflow uses the built-in token. It needs no registry password, bot token, application secrets or VPS credentials. See [GitHub's publishing guide](https://docs.github.com/en/actions/tutorials/publish-packages/publish-docker-images).
2. Protect `main` with reviews and required CI checks for `test`, `postgres-integration` and `container`. Require review of workflow changes. Restrict creation, modification and deletion of `v*` tags to release maintainers. Publishing checks [ref protection](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts) and skips unprotected refs. The tag must be a stable `vMAJOR.MINOR.PATCH` pointing into main's history.
3. Enable dependency alerts, security updates, secret scanning and private vulnerability reporting where available. [Dependabot](../.github/dependabot.yml) checks Go modules, Actions, Docker and Compose weekly. Review pinned tool versions and the Trivy image in CI separately. Keep the Go builder aligned with `go.mod` and the [Go support policy](https://go.dev/doc/devel/release).
4. No GitHub deployment environment or deployment secrets are used. If deployment is automated later, require manual dispatch, protected environment approval and narrowly scoped access.

## What gets published

[CI](../.github/workflows/ci.yml) runs for pull requests and non-release pushes. [Publishing](../.github/workflows/publish.yml) reuses the same validation for pushes to main and release tags. It grants package write access only after verification and trust checks. A pull request cannot publish.

Buildx creates one Linux image with OCI source, title and revision labels and [commit-based timestamps](https://docs.docker.com/build/ci/github-actions/reproducible-builds/). The smoke test runs that image without rebuilding. CI exports its Docker archive, scans it with Trivy for fixable high and critical vulnerabilities, then uploads it for release verification or a push to `staging/*`. The staging artifact expires after one day. It grants no publication or deployment rights. The publisher verifies the archive SHA-256 against the verification job output before loading it, checks the revision label and pushes the loaded image without rebuilding. The archive hash and GHCR manifest digest serve different purposes.

The package path is `ghcr.io/<lowercase-owner>/<lowercase-repository>`. The workflow refuses to replace a different image under `sha-<full-commit>` or a release tag. The `main` tag follows successful main builds. Use a recorded **registry digest** for deployment. Registry administrators can still change tags. Check the first hosted run and verify the image metadata and digest in GHCR.

## Prepare a new host

- Use a dedicated deployment directory and stable Compose project name. Install `docker-compose.yml` and `docker-compose.release.yml` together. The overlay removes the build and uses `BOT_IMAGE`. Provision the [configuration](operations.md#configuration) in a host-only restricted `.env` file. Store panel keys and backup recovery material independently. Keep only the optional node import file in `secrets/`.
- Set `BOT_IMAGE=ghcr.io/<owner>/<repository>@sha256:<verified-digest>`. For private packages use a read-only [GHCR pull credential](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry) on the host. For example, with a protected secret source supplying `GHCR_READ_TOKEN` and `GHCR_USER`, run `printf '%s' "$GHCR_READ_TOKEN" | docker login ghcr.io -u "$GHCR_USER" --password-stdin`. Public packages can be pulled anonymously.
- Configure `DB_USER` and `DB_PASSWORD` as PostgreSQL initialization credentials. For this fresh-install example set `DB_NAME=vpn_bot`, `APP_DB_USER=vpn_app` and a separate random `APP_DB_PASSWORD`. The app needs DDL privileges and ownership of its own objects for migrations. Never give it the bootstrap superuser password.
- Use public DNS and HTTPS for `PUBLIC_BASE_URL`. Bind the proxy upstream to `127.0.0.1:8080` or the chosen `WEBHOOK_PORT`. Forward `GET /subscription/<token>`, `GET /connect/<token>` (see [device guide ingress](operations.md#device-guide-ingress)) and the enabled `POST /webhook/<provider>` routes. Strip any external base path before forwarding. Preserve signed webhook bytes and headers, limit bodies to 1 MiB, rate-limit requests, and disable caching and access logging of private paths. Restrict `/healthz` to internal monitoring. Keep PostgreSQL and administrative panels off the public ingress.

Use Bash in that directory. Keep this array for the rest of the session.

```bash
dc=(docker compose -p vpn-production -f docker-compose.yml -f docker-compose.release.yml)
"${dc[@]}" config --quiet
"${dc[@]}" pull bot
"${dc[@]}" up -d --wait postgres
"${dc[@]}" exec postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

For an empty database only, create the application login in that interactive session. Enter the configured application password at the prompt.

```sql
CREATE ROLE vpn_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
\password vpn_app
GRANT USAGE, CREATE ON SCHEMA public TO vpn_app;
\q
```

For an existing deployment retain its original project, volume, database and owner. Inspect ownership, history and backups before migrating. Switching roles alone does not transfer object ownership.

## Backup, deploy and verify

1. Record the current image digest, schema versions and key version. Stop the old poller. Make a backup on a protected encrypted filesystem, check its contents and rehearse a restore into a **new isolated database**. Schedule regular encrypted off-host backups and restore drills. PostgreSQL dumps include sensitive tokens. Provision roles separately on restore.

```bash
set -euo pipefail
umask 077
"${dc[@]}" stop bot
backup="vpn-$(date -u +%Y%m%dT%H%M%SZ).dump"
"${dc[@]}" exec -T postgres sh -c 'pg_dump -Fc -U "$POSTGRES_USER" -d "$POSTGRES_DB"' > "$backup"
"${dc[@]}" exec -T postgres pg_restore --list < "$backup" > /dev/null
# Run only against an empty, separately provisioned restore database.
pg_restore --exit-on-error --no-owner --role=vpn_app -d "$ISOLATED_RESTORE_DSN" "$backup"
```

2. Set the intended digest, validate Compose again and pull the bot. A failed migration stops the rollout. Follow [migration recovery](operations.md#migrations-and-recovery) for any error. If legacy server rows exist, run the [offline conversion](operations.md#upgrade-and-rotate) before normal startup.

```bash
"${dc[@]}" config --quiet
"${dc[@]}" pull bot
"${dc[@]}" run --rm bot -migrate-only
"${dc[@]}" up -d --no-build --wait bot
"${dc[@]}" ps
"${dc[@]}" logs --tail=80 bot
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/healthz
```

3. Expect 204. Check migration checksums, pending receipts and node retries. Test a private chat, a designated account's existing link and a real tunnel without recording tokens. Confirm one poller and verify proxy redaction. Avoid real charges in smoke tests.

## Rollback

Stop the bot. If schema and credential formats are compatible, restore the previous `BOT_IMAGE` digest and matching runtime configuration, pull and start with the same project and volume. Recheck readiness and access. An older image lacking migration 7 will reject the newer history and cannot read encrypted rows. Prefer a forward fix. If a database rollback is unavoidable, restore the matching pre-upgrade backup and keys into a separate database, reconcile payments and panel changes since the backup, and explicitly switch over only after verification. Never edit migration history or reset the volume to force a downgrade.
