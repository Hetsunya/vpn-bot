# VPN bot roadmap

[Stage 3.2 staging evidence](docs/amsterdam-staging.md) records the working Frankfurt and Amsterdam subscription. Preserve both hosts, existing URLs, users, receipts and financial history. This roadmap describes changes to qualify before rollout.

| Stage | Outcome and exit criteria |
| --- | --- |
| 4.0 — Architecture Audit | Complete. [F01–F19 and decisions](docs/architecture-audit.md). |
| 4.1 — Critical Fixes and Native Architecture Simplification | Merged. [Implementation checkpoints](docs/stage-4.1-progress.md). One native master, durable holds, ordered delivery, settlement recovery, validated downloads, explicit location approvals. Staging upgrade rehearsed on a restored copy. |
| 4.1.1 — Staging Upgrade and Regression Validation | Partial. [Staging evidence and F01–F19](docs/stage-4.1.1-staging-validation.md). Investigate replica cleanup after replacement, reconcile 40 testnet reviews. |
| 4.1.2 — Panel Session Recovery Qualification | [Fix deployed](docs/stage-4.1.1-staging-validation.md#stage-412-panel-session-recovery). Live cookie-loss recovery and genuine 404 handling passed in an isolated client. Confirm uninterrupted deployed worker renewal through natural expiry. |
| 4.2 — Telegram UX and Connection Page | [Implemented for review](docs/telegram-ux.md). Russian state-aware menus, verified period progress, native copy fallback and an embedded device guide. Local fixtures only. |
| 4.2.1 — UX Staging Deployment | After review and approval, enable the restricted guide route and deploy the reviewed image. Check Telegram copy, app handoff, manual fallback, privacy and two-location feed continuity before wider rollout. |
| 4.3 — Control Plane Isolation | Qualify a remote-only master with synthetic clients, master loss, partitions and delayed revocations. Keep combined staging until migration. Decide placement from evidence. |
| 4.4 — Backup and Disaster Recovery | Encrypted off-site state and key recovery, integrity monitoring and fenced cold restore. Measure 15-minute RPO and two-hour RTO targets. Verify native rollback and identity continuity before considering physical schema removal. |
| 4.5 — Production Readiness | Resolve Telegram checkout policy, support and refunds. Reconcile restored ledgers, confirm provider contract in isolation, load-test queues, set alerts, verify TLS, logging, least privilege, secret rotation and boot recovery. |
| 5.0 — Production Infrastructure Migration | Require a tested continuity plan for the original literal IP, port, certificates, credentials and saved URLs. Rehearse cutover and rollback before approving a move. |
| 6.0 — Closed Beta | Limited enrollment after safety gates. Observe delivery lag, failed refreshes, payment exceptions, support and recovery drills. |
| 7.0 — Commercial Launch | Explicit owner approval after policy, recovery, security, reliability and continuity gates pass. |

Crypto Pay stays. Platega is an unscheduled future adapter. No Stars implementation is planned in this scope. The policy risk remains open. No hard device limits, distributed quotas, additional services, decentralization or HA are planned for launch.
