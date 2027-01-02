# Stage 4.4 — Backup and disaster recovery

2 January 2027, UTC. Implementation and synthetic qualification are separate from live protection. **No independent storage, live backup service or measured operational RPO/RTO exists yet.** The current application is unchanged. See [backup operations](backup-and-recovery.md), [incident procedures](disaster-recovery-runbook.md) and [release rollback](staging-release.md).

## Read-only staging evidence

The development baseline was PR #12 at `33ad764df9ecc92927d37acefde0b01943bcf348`. At 08:26 Frankfurt had 52,148 MiB disk free and 1,279 MiB available RAM. Amsterdam had 54,875 MiB and 570 MiB respectively. Both hosts had active default-deny inbound UFW and boot enablement. PostgreSQL occupied 9,010,199 bytes. The existing non-superuser application login owned all 12 public tables and could export a read-only snapshot. Both hosts had the expected 3.13.5 binary, TLS and configuration files. No privileges were added.

At 14:24 the single Frankfurt release bot still ran `680aaeff30e1a40ca646fd0c0320395818e5551e` with its original 1 January 20:43:17 start and zero restarts. Only the original two Compose services were running. All three probes returned 204. Migration history remained at nine entries. The provisioned job had matching revisions and zero consecutive failures. The protected pre-cleanup comparison matched the original URL, token, UUID, email, private subscription ID, deadline, payments and application evidence. All 40 historical reviews remained open, including the 39 unmatched settlements and one attribution review.

The feed and guide returned HTTPS 200 with no-store. Exactly two approved VLESS destinations on 443 matched the UUID and native REALITY keys. Master bindings were 1 and 2. Amsterdam was online with Xray running and no configuration drift. Private comparisons of receiver identity, deadline and REALITY settings matched. Both native deletion and replica retirement queues were empty. Neither host had the new backup units or installation. No staging files were transferred, services restarted, credentials rotated, databases restored or infrastructure writers added.

## Measured isolated recovery

[Qualification job on 979b905](https://github.com/Hetsunya/vpn-bot/actions/runs/53310069606/job/165094996146) ran on a disposable Ubuntu runner with restic 0.16.4. One synthetic payer, one applied order, 40 synthetic review rows and two native bindings were used. Both encrypted repositories were local to the runner. The source database, fixture directories and readbacks were discarded before restore. The elapsed times below come from that single run, not averages.

| Synthetic operation | Bundle bytes | Encrypted repository bytes | Seconds |
| --- | ---: | ---: | ---: |
| Master with PostgreSQL, capture through verification | 584,148 | 35,371 | 3.086 |
| Receiver, capture through verification | 534,276 | 15,628 | 2.789 |
| Restore and validate both bundles | — | — | 2.783 |
| Start clean PostgreSQL and restore with row checks | — | — | 1.535 |
| Candidate start to application health | — | — | 0.137 |
| Rollback start to application health | — | — | 0.145 |
| Both restores through final HTTP and state checks, including panel starts | — | — | **7.888** |

Repository sizes include local repository files. Sparse synthetic data compresses well. These figures cannot size a real destination. Images and binaries were preloaded. Host provisioning, external transfers, key retrieval, provider reconciliation, human approvals, DNS and customer reconnection were outside the timer.

## Acceptance and evidence

| Criterion | Result and boundary |
| --- | --- |
| 1. State inventory | Current two-host paths and authorities documented. Recheck paths and escrow on host changes. |
| 2. Consistent encrypted captures | A shared PostgreSQL snapshot covered dump and proofs. SQLite online copies included committed WAL rows and excluded uncommitted writes. Independent restic repositories round-tripped both sets. No atomic snapshot across systems. |
| 3. Integrity and age | Checksums, required files, SQLite integrity, full repository reads, age limits and clock skew checked. An actual damaged encrypted pack failed verification. Upload errors are simulated. |
| 4. Schedule and retention | systemd verification and disposable restic retention passed. Ten-minute captures, five-minute age checks, weekly full checks. Optional daily forget keeps 48 hours plus 14 daily, 8 weekly and 6 monthly representatives. No prune or live activation. |
| 5. Restore | Fresh PostgreSQL 16, nine migrations and all twelve table fingerprints matched. Each 3x-ui 3.13.5 process opened a separate disposable copy and listened inside its own network namespace. The CI nginx template used recovered synthetic TLS files. |
| 6. Identity and transactions | The original paid record was checked read-only. Restored synthetic profiles used the same public token and client UUID. Native IDs, deadlines, memberships, REALITY fields and history matched. |
| 7. Idempotency | Duplicate provider invoice and application inserts with conflict handling added no rows. Exactly one grant application remained. The external provider was disabled. No actual settlement was replayed. |
| 8. Recovery conflicts | Clean copies agreed. A synthetic suspension and an external confirmation with no corresponding application raised identity, revision and payment conflicts. Reports never authorize repairs. |
| 9. Recovery procedures | The [runbook](disaster-recovery-runbook.md) covers PostgreSQL, panel, receiver, complete host and deployment loss. CI exercised offline components and safe retries. Real-network synchronization and tunnel recovery remain unqualified. |
| 10. Recovery objectives | Ten minutes between scheduled starts leaves less than five minutes for delay, capture and durable verification against the proposed 15-minute RPO. A missed run can exceed it. Two hours is a planning target. There is no defensible production time estimate yet. |
| 11. Automated checks | [CI](../.github/workflows/ci.yml) runs Go unit/race, PostgreSQL integration, vet, lint, dependency and image scans, deploy validation, nginx privacy, Compose, container smoke and disaster recovery. Consult the PR checks for the exact revision. |
| 12. Change control | Submitted from `feature/backup-disaster-recovery`. Merge requires owner approval. No automatic application deployment. |

### Same-schema rollback

The drill checked both GHCR digest references and OCI revision labels. The candidate ran migration preflight with matching proof, then the candidate and previous release ran sequentially against the same recovered database. Both served HTTP 200 on the feed and connection guide. The bot was isolated from the master and entered its normal retry state. Only retry scheduling, counters, diagnostic status and timestamps were allowed to differ. Other delivery fields and all other table proofs matched.

| Revision | GHCR SHA-256 digest |
| --- | --- |
| Candidate 33ad764 | `4fbbeddddffbb9775af09f49e4d25abaa0d38b6f4b3785984dc8b5e7c9f5e999` |
| Rollback and current staging 680aaef | `f1821c59a2ae9ee879a2cb7ba3f2a7b84f798973f8cb85b41283cfaede8ae389` |

## Remaining qualification

The synthetic drill verifies recovery mechanics. Panel starts were sequential, REALITY settings were fixtures, TLS used a self-signed test certificate and external providers were unreachable. No live tunnel, account recovery, real host firewall activation, native reattachment, service timer execution, external storage durability or full replacement host was tested. The staging public URL embeds an IP. Permanent loss of that address breaks existing URLs unless it can be retained or routed.

Before claiming operational protection, approve independent storage and protected deletion recovery, escrow each generation of the keys and credentials, test recovery from separate custody, approve service installation and sensitive transfer, then verify both schedules and external alerts. Require separate approval for retention. Rehearse a representative fenced recovery with original identities, external settlement evidence, post-snapshot holds and revocations, one writer, both node readbacks, real certificate and firewall checks and endpoint continuity. Record worst observed recovery age and total time before accepting either target. Keep the existing credential exposure and payment-policy decisions open.
