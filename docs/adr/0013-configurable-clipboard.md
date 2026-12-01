# ADR-0013: Configurable host clipboard forwarding

- Status: Accepted
- Date: 2026-12-01
- Question: Q-11 from SDD.md §8
- Decision owner: Project owner
- Refines: ADR-0012

## Context

ADR-0012 forwards OSC 52 clipboard writes from the sandbox to the host clipboard unconditionally whenever a supported host tool exists. That is the right default, but it is not always desirable. Users may want to opt out for privacy, because the host terminal already handles OSC 52, because they are debugging terminal behavior, or because no clipboard tool should be invoked. A toggle must not require recreating existing environments, adding mounts, or changing the environment config.

## Options considered

1. **Per-launch flag or environment variable** — no persistence, easy to forget, and a flag on the root launcher conflicts with the directory-argument surface.
2. **Per-environment setting** — requires an environment config change and would make the same host-level preference differ between environments for no benefit.
3. **Global config setting with a `config` subcommand** — persists in the existing global config, applies to every launch, is additive to config v2, and requires no container or environment change.

## Decision

Use option 3. Global config v2 gains a top-level `clipboard` field with values `on` and `off`, defaulting to `on` when absent. `opodmancode config clipboard on|off` persists the value after validation. The default keeps backward compatibility with configs written before the field existed.

When the setting is `on`, `cmd` injects the ADR-0012 filter exactly as before. When it is `off`, no filter is injected, so OSC 52 sequences are forwarded to the terminal unchanged and the host clipboard is not written. The setting is read when the manager is built; it is not stored in environment config and does not affect the container.

## Consequences

- Existing environments are untouched; no container is recreated and no config version changes.
- `off` is non-destructive and reversible with `config clipboard on`; it never fails a launch.
- `off` means Opodman Code does not call a host clipboard tool, but a terminal that implements OSC 52 may still copy. The setting controls forwarding, not the terminal's own behavior.
- v1 has no per-environment override; the setting is global like the active provider.
- Compliance: unit tests cover config defaults, validation, persistence, the `config clipboard` command, and that the filter is injected only when enabled. No Podman or Docker is required.

## Links

- Requirements: R-25, R-26
- Design: SDD.md §3, §4.2, §4.5, §4.7, §4.8, §6, §7, §8 Q-11, §10.1 U-21
- Tasks: T-51
- Related: ADR-0012 (host-side OSC 52 forwarding), ADR-0007 (global config settings)
