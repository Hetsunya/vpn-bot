# Reporting a vulnerability

Use **Security → Report a vulnerability** on GitHub if private reporting is enabled. Otherwise contact a maintainer privately through a verified channel. Avoid public issues for security reports.

Provide the affected commit or image digest, environment, expected behavior, impact and minimal steps using synthetic accounts. Omit real Telegram IDs, tokens, invoice links, subscription URLs, panel addresses, keys, database dumps and unredacted logs.

If secrets have escaped, restrict access and revoke exposed credentials with the affected service. A panel encryption key change does not invalidate leaked logins, and replacing a URL does not revoke configurations already imported on devices. Review the [key recovery procedure](docs/operations.md#panel-credentials) and check panel-side access.
