# ADR-0003: In-sandbox OpenCode authentication

- Status: Superseded by ADR-0009 (CLI mechanism only; in-sandbox principle retained)
- Date: 2026-11-28
- Question: Q-04 from `SDD.md` §8
- Decision owner: Project owner
- Superseded by: [ADR-0009](0009-in-sandbox-auth-without-auth-command.md)

> **Historical record.** The `opodmancode auth` command described below was removed with the setup-era CLI. It is **not** available in v1. Only the in-sandbox credential principle remains active; login happens through OpenCode via the agent, `shell`, or `exec`. See ADR-0009.

## Context

OpenCode needs credentials for some models. Copying host credentials or mounting host config would break the security model: host credentials must not be shared implicitly, and config/logs must never contain plaintext secrets. Users still need a deliberate, understandable way to authenticate inside a persistent environment.

## Options considered

1. In-sandbox login only — *(historical option: the original proposal used `opodmancode auth` to print instructions and open a shell; that command was removed — see ADR-0009)* the user runs OpenCode's own login inside the container. Credentials stay in the persistent writable layer.
2. Prompt for an API key and inject it at launch — convenient, but requires careful secret handling in process arguments, environment, logs, and config.
3. Defer auth entirely — smallest scope, but leaves users without guided recovery when OpenCode reports it is not authenticated.

## Decision

v1 uses in-sandbox login only. *(Historical decision: the CLI provided an `auth` command that printed guidance and opened an interactive shell in the selected environment. That command was removed; the current mechanism is OpenCode's own login via the agent, `shell`, or `exec` — see ADR-0009.)* The user runs OpenCode's own login command inside that sandbox. Opodman Code never copies, mounts, prompts for, persists, or logs host credentials. Credentials written by OpenCode remain in that environment's persistent container state.

## Consequences

- No secret fields are added to config schemas.
- Launch behavior never injects tokens or credential env vars.
- *(Historical: auth guidance plus shell handoff was unit-testable; that CLI behavior was removed by ADR-0009.)* Real login is an integration concern owned by OpenCode.
- Users must repeat login per environment unless they deliberately migrate state under a tested migration path.
- The `auth` CLI command described in this record is no longer available; ADR-0009 is the active decision for the CLI mechanism.

## Links

- Requirement: R-09
- Design: §4.7, §4.8, DR-008
- Verification: U-10, I-06
