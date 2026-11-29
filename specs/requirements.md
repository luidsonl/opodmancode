# Requirements: Opodman Code v1

| Field | Value |
| --- | --- |
| Status | Draft — awaiting review |
| Role in SDD | **What / why** artifact. Design is in `SDD.md`; ordered work is in `tasks.md`. |

Requirements use EARS form: `WHEN <event/condition> THE SYSTEM SHALL <behavior>`. IDs match the traceability matrix in `SDD.md` §7. Implementation detail belongs in `SDD.md`, not here.

## Scope

A Go CLI that manages persistent, isolated development environments for AI coding agents. v1 supports OpenCode as the agent and Podman as the sandbox provider. An environment is independent of any language, framework, or repository.

**Out of scope:** Docker and other agents/providers as advertised options; full MCP management; automatic host credential sharing; disposable containers for normal execution; unrestricted image choice.

## Requirements

### R-01 — Modular core

- WHEN core code needs agent or sandbox behavior, THE SYSTEM SHALL interact through the `Agent` and `SandboxProvider` interfaces.
- WHEN a new agent or provider adapter is added, THE SYSTEM SHALL NOT require changes to environment lifecycle logic.
- WHEN an unsupported adapter identifier is configured, THE SYSTEM SHALL fail with a clear error instead of falling back.

Verified by U-04, U-05.

### R-02 — Persistent reusable environments

- WHEN an environment is used repeatedly, THE SYSTEM SHALL reuse the same persistent sandbox instead of creating a new one per command.
- WHEN an environment is stopped and started, THE SYSTEM SHALL preserve installed packages, agent configuration, user-installed tools, and writable filesystem state.
- WHEN an environment is created, THE SYSTEM SHALL assign it a unique stable id independent of its human-readable name.

Verified by U-02, I-01, I-02, I-03, I-10.

### R-03 — Security by default

- WHEN no explicit authorization exists, THE SYSTEM SHALL deny host filesystem access, host credential access, and unrestricted network access.
- WHEN an operation touches a container, THE SYSTEM SHALL manage only containers positively identified as owned by Opodman Code.
- WHEN a destructive operation is requested, THE SYSTEM SHALL require explicit user consent.

Verified by U-07, U-08, U-09, I-07, I-08, I-09, I-11; reviewed against OV-01.

### R-04 — First-run setup

- WHEN the application is run for the first time, THE SYSTEM SHALL guide the user through selecting an agent and a sandbox provider from supported options only.
- WHEN setup completes, THE SYSTEM SHALL verify dependencies and provider runtime, prepare the image/artifacts, install and configure the agent inside the sandbox, save global configuration, and print a summary.
- WHEN a required dependency is missing, THE SYSTEM SHALL provide installation guidance and SHALL NOT install host software silently.
- WHEN the user invokes `init`, THE SYSTEM SHALL make the setup wizard available again.

Verified by U-10, I-01.

### R-05 — CLI surface

- WHEN a user invokes a documented command in `SDD.md` §4.7, THE SYSTEM SHALL accept it in both interactive and non-interactive contexts.
- WHEN a command is invoked without `--env`, THE SYSTEM SHALL use the globally active environment.
- WHEN `--env` is supplied, THE SYSTEM SHALL use that environment for the command only.

Verified by U-10.

### R-06 — Active environment selection

- WHEN `env use NAME` is invoked for an existing environment, THE SYSTEM SHALL persist that selection globally.
- WHEN `env use NAME` is invoked, THE SYSTEM SHALL NOT create, start, stop, or restart any sandbox.
- WHEN the active environment no longer exists, THE SYSTEM SHALL display a clear error and request a new selection.
- WHEN the active environment is removed, THE SYSTEM SHALL require selecting another environment or explicitly clearing the selection.
- WHEN `--env` overrides selection, THE SYSTEM SHALL NOT mutate the global selection.

Verified by U-02, U-03.

### R-07 — SandboxProvider contract

- WHEN the core requests sandbox lifecycle work, THE SYSTEM SHALL expose create, start, stop, restart, remove, inspect, exec, shell, availability, and mount/network configuration through `SandboxProvider`.
- WHEN a provider cannot support an operation, THE SYSTEM SHALL report it explicitly rather than silently no-op.

Verified by U-04.

### R-08 — Podman adapter and ownership

- WHEN Podman is used, THE SYSTEM SHALL invoke its CLI through `os/exec`, prefer rootless operation, and verify availability before lifecycle actions.
- WHEN a managed container is created, THE SYSTEM SHALL label it with `app=opodmancode`, `managed-by=opodmancode`, `environment-id`, `environment-name`, and version.
- WHEN discovering containers, THE SYSTEM SHALL use labels and SHALL NOT stop, modify, or remove unrelated containers.

Verified by I-01…I-06, I-11.

### R-09 — Agent contract and OpenCode

- WHEN an agent is installed, THE SYSTEM SHALL install, configure, version-check, and launch it inside the sandbox, never on the host.
- WHEN OpenCode is launched, THE SYSTEM SHALL use the requested working directory and forward arguments and terminal I/O.
- WHEN authentication is configured, THE SYSTEM SHALL require a deliberate in-environment mechanism and SHALL NOT copy host credentials automatically.

Verified by I-06; authentication mechanism is recorded in ADR-0003 (in-sandbox login only).

### R-10 — Lifecycle flow

- WHEN an agent command runs, THE SYSTEM SHALL resolve env, load config, resolve adapters, verify provider, then create / start / reuse the sandbox, ensure the agent is ready, and execute.
- WHEN an agent command runs, THE SYSTEM SHALL NOT create a disposable container or use automatic container removal.

Verified by I-01, I-02, I-03.

### R-11 — Recreation and migration

- WHEN mount, image, or other immutable container configuration changes, THE SYSTEM SHALL require explicit consent before recreation.
- WHEN state preservation is claimed after recreation, THE SYSTEM SHALL prove it with a passing migration test.
- WHEN a destructive operation is declined by the user, THE SYSTEM SHALL leave the existing container and its state untouched.

Verified by I-12 and I-13.

### R-12 — Mount authorization

- WHEN a project directory is launched, THE SYSTEM SHALL canonicalize its absolute path and authorize it only for the active environment.
- WHEN the directory is not authorized, THE SYSTEM SHALL explain the situation and provide the `volumes add` command rather than mounting it.
- WHEN a path contains symlinks, parent traversal, overlaps, nonexistent components, or destination conflicts, THE SYSTEM SHALL reject it.
- WHEN an environment authorizes a directory, THE SYSTEM SHALL NOT authorize it in other environments automatically.
- WHEN sensitive host paths (home, SSH, cloud credentials, browser profiles, password stores) are considered, THE SYSTEM SHALL NOT mount them automatically.

Verified by U-07, U-08, I-07, I-08.

### R-13 — Network policy

- WHEN a user adds a rule, THE SYSTEM SHALL associate `{name, host, port, protocol}` with a single environment and support list/add/remove.
- WHEN outbound access, inbound port publishing, and container-to-container traffic are handled, THE SYSTEM SHALL keep them distinct and SHALL NOT use `-p` as outbound control.
- WHEN restrictions are advertised, THE SYSTEM SHALL enforce them with a real mechanism and verify them with connectivity tests.
- WHEN full filtering is not implemented, THE SYSTEM SHALL document the limitation explicitly.
- WHEN an MCP server uses STDIO, THE SYSTEM SHALL NOT require a network port rule; streamable HTTP and SSE SHALL require one.

Verified by U-09, I-09; mechanism is open question Q-01.

### R-21 — State volume storage

- WHEN an environment is created, THE SYSTEM SHALL allocate a labelled state volume mounted at `/state`.
- WHEN an agent or user tool is installed, THE SYSTEM SHALL store its binaries, configuration, credentials, caches, and tool prefixes on that volume and pass volume-backed `HOME`, `XDG_*`, and `PATH` to commands and shells.
- WHEN a declarative package manifest is configured, THE SYSTEM SHALL apply it idempotently through the agent adapter after container recreation.

Verified by U-12 and I-13; storage decision is recorded in ADR-0004.

### R-14 — Configuration and secrets

- WHEN configuration is loaded or written, THE SYSTEM SHALL validate version, identifiers, required fields, paths, ports, rules, and duplicate ids.
- WHEN configuration contains unknown fields, THE SYSTEM SHALL preserve them if discarding them could destroy future-version data.
- WHEN secrets are handled, THE SYSTEM SHALL NOT store tokens/keys/passwords in plaintext config or expose them in logs.

Verified by U-01 and code review.

### R-15 — Process execution

- WHEN invoking Podman or an agent, THE SYSTEM SHALL pass argv slices to `os/exec`, never build shell strings, and never use `sh -c`.
- WHEN a session is interactive, THE SYSTEM SHALL forward stdin/stdout/stderr and TTY and handle signals and context cancellation.
- WHEN a process fails, THE SYSTEM SHALL return a meaningful error.

Verified by I-04, I-05.

### R-16 — Registries and compatibility

- WHEN an identifier is resolved, THE SYSTEM SHALL use an agent registry and a sandbox provider registry.
- WHEN a combination is unsupported, THE SYSTEM SHALL reject it before creating or starting a sandbox.

Verified by U-04, U-05.

### R-17 — Errors and explicit behavior

- WHEN a precondition fails, THE SYSTEM SHALL emit an actionable error naming the failing dependency, environment, container, mount, or destination.
- WHEN ambiguity exists, THE SYSTEM SHALL ask or fail explicitly and SHALL NOT fall back to another environment, agent, or provider.

Verified by U-10 and failure-path review in `SDD.md` §4.8.

### R-18 — Verification strategy

- WHEN unit tests run, THE SYSTEM SHALL require no Podman installation.
- WHEN Podman integration tests run, THE SYSTEM SHALL gate them separately and cover persistence, reuse, mounts, ownership, and real network restrictions.

Verified by U-01…U-12 and I-01…I-13.

### R-19 — Selectable base images

- WHEN an environment is created, THE SYSTEM SHALL allow selecting a supported base image from the validated set defined in ADR-0002 (Debian default or Alpine in v1).
- WHEN an image is selected, THE SYSTEM SHALL validate it against the supported set and pin a concrete tag or digest.
- WHEN an agent is installed, THE SYSTEM SHALL handle distribution-specific package/runtime differences inside the agent adapter.
- WHEN an image changes on an existing environment, THE SYSTEM SHALL follow R-11.

Verified by U-06; supported set/default are recorded in ADR-0002.

### R-20 — Runtime detection

- WHEN provider availability is checked, THE SYSTEM SHALL detect Podman first.
- WHEN Docker is installed, THE SYSTEM SHALL detect and report it as an unsupported diagnostic only.
- WHEN Podman is missing, THE SYSTEM SHALL fail with actionable guidance and SHALL NOT silently fall back to Docker.

Verified by U-11.
