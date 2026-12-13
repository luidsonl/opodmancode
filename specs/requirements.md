# Requirements: Opodman Code v1

| Field | Value |
| --- | --- |
| Status | Accepted — directory launcher with active-provider isolation and configurable host clipboard forwarding |
| Role in SDD | **What / why** artifact. Design is in `SDD.md`; ordered work is in `tasks.md`. |

Requirements use EARS form: `WHEN <event/condition> THE SYSTEM SHALL <behavior>`. IDs match the traceability matrix in `SDD.md` §7. Implementation detail belongs in `SDD.md`, not here.

## Scope

A Go CLI that opens AI coding agents in persistent, isolated development environments. v1 supports OpenCode and Claude Code as agents and Podman or Docker as the sandbox provider. The global config selects one active provider; environments of the inactive provider remain stored but are not selectable. A canonical host directory is a **volume scope**: it may have several environments, each with its own persistent container. `opodmancode PATH` reopens the last-used active-provider environment for that directory or creates one on first use.

**Out of scope:** other agents/providers; disposable containers; host credential sharing; state volumes and container recreation; network policy, `ports`, or outbound enforcement; writing to or deleting files in the host project directory; reading the host clipboard, clipboard shims/daemons in the sandbox, or clipboard mounts (ADR-0012).

## Requirements

### R-01 — Modular core

- WHEN core code needs agent or sandbox behavior, THE SYSTEM SHALL interact through the `Agent` and `SandboxProvider` interfaces.
- WHEN a new agent or provider adapter is added, THE SYSTEM SHALL NOT require changes to environment lifecycle logic.
- WHEN an unsupported adapter identifier is configured, THE SYSTEM SHALL fail with a clear error instead of falling back.

Verified by U-04, U-05.

### R-02 — Persistent directory-scoped environments

- WHEN an environment is used repeatedly, THE SYSTEM SHALL reuse the same persistent container instead of creating one per command.
- WHEN an environment is rooted at a canonical directory, THE SYSTEM SHALL consider it available for that directory and every descendant directory.
- WHEN an environment is stopped and started, THE SYSTEM SHALL preserve its container writable layer, including installed agent files and user tools.
- WHEN an environment is created, THE SYSTEM SHALL assign it a unique stable id independent of its human-readable name.

Verified by U-02, U-13, U-15, I-01, I-02, I-03, I-10, I-13.

### R-03 — Security by default

- WHEN a directory is supplied to launch or create, THE SYSTEM SHALL treat that explicit path as authorization for that environment only.
- WHEN an operation touches a container, THE SYSTEM SHALL manage only containers positively identified as owned by Opodman Code.
- WHEN `env rm` is requested, THE SYSTEM SHALL require explicit confirmation and SHALL remove only the owned container and its environment config.
- THE SYSTEM SHALL NOT modify, create, or delete files in the host project directory.

Verified by U-07, U-08, U-13, I-07, I-08, I-11, I-14; v1 makes no network restriction claim (ADR-0005); reviewed against OV-01.

### R-04 — Creation-time configuration

- WHEN a new environment is needed and a TTY is present, THE SYSTEM SHALL prompt for agent, image, and network mode with global defaults pre-filled.
- WHEN creation flags are supplied, THE SYSTEM SHALL skip the corresponding prompts.
- WHEN no TTY is present, THE SYSTEM SHALL use global defaults without prompting.
- WHEN `--provider` differs from the active provider, THE SYSTEM SHALL fail explicitly before creating a container and SHALL NOT switch the active provider.
- WHEN no name is supplied, THE SYSTEM SHALL generate a unique adjective-plus-animal name and SHALL accept `--name` as an override.

Verified by U-10, U-13, U-14, U-16, U-18; storage decision is recorded in ADR-0006, ADR-0007, ADR-0008 and ADR-0010.

### R-05 — CLI surface

- WHEN a user invokes `opodmancode` without arguments, THE SYSTEM SHALL print help.
- WHEN a user invokes `opodmancode PATH` or `opodmancode .`, THE SYSTEM SHALL launch the agent in that directory.
- WHEN a user invokes a documented command, THE SYSTEM SHALL accept it in interactive and non-interactive forms.
- WHEN `--env` is supplied, THE SYSTEM SHALL use that environment for the command only.
- WHEN the global `stop_on_exit` setting is `on`, THE SYSTEM SHALL stop the owned environment sandbox after a launch, `shell`, or `exec` command exits.
- WHEN `env use NAME [PATH]` is invoked, THE SYSTEM SHALL change the environment used for that canonical directory and report the new selection.
- WHEN `env ls [PATH]` or its alias `env list [PATH]` is invoked, THE SYSTEM SHALL list active-provider environments covering that directory (or all active-provider environments when no path is given) and mark the one in use with a visible `current` indicator.
- WHEN `--env` is supplied to `env ls/list`, THE SYSTEM SHALL mark that override as `current` for the command only if it belongs to the active provider.
- WHEN `whoami [PATH]` is invoked, THE SYSTEM SHALL report the selected environment, its name, root directory, mapped workdir, selection source, and sandbox status.
- THE SYSTEM SHALL expose `env rm NAME...` and its alias `env remove NAME...` for explicit removal of one or more environments, asking the user to type `yes`; `--force` SHALL skip that prompt for non-interactive use.
- THE SYSTEM SHALL NOT register `init`, `setup`, `auth`, `completion`, `volumes`, `env recreate`, `env current`, or `ports`.

Verified by U-10, U-15, U-17, U-18; `ports` remains absent under ADR-0005.

### R-06 — Covering-directory environment selection

- WHEN a directory has environments, THE SYSTEM SHALL reopen the last-used active-provider environment for that directory unless an override is supplied.
- WHEN no environment is rooted at a directory but one covers an ancestor, THE SYSTEM SHALL select the active-provider environment from the deepest covering directory and map the target into `/workspace`.
- WHEN several active-provider environments cover the deepest scope and no default is stored, THE SYSTEM SHALL list the candidates, leave no `current` row, and require `env use NAME [PATH]` instead of guessing.
- WHEN `env use NAME [PATH]` is invoked, THE SYSTEM SHALL persist that choice as the last-used environment for the canonical directory, provided NAME covers it and belongs to the active provider.
- WHEN `env use NAME [PATH]` is invoked, THE SYSTEM SHALL NOT create, start, stop, or restart any sandbox.
- WHEN a launch selects an environment, THE SYSTEM SHALL record that choice as the last-used environment for the canonical target directory.
- WHEN `--env` overrides selection, THE SYSTEM SHALL NOT mutate the stored last-used pointer.
- WHEN a stored pointer or explicit name refers to an inactive-provider environment, THE SYSTEM SHALL report an actionable blocked-provider error and SHALL NOT silently select another environment.
- WHEN a stored pointer is stale, THE SYSTEM SHALL report an actionable error and SHALL NOT silently select another environment; `env ls/list` SHALL still print the available active-provider candidates before returning that error.
- WHEN no active-provider environment covers a directory, THE SYSTEM SHALL create one for that directory or report that clearly, and SHALL NOT fall back to an unrelated environment.
- WHEN covering environments are listed, THE SYSTEM SHALL mark the selected active-provider one as `current` without modifying the stored selection.

Verified by U-02, U-03, U-13, U-15, U-17, U-18; ADR-0008 records precedence and ADR-0010 records active-provider isolation.

### R-07 — SandboxProvider contract

- WHEN the core requests sandbox lifecycle work, THE SYSTEM SHALL expose create, start, stop, restart, remove, inspect, exec, shell, availability, mount, and network-mode configuration through `SandboxProvider`.
- WHEN a provider cannot support an operation, THE SYSTEM SHALL report it explicitly rather than silently no-op.
- WHEN a sandbox is attached or removed for an environment, THE SYSTEM SHALL verify every expected ownership label against that environment config; a mismatch SHALL be a distinct error and SHALL NOT be treated as an absent container or authorize removal.
- THE SYSTEM SHALL NOT expose a state-volume operation through the contract.

Verified by U-04; the contract has no network-rule field (ADR-0005).

### R-08 — Podman/Docker adapters and ownership

- WHEN Podman or Docker is used, THE SYSTEM SHALL invoke its CLI through `os/exec` and verify availability before lifecycle actions.
- WHEN a managed container is created, THE SYSTEM SHALL label it with `app=opodmancode`, `managed-by=opodmancode`, `environment-id`, `environment-name`, and version.
- WHEN the optional host network mode is selected, THE SYSTEM SHALL pass `--network host` at creation.
- WHEN discovering containers, THE SYSTEM SHALL use labels and SHALL NOT stop, modify, or remove unrelated containers.
- WHEN a labelled container's identity differs from the environment config, THE SYSTEM SHALL return an ownership mismatch error and SHALL NOT create, start, stop, or remove it.

Verified by U-12, U-16, U-19, I-01…I-06, I-11, I-12, I-14 and provider-gated Docker integration.

### R-09 — Agent contract and supported agents

- WHEN an agent is installed, THE SYSTEM SHALL install, configure, version-check, and launch it inside the sandbox, never on the host.
- WHEN a supported agent is launched, THE SYSTEM SHALL use the mounted working directory and forward arguments and terminal I/O.
- WHEN authentication is needed, THE SYSTEM SHALL use the agent's own login inside the sandbox, reached through the agent, `shell`, or `exec`, and SHALL NOT copy host credentials automatically.
- THE SYSTEM SHALL NOT register an `auth` command.

Verified by U-10 and I-06; ADR-0009 supersedes ADR-0003's CLI mechanism while retaining its in-sandbox principle.

### R-10 — Lifecycle flow

- WHEN an agent command runs, THE SYSTEM SHALL resolve the directory, resolve or create its environment, resolve adapters, verify provider, then create / start / reuse the sandbox, ensure the agent is ready, and execute.
- WHEN an agent command runs, THE SYSTEM SHALL NOT create a disposable container or use automatic container removal.

Verified by I-01, I-02, I-03, I-12.

### R-11 — Container-only removal and legacy isolation

- WHEN `env rm NAME...` or `env remove NAME...` is confirmed by typing `yes`, or invoked with `--force`, THE SYSTEM SHALL remove only each named environment's owned container and config and SHALL clear every stored pointer to each removed NAME.
- WHEN removal is declined or the confirmation cannot be read, THE SYSTEM SHALL leave the container, config, and pointers untouched and SHALL report how to use `--force` non-interactively.
- WHEN a legacy environment from the state-volume design exists, THE SYSTEM SHALL leave it untouched and SHALL NOT select it automatically.
- WHEN an immutable environment setting needs to change, THE SYSTEM SHALL require creating another environment instead of recreating the container.

Verified by U-13, U-17, I-14; ADR-0006 supersedes ADR-0004.

### R-12 — Directory mount

- WHEN an environment is created for a directory, THE SYSTEM SHALL resolve symlinks to a canonical absolute path and mount it at `/workspace` for that environment.
- WHEN a covered descendant is used, THE SYSTEM SHALL map it to `/workspace/<relative>` and SHALL reject a path that escapes the environment root.
- WHEN the path contains parent traversal, whether relative (`../repo`) or absolute (`/tmp/../etc`), or nonexistent components, THE SYSTEM SHALL reject it; the only supported mount destination is `/workspace`, so overlap and reserved-destination conflicts cannot arise.
- WHEN sensitive host paths (home root, SSH, cloud credentials, browser profiles, password stores) are supplied, THE SYSTEM SHALL reject them unless the user explicitly chooses that project directory.
- THE SYSTEM SHALL NOT provide `volumes add` guidance because there is no separate authorization step.

Verified by U-07, U-08, U-15, I-07, I-08.

### R-21 — Container-local persistence

- WHEN an environment is created, THE SYSTEM SHALL NOT allocate a state volume or mount `/state`.
- WHEN an agent or user tool is installed, THE SYSTEM SHALL store it in the container writable layer and pass normal `HOME`/`XDG_*`/`PATH` values to commands and shells.
- WHEN the environment is removed, THE SYSTEM SHALL discard container-local data and SHALL NOT claim it was preserved.

Verified by U-13, I-10, I-12; ADR-0006 supersedes ADR-0004.

### R-14 — Configuration and secrets

- WHEN configuration is loaded or written, THE SYSTEM SHALL validate version, identifiers, required fields, paths, mounts, network mode, duplicate ids, provider preference, and global defaults.
- WHEN configuration contains unknown fields, THE SYSTEM SHALL preserve them if discarding them could destroy future-version data.
- WHEN secrets are handled, THE SYSTEM SHALL NOT store tokens/keys/passwords in plaintext config or expose them in logs.

Verified by U-01, U-13, U-14 and code review; legacy `network` and `state_volume` fields are preserved but ignored.

### R-15 — Process execution

- WHEN invoking Podman, Docker, or an agent, THE SYSTEM SHALL pass argv slices to `os/exec`, never build shell strings, and never use `sh -c`.
- WHEN a session is interactive, THE SYSTEM SHALL forward stdin/stdout/stderr and TTY and handle signals and context cancellation.
- WHEN a process fails, THE SYSTEM SHALL return a meaningful error.

Verified by I-04, I-05.

### R-16 — Registries and compatibility

- WHEN an identifier is resolved, THE SYSTEM SHALL use an agent registry and a sandbox provider registry.
- WHEN a combination is unsupported, THE SYSTEM SHALL reject it before creating or starting a sandbox.

Verified by U-04, U-05.

### R-17 — Errors and explicit behavior

- WHEN a precondition fails, THE SYSTEM SHALL emit an actionable error naming the failing dependency, environment, container, directory, or command.
- WHEN ambiguity exists, THE SYSTEM SHALL ask or fail explicitly and SHALL NOT fall back to another environment, agent, or provider.

Verified by U-10, U-11, U-14 and failure-path review in `SDD.md` §4.8.

### R-18 — Verification strategy

- WHEN unit tests run, THE SYSTEM SHALL require no Podman or Docker installation.
- WHEN Podman integration tests run, THE SYSTEM SHALL gate them separately and cover persistence, reuse, directory mounts, ownership, network mode, and container-only removal.
- WHEN Docker integration tests run, THE SYSTEM SHALL gate them separately and cover the same core lifecycle/ownership guarantees for the Docker adapter.

Verified by U-01…U-08, U-10…U-21 and I-01…I-08, I-10…I-14 plus Docker-gated integration; no network restriction test is claimed (ADR-0005).

### R-19 — Selectable base images

- WHEN an environment is created, THE SYSTEM SHALL allow selecting a supported base image from the validated set defined in ADR-0002 (Debian default or Alpine in v1).
- WHEN an image is selected, THE SYSTEM SHALL validate it against the supported set and pin a concrete tag or digest.
- WHEN an agent is installed, THE SYSTEM SHALL handle distribution-specific package/runtime differences inside the agent adapter.

Verified by U-06; supported set/default are recorded in ADR-0002.

### R-20 — Runtime detection

- WHEN provider availability is checked, THE SYSTEM SHALL detect Podman and Docker and identify the active provider's runtime.
- WHEN the configured provider is `auto`, THE SYSTEM SHALL resolve Podman if its runtime is installed, else Docker if its runtime is installed, else fail with actionable guidance, and SHALL persist the resolved concrete provider.
- WHEN the active provider's runtime is missing, THE SYSTEM SHALL fail with actionable guidance and SHALL NOT fall back to the inactive runtime for ongoing operations.
- WHEN the inactive runtime is installed, THE SYSTEM SHALL report it as diagnostic only and SHALL NOT use it to satisfy the active provider.

Verified by U-11, U-14, U-18; ADR-0010 records active-provider isolation and ADR-0011 records auto resolution.

### R-22 — Global config defaults

- WHEN `config` is invoked, THE SYSTEM SHALL display global settings (active provider, clipboard, stop-on-exit) and environment defaults (agent, image, network, git identity).
- WHEN `config provider|clipboard|stop-on-exit` is invoked, THE SYSTEM SHALL update only that global setting.
- WHEN `config agent|image|network|git.user.name|git.user.email` is invoked, THE SYSTEM SHALL update only that environment default.
- WHEN `config provider podman|docker` is invoked, THE SYSTEM SHALL require that provider's runtime and SHALL reject the change before saving when it is missing.
- WHEN `config provider auto` is invoked, THE SYSTEM SHALL resolve and persist a concrete provider using Podman-then-Docker runtime availability and SHALL reject the change before saving when neither runtime is installed.
- WHEN a default is used for creation, THE SYSTEM SHALL validate it before creating a container.
- WHEN git identity is configured, THE SYSTEM SHALL install git and apply `user.name`/`user.email` inside the sandbox when the environment is ensured/created on supported images.

Verified by U-01, U-14, U-10, U-18, U-21; ADR-0007 records defaults, ADR-0010 records the active provider, ADR-0011 records auto resolution, and ADR-0013 records the clipboard setting.

### R-23 — Creation-time network mode

- WHEN an environment is created, THE SYSTEM SHALL select the active provider's default networking unless `--network host` is supplied.
- WHEN host networking is selected, THE SYSTEM SHALL pass it to the active provider at creation and record it in the environment config.
- WHEN network mode needs to change, THE SYSTEM SHALL require creating another environment.
- THE SYSTEM SHALL NOT introduce network rules, port commands, or outbound enforcement.

Verified by U-13, U-14, I-12, D-04; ADR-0005 and ADR-0006 record the scope.

### R-24 — Environment identity and metadata

- WHEN an environment is stored, THE SYSTEM SHALL record its name, stable id, canonical root directory, effective `/workspace` mount, and creation metadata (agent, provider, image, and network).
- WHEN a managed container is created, THE SYSTEM SHALL mirror the environment's name, id, directory, mount, and metadata as ownership/inspection labels.
- WHEN `env ls` or `whoami` is invoked, THE SYSTEM SHALL present the stored name and metadata without modifying it.

Verified by U-13, U-15, U-16, I-12; ADR-0008 records the naming and metadata model.

### R-25 — Host clipboard forwarding

- WHEN clipboard forwarding is enabled and a launched agent emits an OSC 52 clipboard sequence on its terminal output, THE SYSTEM SHALL decode the payload and write it to the host clipboard using a supported host clipboard tool.
- WHEN the host has no supported clipboard tool, THE SYSTEM SHALL pass the original terminal output through unchanged and SHALL NOT fail the launch.
- WHEN writing to the host clipboard fails, THE SYSTEM SHALL forward the original OSC 52 sequence unchanged.
- WHEN terminal output does not contain an OSC 52 clipboard sequence, THE SYSTEM SHALL forward it unchanged.
- WHEN an OSC 52 clear sequence is received, THE SYSTEM SHALL consume it without modifying the host clipboard.
- THE SYSTEM SHALL NOT read the host clipboard, install clipboard shims or daemons in the sandbox, add clipboard mounts, or persist or log clipboard payloads.

Verified by U-20; ADR-0012 records the host-side filter and the rejection of container-side shims. R-26 controls whether forwarding is enabled.

### R-26 — Clipboard forwarding setting

- THE SYSTEM SHALL persist a global clipboard-forwarding setting with values `on` and `off`, defaulting to `on` when unset.
- WHEN the setting is `off`, THE SYSTEM SHALL NOT intercept OSC 52 sequences and SHALL forward launch output unchanged.
- WHEN the setting is `on` and a supported host clipboard tool exists, THE SYSTEM SHALL forward OSC 52 writes as described in R-25.
- THE SYSTEM SHALL reject an unsupported clipboard value with an actionable error and leave the stored setting unchanged.
- WHEN the setting changes, THE SYSTEM SHALL apply it to subsequent launches without recreating environments, changing mounts, or modifying environment config.

Verified by U-21; ADR-0013 records the toggle and its relationship to ADR-0012.
