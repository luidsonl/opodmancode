# ADR-0009: In-sandbox authentication without an `auth` command

- Status: Accepted
- Date: 2026-11-28
- Question: Q-04 from `SDD.md` §8
- Decision owner: Project owner
- Supersedes: ADR-0003 (CLI mechanism only; the in-sandbox principle remains)

## Context

ADR-0003 established that OpenCode credentials stay inside the environment: Opodman Code never copies, mounts, prompts for, or logs host credentials. It also included an `opodmancode auth` command that printed guidance and opened a shell. ADR-0006 removed `auth` with the other setup-era commands when v1 became a direct directory launcher. The requirements, design, task history, and ADR index still treated ADR-0003's command as active, which is spec drift.

## Options considered

1. Restore `opodmancode auth` — keeps old guidance but reintroduces a removed CLI surface. Rejected by ADR-0006.
2. Document in-sandbox login through the agent itself or `shell`/`exec`, with no dedicated command — keeps the security property and the simplified CLI. Chosen.
3. Copy host OpenCode credentials into the container — convenient but violates the no-host-credential-sharing rule. Rejected.

## Decision

Authentication remains in-sandbox only. The user logs in through OpenCode inside the environment, reached by launching the agent or by running `opodmancode shell NAME` / `opodmancode exec NAME -- ...`. There is no `auth` command in v1. Credentials written by OpenCode remain in that environment's container writable layer; Opodman Code never injects tokens or credential environment variables and never writes secrets to config or logs.

ADR-0003 remains the source for the in-sandbox security principle. This ADR supersedes only its CLI mechanism.

## Consequences

- The CLI surface stays small: `auth` is absent and asserted as removed by U-10.
- Installation docs direct users to the agent's own login via `shell` or `exec`.
- Requirements, SDD, task history, and the ADR index must reference ADR-0009 for Q-04 and ADR-0003 only for the retained principle.
- Verification stays U-10 plus I-06 for persistence of the container-local state; no credential value is ever asserted in tests or logs.

## Links

- Requirements: R-05, R-09
- Design: §4.7, §4.10, DR-008
- Verification: U-10, I-06
- Supersedes: [ADR-0003](0003-in-sandbox-auth.md) (CLI mechanism only)
