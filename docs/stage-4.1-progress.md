# Stage 4.1 implementation log

Baseline origin/main 5af15f1. The original Stage 4.0 report is preserved in 9622add.

## Approved scope

Crypto Pay stays behind the provider contract. F01 remains an unresolved commercial launch risk. No Stars. Platega is unscheduled. Keep historical grants and payments, both reconciliation layers, one Go process, PostgreSQL and one native 3x-ui master. Retire independent provisioning. Support explicit remote-only and combined policies without moving either staging host. Time-only, unlimited traffic, no device guarantee. No additional services or HA. Later stages cover the UX, physical isolation, automated encrypted off-site recovery (15-minute RPO, two-hour RTO subject to testing), production qualification and IP continuity. Never use live credentials in tests.

## Increment 1

F03/F08/F13/F14/F16. Removed fallback provisioning, first-inbound generation, independent Telegram registration and traffic display. Native policy checks explicit topology and approved destinations. Config and panel unit tests passed on Windows. The old independent service fixtures are being replaced with native PostgreSQL fixtures in increment 2. Application wiring and delivery storage are pending. No runtime release at this checkpoint.
