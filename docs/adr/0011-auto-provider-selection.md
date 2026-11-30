# ADR-0011: Auto provider selection resolves and persists a concrete provider

- Status: Accepted
- Date: 2026-11-30
- Question: Q-09 from SDD.md §8
- Decision owner: Project owner

## Context

ADR-0010 made the configured provider the global active provider and removed fallback. The default config value was `podman`, which made first use fail on hosts that have Docker installed but not Podman, even though Docker is a supported provider. Users want an `auto` option that picks Podman when available and Docker otherwise.

This is a lasting behavior change because it affects config defaults, provider selection, and runtime diagnostics.

## Options considered

1. **Resolve dynamically on every command** — `auto` stays in config and may resolve differently over time. Simple for fresh hosts, but makes the active provider ambiguous and can flip environment blocking as runtimes appear/disappear.
2. **Resolve and persist a concrete provider** — `auto` is accepted as input; resolution picks Podman if available, else Docker if available, else returns an actionable error. The resolved concrete provider (`podman` or `docker`) is saved to config. No ongoing fallback or dynamic switching.

## Decision

Use option 2. `auto` is accepted by `config provider auto` and as the initial default-resolution path. Resolution checks installed runtimes in Podman-then-Docker order and persists the first available concrete provider. If neither runtime is installed, the command fails with an actionable error and does not persist an unusable provider.

The stored `defaults.provider` remains concrete (`podman` or `docker`). ADR-0010 isolation rules still apply to that concrete active provider: inactive-provider environments remain stored but blocked from selection and operations, the inactive runtime is diagnostic only, and `--provider` mismatches are rejected.

## Consequences

- Fresh installs on Docker-only hosts default to Docker without manual config.
- Fresh installs on Podman hosts keep Podman as default.
- Config remains explicit after resolution; no hidden runtime flip on later commands.
- Users can rerun `config provider auto` to re-resolve and persist a concrete provider.
- Compliance: unit tests cover auto resolution and config persistence; CLI tests cover docker-only/podman-only resolution; CI smoke tests validate built CLI behavior.

## Links

- Requirements: R-04, R-17, R-20, R-22
- Design: SDD.md §4.7, §8 Q-09, §10.1
- Tasks: T-48
- Supersedes/refines: ADR-0010 (selection fallback at resolution time only; active-provider isolation unchanged)
