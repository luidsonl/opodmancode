# ADR-0007: Global provider preference and creation defaults

- Status: Accepted
- Date: 2026-11-28
- Question: Q-06 from `SDD.md` §8
- Decision owner: Project owner

## Context

The old `init`/`setup` wizard wrote only a global active environment and printed agent/provider/image choices without persisting them. Creation choices were then stored per environment. The user wants a `config` command that can change a provider preference globally, without embedding that preference in every environment, and wants creation prompts to offer agent, image, and network options with sensible defaults.

v1 still has no Docker adapter. `AGENTS.md` and ADR-0001/ADR-0003 constrain v1 to OpenCode + Podman, and runtime detection reports Docker as unsupported. A stored preference must therefore not imply support.

## Options considered

1. **No global defaults** — every creation prompt starts from hardcoded values; no `config` command.
2. **Global preferences that execute immediately** — `config provider docker` would enable Docker before an adapter exists, violating the v1 scope and ownership guarantees.
3. **Global preference/defaults with validation at use** — `config` stores preferred provider, agent, and image; creation uses them as prompt defaults; an unsupported value fails with an actionable error when used.

## Decision

- `config` displays the effective global defaults and provider preference.
- `config provider podman|docker`, `config agent`, and `config image` update global defaults only. No environment stores a separate provider preference merely because it was created under a different global setting.
- The Podman default remains `podman`. Docker may be stored but is not available in v1: environment creation and launches fail with a clear “adapter not available” error until a Docker adapter, spec change, and verification exist.
- `env create` and first-use `opodmancode CAMINHO` use these defaults as prompt values. Flags (`--agent`, `--image`, `--network`, `--provider`) and `--name` override or skip prompts. With no TTY, defaults are used without prompting.
- Supported images remain `debian:12-slim` and `alpine:3.20` (ADR-0002). The supported agent remains OpenCode (ADR-0003).
- Network mode is chosen at environment creation: Podman default networking or optional `--network host`. It is immutable for that environment; no `ports` rules or enforcement are introduced (ADR-0005).

## Consequences

- Users can prepare defaults once without a first-run wizard; `init` and `setup` are removed.
- A stale Docker preference is visible in `config` and fails explicitly instead of silently falling back to Podman.
- Non-interactive use remains possible because flags skip prompts and no TTY means defaults.
- Configuration validation must cover provider preference, agent/image defaults, network mode, and per-directory last-used pointers.

## Links

- Requirements: R-04, R-05, R-14, R-19, R-20, R-22, R-23
- Design: `SDD.md` §4.5, §4.7, §4.8, §4.10, §8 Q-06
- Verification: U-01, U-06, U-10, U-13, U-14
