# ADR-0003: In-sandbox OpenCode authentication

- Status: Accepted
- Date: 2026-11-28
- Question: Q-04 from `SDD.md` §8
- Decision owner: Project owner

## Context

OpenCode needs credentials for some models. Copying host credentials or mounting host config would break the security model: host credentials must not be shared implicitly, and config/logs must never contain plaintext secrets. Users still need a deliberate, understandable way to authenticate inside a persistent environment.

## Options considered

1. In-sandbox login only — `opodmancode auth` prints instructions and opens a shell; the user runs OpenCode's own login inside the container. Credentials stay in the persistent writable layer.
2. Prompt for an API key and inject it at launch — convenient, but requires careful secret handling in process arguments, environment, logs, and config.
3. Defer auth entirely — smallest scope, but leaves users without guided recovery when OpenCode reports it is not authenticated.

## Decision

v1 uses in-sandbox login only. The CLI provides an `auth` command that prints guidance and opens an interactive shell in the selected environment. The user runs OpenCode's own login command inside that sandbox. Opodman Code never copies, mounts, prompts for, persists, or logs host credentials. Credentials written by OpenCode remain in that environment's persistent container state.

## Consequences

- No secret fields are added to config schemas.
- Launch behavior never injects tokens or credential env vars.
- Auth behavior is unit-testable as guidance plus shell handoff; real login is an integration concern owned by OpenCode.
- Users must repeat login per environment unless they deliberately migrate state under a tested migration path.

## Links

- Requirement: R-09
- Design: §4.7, §4.8, DR-008
- Verification: U-10, I-06
