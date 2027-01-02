# VPN bot roadmap

[Stage 3.2 staging evidence](docs/amsterdam-staging.md) records the working Frankfurt and Amsterdam subscription. Preserve both hosts, existing URLs, users, receipts and financial history. This roadmap describes changes to qualify before rollout.

| Stage | Outcome and exit criteria |
| --- | --- |
| 4.0 — Architecture Audit | Complete. [F01–F19 and decisions](docs/architecture-audit.md). |
| 4.1 — Critical Fixes and Native Architecture Simplification | Merged. [Implementation checkpoints](docs/stage-4.1-progress.md). One native master, durable holds, ordered delivery, settlement recovery, validated downloads, explicit location approvals. Staging upgrade rehearsed on a restored copy. |
| 4.1.1 — Staging Upgrade and Regression Validation | Partial. [Staging evidence and F01–F19](docs/stage-4.1.1-staging-validation.md). Investigate replica cleanup after replacement, reconcile 40 testnet reviews. |
| 4.1.2 — Panel Session Recovery Qualification | [Fix deployed](docs/stage-4.1.1-staging-validation.md#stage-412-panel-session-recovery). Live cookie-loss recovery and genuine 404 handling passed in an isolated client. [Automatic login observed after six hours](docs/stage-4.3.md#natural-session-observation) with fresh snapshots and no restart. Exact rejection unlogged. |
| 4.2 — Telegram UX and Connection Page | PR #10 merged. [Screen and client guide](docs/telegram-ux.md). |
| 4.2.1 — UX Staging Deployment | Original [routing issue](docs/stage-4.2.2-validation.md) corrected on staging. Both HTTPS paths verified in 4.3. |
| 4.2.2 — UX Refinement, Happ Integration and Connection Reliability | PR #11 merged and verified release deployed. Device-side imports still require confirmation. |
| 4.3 — Control Plane Isolation and Infrastructure Hardening | [Combined staging verified](docs/stage-4.3.md). Remote-only qualified in fixtures. Candidate nginx template tested in CI only. Dedicated placement, boot persistence and live outage tests remain open. |
| 4.4 — Backup and Disaster Recovery | [Encrypted backup tooling and isolated drill](docs/stage-4.4.md). Independent storage, escrow, service activation, real recovery and measured 15-minute RPO / two-hour RTO remain approval and qualification gates. Keep historical schema until rollback and identity continuity are proven. |
| 4.5 — Production Readiness | Resolve Telegram checkout policy, support and refunds. Reconcile restored ledgers, confirm provider contract in isolation, load-test queues, set alerts, verify TLS, logging, least privilege, secret rotation and boot recovery. |
| 5.0 — Production Infrastructure Migration | Evaluate alternative networks against [reported connectivity limits](docs/stage-4.3.md#automated-checks-and-limits). Require a tested continuity plan for the original literal IP, port, certificates, credentials and saved URLs. Rehearse cutover and rollback before approving a move. |
| 6.0 — Closed Beta | Limited enrollment after safety gates. Observe delivery lag, failed refreshes, payment exceptions, support and recovery drills. |
| 7.0 — Commercial Launch | Explicit owner approval after policy, recovery, security, reliability and continuity gates pass. |

Crypto Pay stays. Platega is an unscheduled future adapter. No Stars implementation is planned in this scope. The policy risk remains open. No hard device limits, distributed quotas, additional services, decentralization or HA are planned for launch.
