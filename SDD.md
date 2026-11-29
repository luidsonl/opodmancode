# Software Design Description: Opodman Code

> Design (**how**) artifact in the agentic SDD workflow. `specs/requirements.md` owns what/why; `specs/tasks.md` owns ordered work. Structure follows IEEE 1016/42010 concepts without claiming formal conformance. Record lasting choices as ADRs in `docs/adr/`.

## Document control

| Field | Value |
| --- | --- |
| Document ID | SDD-OC-001 |
| Design subject | Opodman Code CLI |
| Version | 0.8 |
| Status | Draft — pre-implementation |
| Date of issue | 2026-11-28 |
| Audience | Implementers, testers, maintainers, adapter authors, security reviewer |
| Scope | Whole system: v1 = Go CLI + OpenCode agent + Podman provider |
| Workflow role | Design artifact; requirements in `specs/requirements.md`, work order in `specs/tasks.md` |
| Out of scope | Docker and other agents/providers; full MCP management; host credential sharing |

### Revision history

| Version | Date | Change summary |
| --- | --- | --- |
| 0.1 | 2026-11-28 | Initial product/technical specification captured. |
| 0.2 | 2026-11-28 | Reorganised to IEEE 1016 viewpoint/view structure; added base-image selection, rationale, traceability, and acceptance criteria. |
| 0.3 | 2026-11-28 | Positioned as design artifact in the agentic spec-driven workflow; added requirements, tasks, and ADR artifacts. |
| 0.4 | 2026-11-28 | Removed duplicated metadata and planning tables; added OpenCode harness references. |
| 0.5 | 2026-11-28 | Closed Q-05 with ADR-0001: adapter-declared compatibility. |
| 0.6 | 2026-11-28 | Closed Q-03 with ADR-0002: Debian default plus Alpine. |
| 0.7 | 2026-11-28 | Added Podman-first runtime detection with Docker reported as unsupported. |
| 0.8 | 2026-11-28 | Closed Q-04 with ADR-0003: in-sandbox OpenCode login only. |

### Contents

1. [Identification and overview](#1-identification-and-overview)
2. [Design stakeholders and concerns](#2-design-stakeholders-and-concerns)
3. [Design viewpoints](#3-design-viewpoints)
4. [Design views](#4-design-views)
5. [Design rationale](#5-design-rationale)
6. [Design overlays](#6-design-overlays)
7. [Traceability to requirements](#7-traceability-to-requirements)
8. [Open questions and ADRs](#8-open-questions-and-adrs)
9. [Implementation plan](#9-implementation-plan)
10. [Acceptance criteria and verification](#10-acceptance-criteria-and-verification)
11. [Glossary and references](#11-glossary-and-references)

## 1. Identification and overview

### 1.1 Purpose and scope

This SDD describes how Opodman Code is designed to give AI coding agents persistent, isolated development environments. It is the baseline for implementation, verification, and maintenance. It covers the CLI, core packages, agent/provider adapters, configuration, security controls, and test strategy. It does **not** cover unreleased integrations or operational deployment of a hosted service.

Agent-facing rules are in `AGENTS.md`; OpenCode enforcement is in `opencode.json` and `.opencode/`; the user-facing entry point is `README.md`.

### 1.2 Design context and problem

The repository is greenfield. Developers run coding agents against host projects, but agents need host files and services while the host must stay protected. Containers provide the isolation boundary; a persistent container per environment preserves installed tools, agent state, and configuration across invocations.

The core must be a modular environment manager, not a wrapper around OpenCode or Podman. Agents and providers are selected by identifier and reached through interfaces, so a new adapter does not rewrite lifecycle logic. Environments are independent of any language, framework, or repository. Security claims must be enforceable: a config file listing allowed destinations is not a network boundary.

v1 supports **OpenCode + Podman** only. Any other combination needs a new adapter, a spec change, and new verification before it can be offered.

### 1.3 Goals and non-goals

**Goals**

1. One CLI for environment lifecycle, launch, shell, exec, mount authorization, and network rules.
2. Persistent environments with independently selected agent, provider, and base image.
3. Least-privilege defaults for filesystem, credentials, network, and container ownership.
4. New agents/providers added as adapters without changing core lifecycle logic.
5. Versioned, validated configuration and actionable errors.
6. Unit tests that do not require Podman.

**Non-goals (v1)**

- Docker, Claude Code, Codex, Hermes, or any unsupported combination shown as available.
- Disposable containers for normal execution; silent container recreation.
- Full MCP management, automatic host credential sharing, or unrestricted image choice.
- Advertising network isolation that is not enforced and connectivity-tested.

### 1.4 Design constraints (invariants)

1. Environments are not language/project profiles; no fixed agent↔provider pairing.
2. No provider commands or agent install logic in core packages.
3. No disposable containers for normal runs; no silent recreation; no loss of persistent state.
4. No automatic mount of unauthorized directories or sensitive host paths.
5. Config-only network rules are not a security boundary.
6. Never manage containers not positively identified as ours.
7. No unsupported integrations, no speculative abstractions, small interfaces.
8. Explicit behavior over implicit fallback; never silently switch env, agent, or provider.
9. Versioned config with migrations; preserve unknown fields when they could hold future data.
10. No plaintext secrets in config or logs.

### 1.5 Design languages and conventions

| Language / notation | Used for | Convention |
| --- | --- | --- |
| Mermaid flowchart | Context, composition, dependency views | Arrows point from caller to provider. |
| Mermaid sequenceDiagram | Interaction view | Actors left, external systems right. |
| Mermaid stateDiagram-v2 | State dynamics view | States PascalCase, events lower-case. |
| Go interface signatures | Logical and interface views | Conceptual contracts; implementations in adapters. |
| JSON | Information view | Versioned config files; no secrets. |
| Markdown tables | Decisions, traceability, acceptance | Stable IDs (`CMP-`, `IF-`, `ENT-`, `DR-`, `OV-`, `U-`, `I-`). |

## 2. Design stakeholders and concerns

### 2.1 Stakeholders

| ID | Stakeholder | Interest in the design |
| --- | --- | --- |
| DS-01 | Implementers | Component responsibilities, interfaces, extension points. |
| DS-02 | Testers | States, error paths, gated integration prerequisites. |
| DS-03 | Maintainers / future adapter authors | Dependency direction, impact of adding an agent or provider. |
| DS-04 | End user (developer) | CLI discoverability, persistence, actionable errors. |
| DS-05 | Security reviewer | Trust boundaries, mounts, credentials, network enforcement, container ownership. |
| DS-06 | Operator of the host | Rootless Podman, image storage, TTY, process signals. |

### 2.2 Design concerns

| ID | Concern | Raised by | Priority |
| --- | --- | --- | --- |
| DC-01 | What is the system boundary and which external entities does it use? | DS-01, DS-04, DS-05 | High |
| DC-02 | How is the software decomposed, and what does each part own? | DS-01, DS-03 | High |
| DC-03 | How do dependencies stay directed so new adapters are additive? | DS-03 | High |
| DC-04 | What is persisted, in what schema, and how is it validated/versioned? | DS-01, DS-04, DS-05 | High |
| DC-05 | How do environments and sandboxes move through lifecycle states? | DS-01, DS-02, DS-04 | High |
| DC-06 | Where are trust boundaries and how is least privilege enforced? | DS-05, DS-04 | High |
| DC-07 | How is the design verified without requiring Podman for unit tests? | DS-02 | High |
| DC-08 | What host resources and runtime prerequisites are required? | DS-06, DS-01 | Medium |
| DC-09 | How are errors made actionable and non-interactive use supported? | DS-04, DS-02 | Medium |

## 3. Design viewpoints

### 3.1 Selection

| Viewpoint | Concerns framed | Design elements | Notation | Selected | Rationale |
| --- | --- | --- | --- | --- | --- |
| Context | DC-01 | Actors, external entities, offered services | Flowchart, table | Yes | Establishes boundary before internals. |
| Composition | DC-02 | Components, modules, responsibilities | Flowchart, table | Yes | Shows where functionality lives. |
| Logical | DC-02, DC-03 | Interfaces, domain types, invariants | Go signatures, table | Yes | Contract for implementers and adapters. |
| Dependency | DC-03 | Depends-on relations, cycles | Matrix | Yes | Proves core does not import adapters. |
| Information | DC-04 | Entities, attributes, stores, validation | Table, JSON | Yes | Config is persistent and must be versioned. |
| Patterns | DC-02, DC-03 | Ports/adapters, registry, policy, consent gate | Table | Yes | Names the reuse mechanisms. |
| Interface | DC-01, DC-03, DC-09 | CLI, Go interfaces, files, Podman CLI, MCP | Table, command list | Yes | Binding contract for users and modules. |
| Interaction | DC-05 | Messages, scenarios, failure paths | Sequence diagram, flow text | Yes | Makes launch/mount/network flows reviewable. |
| State dynamics | DC-05 | States, events, guards, actions | State diagram, table | Yes | Persistence and selection rules are stateful. |
| Resource | DC-08 | Containers, images, mounts, TTY, signals | Table | Yes | Host/runtime prerequisites are non-trivial. |
| Algorithm | DC-02 | Procedural logic | Pseudocode | No | No non-obvious algorithm in v1. |
| Structure | DC-02 | Internal class structure | Class diagram | No | Covered by composition and logical views. |

### 3.2 Conventions

Each view in §4 states its governing viewpoint, concerns addressed, elements shown, and open issues. Element IDs are stable and referenced by §5–§7: `CMP-nn` components, `IF-nn` interfaces, `ENT-nn` entities, `DR-nn` rationale entries, `OV-nn` overlays, `U-nn`/`I-nn` tests. Known open issues are collected in §8.

## 4. Design views

### 4.1 Context view

Governs: Context viewpoint. Addresses: DC-01. The CLI is a black box to the developer; its boundary includes the core and adapters.

```mermaid
flowchart LR
  Dev[Developer] --> CLI["Opodman Code CLI"]
  CLI --> Podman["Podman CLI"]
  CLI --> FS["Host filesystem (authorized paths only)"]
  CLI --> Cfg["~/.config/opodmancode/"]
  CLI --> Img["Supported base images"]
  Podman --> Container[("Persistent container")]
  Container --> MCP["Authorized MCP/host services"]
```

External entities, offered services, and interface ids are listed in §4.7. Failure paths are handled in §4.8.

### 4.2 Composition view

Governs: Composition viewpoint. Addresses: DC-02.

```mermaid
flowchart TB
  CMP01["CMP-01 cmd (Cobra)"] --> CMP02["CMP-02 app resolver"]
  CMP01 --> CMP10["CMP-10 runtime detection"]
  CMP02 --> CMP03["CMP-03 environment"]
  CMP02 --> CMP04["CMP-04 config"]
  CMP02 --> CMP09["CMP-09 terminal"]
  CMP03 --> CMP05["CMP-05 volumes"]
  CMP03 --> CMP06["CMP-06 network"]
  CMP03 --> CMP07["CMP-07 agent registry + opencode"]
  CMP03 --> CMP08["CMP-08 sandbox registry + podman"]
  CMP07 --> IF02["IF-02 Sandbox interface"]
  CMP08 --> IF03["IF-03 SandboxProvider interface"]
  CMP08 --> CMP05
  CMP08 --> CMP06
  CMP08 --> CMP10
```

| ID | Component | Responsibility | Realised as |
| --- | --- | --- | --- |
| CMP-01 | CLI command layer | Parse Cobra commands/flags, render output, first-run wizard | `cmd/*.go` |
| CMP-02 | Application resolver | Resolve env, orchestrate lifecycle, apply `--env` override | `internal/app` |
| CMP-03 | Environment manager | Environment model, lifecycle, active selection rules | `internal/environment` |
| CMP-04 | Config store | Load/write/validate/migrate versioned JSON | `internal/config` |
| CMP-05 | Volume manager | Canonicalization, authorization, mount policy | `internal/volumes` |
| CMP-06 | Network manager | Per-environment rules and enforcement integration | `internal/network` |
| CMP-07 | Agent side | Registry, Agent interface, OpenCode adapter | `internal/agent`, `internal/agent/opencode` |
| CMP-08 | Sandbox side | Registry, SandboxProvider interface, Podman adapter | `internal/sandbox`, `internal/sandbox/podman` |
| CMP-09 | Terminal | TTY detection, stdio forwarding, signal handling | `internal/terminal` |
| CMP-10 | Runtime detection | Probe Podman first; report Docker as unsupported diagnostic | `internal/runtime` |

### 4.3 Logical view

Governs: Logical viewpoint. Addresses: DC-02, DC-03.

| Type | Kind | Purpose | Invariants |
| --- | --- | --- | --- |
| `Agent` | Interface | Install/configure/version/launch the selected agent in a sandbox | No OpenCode specifics in core. |
| `SandboxProvider` | Interface | Lifecycle, inspect, exec, shell, availability, owned state volumes | No Podman specifics in core. |
| `Sandbox` | Interface | Handle passed to an agent; executes inside a sandbox | Provided by provider adapter. |
| `Environment` | Entity | Binds id, name, agent, provider, image, mounts, rules, sandbox id, state | Not tied to language or project. |
| `Mount` | Value | Canonical host path, container target, `ro`/`rw`, environment id | Explicit per-env authorization; no symlink/traversal/overlap; targets under `/workspace`, never `/state`; attached at create with private SELinux relabelling. |
| `NetworkRule` | Value | name, host, port, protocol, environment id | Outbound only; not enforcement by itself. |
| `SandboxConfig` | Value | Image, labels, state volume, mounts, network | Immutable parts require recreation consent. |
| `AgentConfig` / `LaunchOptions` | Value | Agent version/config and launch arguments | Adapter-owned fields. |
| `ExecOptions` / `ShellOptions` | Value | Working directory, env, TTY, stdio | Context-aware; no shell strings. |
| `GlobalConfig` / `EnvironmentConfig` | Entities | Versioned persistent JSON | Validate on load and before write. |
| `Registry<T>` | Generic | Resolve identifier → adapter instance | Unsupported id fails explicitly. |

Conceptual contracts:

```go
type SandboxProvider interface {
    Name() string
    Capabilities() Capabilities
    CheckAvailability(ctx context.Context) error
    Create(ctx context.Context, config SandboxConfig) (Sandbox, error)
    Attach(ctx context.Context, id string) (Sandbox, error)
    Remove(ctx context.Context, id string) error
    EnsureVolume(ctx context.Context, name string, labels map[string]string) error
    RemoveVolume(ctx context.Context, name string) error
}

type Agent interface {
    Name() string
    CheckAvailability(ctx context.Context) error
    Install(ctx context.Context, sandbox Sandbox) error
    Configure(ctx context.Context, sandbox Sandbox, config AgentConfig) error
    Launch(ctx context.Context, sandbox Sandbox, options LaunchOptions) error
    Version(ctx context.Context, sandbox Sandbox) (string, error)
}
```

Registries are populated at the composition root: `agentRegistry.Register("opencode", opencode.New())`, `sandboxRegistry.Register("podman", podman.New())`. Capability checks (OS, runtime deps, writable config dir, TTY, network, privileges) live in adapters.

Compatibility is adapter-declared (ADR-0001): adapters declare which agent/provider/image combinations they support, and the registry validates a requested combination before lifecycle actions. Core owns the validation flow, not the facts. Unsupported combinations fail explicitly without fallback.

### 4.4 Dependency view

Governs: Dependency viewpoint. Addresses: DC-03. Row depends on column.

| Depends on | CMP-01 | CMP-02 | CMP-03 | CMP-04 | CMP-05 | CMP-06 | CMP-07 | CMP-08 | CMP-10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CMP-01 CLI | — | X | | | | | | | X |
| CMP-02 App | | — | X | X | | | X | X | |
| CMP-03 Environment | | | — | X | X | X | X | X | |
| CMP-04 Config | | | | — | | | | | |
| CMP-05 Volumes | | | | X | — | | | | |
| CMP-06 Network | | | | X | | — | | | |
| CMP-07 Agent / OpenCode | | | | | | | — | X (via `Sandbox`) | |
| CMP-08 Sandbox / Podman | | | | | X | X | | — | X |
| CMP-10 Runtime detection | | | | | | | | | — |

Cycles: none. Change impact: `IF-02`/`IF-03` changes touch the environment manager and both adapters; config schema changes require a migration and affect CMP-03/05/06. Core must not import `internal/agent/opencode` or `internal/sandbox/podman`; registration wires them in `cmd`.

### 4.5 Information view

Governs: Information viewpoint. Addresses: DC-04.

| ID | Entity | Key attributes | Store | Classification | Retention |
| --- | --- | --- | --- | --- | --- |
| ENT-01 | Global config | `version`, `default_environment` | `~/.config/opodmancode/config.json` | User config | Until changed by user |
| ENT-02 | Environment config | `id`, `name`, agent, sandbox/image, container name, state volume, mounts, network, state | `~/.config/opodmancode/environments/<name>.json` | User config | Until `env rm` |
| ENT-03 | Mount | canonical host, target, mode, environment id | Inside ENT-02 | Authorization record | With environment |
| ENT-04 | Network rule | name, host, port, protocol, environment id | Inside ENT-02 | Policy record | With environment |
| ENT-05 | Sandbox state | container id/name, labels, status | Podman runtime | Operational | With container |
| ENT-06 | Secrets | none stored | Not applicable | Must never be persisted in config or logs | — |
| ENT-07 | State volume | name, ownership labels, `/state` contents | Podman named volume | Persistent tool/agent state | Until `env rm` |

Global config:

```json
{ "version": 1, "default_environment": "development" }
```

Environment config:

```json
{
  "id": "stable-environment-id",
  "name": "development",
  "agent": { "type": "opencode", "version": "latest" },
  "sandbox": {
    "provider": "podman",
    "image": "localhost/opodmancode:latest",
    "container_name": "opodmancode-development"
  },
  "state_volume": "opodmancode-stable-environment-id-state",
  "packages": ["git", "jq"],
  "mounts": [
    { "host": "/home/user/projects/api", "target": "/workspace/api", "mode": "rw" }
  ],
  "network": {
    "policy": "restricted",
    "services": [
      { "name": "mcp-filesystem", "host": "host.containers.internal", "port": 3000, "protocol": "tcp" }
    ]
  }
}
```

Validation on load and before writes: unsupported agent/provider/image, missing fields, invalid paths/ports/rules, duplicate ids, version mismatches. Unknown fields are preserved when discarding them could destroy future-version data. Config is typed, versioned, and extensible with agent/provider-specific sections.

**State volume (ENT-07, ADR-0004):** every environment owns a labelled named volume mounted at `/state`. Agent binaries, configuration, credentials, caches, and user-installed tools live there; `HOME`, `XDG_*`, tool prefixes, and `PATH` point at volume-backed paths. The Podman adapter uses private relabelling (`:Z`) so state remains readable after recreation with a different SELinux MCS label. System packages from the declarative `packages` manifest are reapplied per container because they live in the image/writable layer, not on the volume. The container writable layer otherwise holds only the core image plus minimal bootstrap prerequisites. Immutable changes recreate the container with the same volume behind explicit consent.

**Network rules (ENT-04, CMP-06, Q-01 open):** `internal/network` validates `{name, host, port, protocol}` rules (simple names, safe hosts, valid port/protocol, unique names and destinations). `ports ls/add/rm` stores per-environment declarative policy and states explicitly that no enforcement is active. Podman `-p` remains inbound publishing and is never used as outbound control. Enforcement and MCP transport handling stay blocked on an ADR for Q-01 (T-18).

**Base images (ENT-02):** v1 supports `debian:12-slim` (default) and `alpine:3.20` (ADR-0002). Selection is a per-environment setting in setup and `env create --image alpine`. Keep an explicit supported set with pinned tags/digests; do not accept arbitrary image strings into core. Do not assume one libc, shell, or package manager: `apt`/`dpkg` and `apk`/musl handling belongs to the agent adapter. Changing an image follows §4.9 recreation rules.

### 4.6 Patterns use view

Governs: Patterns use viewpoint. Addresses: DC-02, DC-03.

| Pattern | Applied in | Purpose |
| --- | --- | --- |
| Ports and adapters | CMP-02/03 → CMP-07/08 | Keep core independent of OpenCode and Podman. |
| Registry + identifier resolution | CMP-07, CMP-08 | Resolve config identifiers to adapters; unsupported ids fail. |
| Policy object | CMP-05, CMP-06 | Mount authorization and network rules are explicit per-env policy. |
| Label-based ownership | CMP-08 | Positive identification of managed containers. |
| Consent gate for destructive operations | CMP-02/03/08 | Recreation/removal requires explicit user consent. |
| Context-aware process execution | CMP-08, CMP-09 | `os/exec` argv, stdio/TTY forwarding, signals. |

### 4.7 Interface view

Governs: Interface viewpoint. Addresses: DC-01, DC-03, DC-09.

| ID | Interface | Provider | Consumers | Operations | Errors / rules | Specification |
| --- | --- | --- | --- | --- | --- | --- |
| IF-01 | CLI | CMP-01 | DS-04 | Commands below | Actionable errors; non-interactive flags | §4.7 command list |
| IF-02 | `Sandbox` handle | CMP-08 | CMP-07 | Exec, shell, inspect | Context cancellation | §4.3 |
| IF-03 | `SandboxProvider` | CMP-08 | CMP-02/03 | Lifecycle, availability, inspect | Unsupported operation explicit | §4.3 |
| IF-04 | Config files | CMP-04 | CMP-02/03/05/06 | Load, validate, write, migrate | Validation errors, version mismatch | §4.5 |
| IF-05 | Podman CLI | External | CMP-08 | Lifecycle/exec argv, labels | Missing/unavailable Podman, exit codes | No `sh -c` |
| IF-06 | Host filesystem | External | CMP-05 | Bind mounts, path canonicalization | Unauthorized path, symlink escape | Explicit authorization |
| IF-07 | MCP / host services | External | CMP-06 | Outbound rules | Unauthorized destination | STDIO needs no port; HTTP/SSE do |
| IF-08 | Runtime detection | CMP-10 | CMP-01, CMP-08 | Probe Podman first, detect Docker | Missing Podman; Docker unsupported diagnostic | No fallback; argv only |

```bash
opodmancode init
opodmancode . | /path/to/project | --env development .
opodmancode shell [development]
opodmancode exec development -- node --version
opodmancode auth [development]
opodmancode version

opodmancode env ls | create NAME | start NAME | stop NAME | restart NAME \
  | inspect NAME | rm NAME | use NAME | current
opodmancode env recreate NAME [--image alpine] --yes
opodmancode env create development --agent opencode --provider podman --image alpine

opodmancode volumes ls [--env development]
opodmancode volumes add /path/to/project [--read-only] [--env development]
opodmancode volumes rm /path/to/project [--env development]

opodmancode ports ls [--env development]
opodmancode ports add --env development --name mcp-filesystem \
  --host host.containers.internal --port 3000 --protocol tcp
opodmancode ports rm --env development mcp-filesystem
```

Without `--env`, commands use the global active environment. First run and `init` run the wizard: choose agent/provider from *supported* options, verify dependencies and runtime, prepare image/artifacts, install and configure the agent inside the sandbox, create and save config, print a summary. Missing dependencies produce installation guidance; the wizard never silently installs host software.

### 4.8 Interaction view

Governs: Interaction viewpoint. Addresses: DC-05.

| Scenario | Trigger | Failure path |
| --- | --- | --- |
| Launch agent | `opodmancode .` / path / `--env` | Unauthorized cwd → explain + `volumes add`; no auto-mount. |
| Open shell / exec | `shell`, `exec` | Missing or stopped container → create/start per §4.9, or clear error; provider stderr is wrapped with environment and provider names. |
| Select environment | `env use NAME` | Missing env → clear error; no sandbox state change. |
| Authenticate agent | `auth [NAME]` | Missing env → clear error; guidance is adapter-owned and no host credential is copied, mounted, or injected (ADR-0003). |
| Authorize mount | `volumes add` | Symlink/traversal/overlap/destination conflict → reject. |
| Recreate sandbox | `env recreate NAME [--image IMAGE]` | Without `--yes`, print the plan (image, mounts, preserved `/state` + host bind data, lost writable-layer data) and leave the container untouched; with `--yes`, remove only the owned container and create it again with the same state volume. |
| Authorize destination | `ports add` | Invalid rule or unsupported combination → reject. |
| First-run setup | first invocation / `init` | Missing Podman → installation guidance; no host install. |

Launch sequence:

```mermaid
sequenceDiagram
  actor U as Developer
  participant C as CMP-01 CLI
  participant A as CMP-02 App
  participant E as CMP-03 Environment
  participant G as CMP-04 Config
  participant R as Registries
  participant AG as CMP-07 Agent
  participant SP as CMP-08 Sandbox
  participant P as IF-05 Podman CLI
  U->>C: launch / shell / exec [flags]
  C->>A: parsed command + --env override
  A->>G: resolve active environment
  G-->>A: config or error
  A->>R: resolve agent, provider, image
  R-->>A: adapters or unsupported error
  A->>SP: CheckAvailability + Inspect(id)
  alt sandbox absent
    A->>SP: Create(SandboxConfig with labels/mounts/network)
  else stopped
    A->>SP: Start(id)
  else running
    Note over SP: reuse existing container
  end
  A->>AG: Install/Configure if needed
  A->>AG: Launch/Exec/Shell
  AG->>SP: Exec/Shell via Sandbox
  SP->>P: argv via os/exec (no shell string)
  P-->>U: stdout/stderr/TTY
```

Mount authorization subflow: resolve cwd → absolute canonical path (reject symlink components and parent traversal, require existing directories) → check authorization for the selected environment → reuse the stored mount target as the launch working directory, or fail with the exact `volumes add PATH` command (including `--env` for overrides) without creating or starting a sandbox. `volumes ls/add/rm` only edit per-environment policy; they never restart or recreate a container, so a mount added after creation takes effect on the next deliberate recreation (§4.9, T-16). Validation covers relative paths, symlinks, parent traversal, nonexistent paths, overlapping host paths, destination conflicts, the reserved `/state` target, and sensitive host locations (home itself, SSH, cloud credentials, browser profiles, password stores). The Podman provider attaches authorized directories with private SELinux relabelling (`:Z`) so they are readable inside the container without changing host ownership.

Process execution rule: pass argv slices to `os/exec`; never build shell strings or use `sh -c`; forward stdin/stdout/stderr and TTY; use contexts; handle signals and termination; return meaningful errors.

### 4.9 State dynamics view

Governs: State dynamics viewpoint. Addresses: DC-05.

```mermaid
stateDiagram-v2
  [*] --> Absent
  Absent --> Stopped: provider OK + valid config + create
  Stopped --> Running: env start / launch
  Running --> Stopped: env stop
  Running --> Running: exec / launch (reuse)
  Stopped --> Absent: env rm (explicit)
  Running --> Absent: recreate (explicit consent + migration)
```

| Transition | Guard | Action |
| --- | --- | --- |
| Absent → Stopped | Provider available, config valid, supported combination | Create labelled persistent container; apply mounts/network. |
| Stopped → Running | `env start` or launch | Start existing container; no recreation. |
| Running → Running | Launch/exec/shell | Reuse; ensure agent installed/configured. |
| Running → Stopped | `env stop` | Stop container; writable layer preserved. |
| Any → Absent | `env rm` / explicit recreate | Remove only owned containers; consent for destructive change. |

Active environment selection is a separate state machine: `None → Selected` requires an existing env; `Selected → Other` via `env use` must not create/start/stop/restart sandboxes; removing the active env requires choosing another or explicitly clearing it; a stale active env is an error. `--env` is a per-command override and never mutates this state. No automatic switching or fallback.

Persistence: installed packages, agent installation/config, user tools, environment modifications, and writable container layer survive stop/start. Mounts, base image, and other immutable settings cannot change in place; `env recreate` is the single deliberate path for them. Per ADR-0004, recreation requires explicit `--yes` consent after showing a plan that reattaches the environment's labelled state volume at `/state`; `/state` and host bind data are preserved, while writable-layer data outside `/state` (including undeclared system packages) is listed as lost. Bootstrap prerequisites are recreated with the image. Declining or merely planning leaves the existing container running or stopped exactly as it was. Never claim state preservation without a passing test.

### 4.10 Resource view

Governs: Resource viewpoint. Addresses: DC-08.

| Resource | Requirement / budget | Notes |
| --- | --- | --- |
| Podman | Installed and operational; rootless preferred | Availability checked before lifecycle actions. |
| Containers | One managed persistent container per environment | No disposable containers for normal execution. |
| Images | Explicit supported set, pinned tags/digests | Host stores images; no arbitrary image strings in core. |
| Host filesystem | Only explicitly authorized canonical paths | Never home, SSH, cloud creds, browser profiles, password stores. |
| Network | Per-environment outbound rules; mechanism open (Q-01) | `-p` is inbound publishing, not outbound policy. |
| Terminal | TTY forwarding for interactive sessions | Signal handling and stdio forwarding required. |
| Secrets | None stored in config/logs | In-sandbox login only (ADR-0003); host credentials never copied or mounted. |

## 5. Design rationale

| ID | Decision | Options considered | Rationale / trade-off | Concerns | Views |
| --- | --- | --- | --- | --- | --- |
| DR-001 | Go + Cobra + stdlib + JSON | Python/Node CLI; heavier CLI framework; YAML or DB config | Few deps, testable core, sufficient v1 persistence; versioning must be explicit. | DC-02, DC-04 | 4.2, 4.5 |
| DR-002 | Podman CLI via `os/exec`, rootless preferred | Direct Podman API binding | Simple, no new dependency; trade-off is parsing CLI output and TTY care. | DC-01, DC-08 | 4.7, 4.8 |
| DR-003 | Interfaces + registries, no speculative adapters | Direct calls; monolithic wrapper | New adapters are additive; avoids wrapper architecture; small interfaces required. | DC-02, DC-03 | 4.3, 4.4 |
| DR-004 | One persistent container per environment | Disposable per command; one shared container | Preserves state and isolates envs; immutable config changes need migration. | DC-05, DC-08 | 4.9, 4.10 |
| DR-005 | Per-environment canonicalized mount authorization | Global allowlist; implicit cwd mount | Least privilege; prevents cross-env leakage and symlink bypass. | DC-06 | 4.8, OV-01 |
| DR-006 | Network rules require real enforcement | Config-only allowlist | Config is not a boundary; mechanism is an open question (§8). | DC-06 | 4.10, OV-01 |
| DR-007 | Explicit supported base images with pinned tags | Arbitrary user image strings | Reproducible envs; distro-specific logic stays in adapter. v1 set/default in ADR-0002. | DC-04, DC-08 | 4.5 |
| DR-008 | No plaintext secrets in config/logs | Store tokens for convenience | Prevents credential leakage; in-sandbox login only (ADR-0003). | DC-06 | 4.5, OV-01 |
| DR-009 | Consent + tested migration for recreation | Silent recreate on config change | Protects installed state and user data; adds explicit UX step. | DC-05 | 4.9 |
| DR-010 | Label-based ownership | Name matching; all containers | Prevents managing unrelated containers; labels must be checked positively. | DC-06 | 4.1, OV-01 |
| DR-011 | Adapter-declared compatibility | Static matrix in core; deferred checks | New adapters stay additive; unsupported combinations fail before sandbox creation. | DC-02, DC-03 | 4.3, ADR-0001 |
| DR-012 | Per-environment state volume at `/state` | Commit + recreate; no recreation; runtime mount injection | Cheap, verifiable recreation with all tools and agent state preserved; only volume-backed state is guaranteed. | DC-05, DC-08 | 4.5, 4.9, ADR-0004 |

Assumptions: Podman CLI remains available on target hosts; a single developer/user owns the config directory; v1 runs locally. If these fail, revisit DR-002, DR-007, and DR-010.

## 6. Design overlays

| ID | Overlay | Applies to | What it adds |
| --- | --- | --- | --- |
| OV-01 | Security zones / trust boundaries | 4.1, 4.2, 4.7, 4.10 | Marks where authorization, enforcement, and consent controls apply. |
| OV-02 | Ownership and consent | 4.2, 4.9, 4.10 | Marks resources that may only be managed when labelled/consented. |

| Component / resource | Zone | Controls at boundary |
| --- | --- | --- |
| CMP-01/02/03 CLI/core | Host, trusted | Validate config and arguments; no provider/agent specifics. |
| CMP-05 Volumes | Restricted host data | Canonicalization, environment-specific authorization, no sensitive paths. |
| CMP-06 Network | Restricted external access | Per-env rules, real enforcement, no inbound/outbound conflation. |
| CMP-08 / Podman runtime | Privileged boundary | Label check, rootless preference, consent for destructive ops. |
| Container + MCP services | Semi-trusted | No implicit host credentials; explicit network authorization. |
| Config directory | Sensitive | Validation, versioning, no secrets in files or logs. |

## 7. Traceability to requirements

| Requirement | Summary | Design elements | View | Verification |
| --- | --- | --- | --- | --- |
| R-01 | Modular core with agent/provider interfaces | CMP-02/03/07/08, IF-02, IF-03 | 4.2, 4.3 | U-04, U-05 |
| R-02 | Persistent, reusable environments | ENT-02, sandbox state machine | 4.5, 4.9 | I-01, I-02, I-03, I-10 |
| R-03 | Security by default, least privilege | OV-01, CMP-05/06, DR-005/006/008 | 4.5, 4.10 | U-07, U-08, U-09, I-07, I-08, I-09 |
| R-04 | First-run wizard and explicit `init` | IF-01, CMP-01 | 4.7, 4.8 | U-10 |
| R-05 | CLI commands for main/env/volumes/ports/version | IF-01 | 4.7 | U-10 |
| R-06 | Global active env; `--env` override; selection rules | ENT-01, state machine §4.9 | 4.5, 4.9 | U-02, U-03 |
| R-07 | SandboxProvider contract | IF-03 | 4.3, 4.7 | U-04 |
| R-08 | Podman adapter: CLI, labels, rootless, ownership | CMP-08, IF-05, OV-02 | 4.2, 4.10 | I-01…I-06, I-11 |
| R-09 | Agent contract; OpenCode installed in sandbox | IF-02, CMP-07, ADR-0003 | 4.3, 4.8 | I-06 |
| R-10 | Lifecycle flow; no disposable containers | §4.8 flow, §4.9 states | 4.8, 4.9 | I-01, I-02, I-03 |
| R-11 | Container recreation consent/migration | DR-009, DR-012, ADR-0004, §4.9 | 4.5, 4.9, OV-02 | U-12, I-12, I-13 |
| R-12 | Explicit mounts, canonicalization, per-env auth | CMP-05, ENT-03, IF-06 | 4.5, 4.8 | U-07, U-08, I-07, I-08 |
| R-13 | Network rules, enforcement, MCP transports | CMP-06, ENT-04, IF-07, DR-006 | 4.5, 4.10 | U-09, I-09 |
| R-14 | Versioned, validated config; no secrets | CMP-04, ENT-01/02/06 | 4.5 | U-01 |
| R-15 | `os/exec` argv, TTY, context, signals | IF-05, CMP-09, DR-002 | 4.8 | I-04, I-05 |
| R-16 | Registries and compatibility checks | CMP-07/08, DR-003, DR-011 | 4.3, 4.4 | U-04, U-05 |
| R-17 | Actionable errors; explicit behavior | IF-01, §4.8 failure paths | 4.7, 4.8 | U-10 |
| R-18 | Test strategy: unit w/o Podman, gated integration | §10 | 10 | U-01…U-10, I-01…I-12 |
| R-19 | Selectable base images | ENT-02, DR-007, ADR-0002 | 4.5 | U-06 |
| R-20 | Podman-first runtime detection; Docker diagnostic only | CMP-01/08/10, IF-08 | 4.2, 4.7 | U-11 |
| R-21 | State volume storage and package manifest | ENT-07, CMP-08, agent.StateEnv, agent.PackageInstaller | 4.5, 4.9, ADR-0004 | U-12, I-13 |

Untraced design elements: none. Unallocated requirements: none.

## 8. Open questions and ADRs

Each answered question moves into the affected section and is recorded as an ADR under `docs/adr/` (index and template: `docs/adr/README.md`) with context → options → decision → consequences. Until then, do not silently choose an answer.

| ID | Question | Owner (role) | Needed before | Status |
| --- | --- | --- | --- | --- |
| Q-01 | Which outbound enforcement mechanism ships in v1, and what limitation is documented if filtering is incomplete? | Security reviewer | Phase 6 | Open — explicitly deferred; no enforcement claims or T-18 work before an ADR |
| Q-02 | Which container recreation/migration strategy is reliable enough to automate? | Design owner | Phases 3/5 | Answered — ADR-0004 |
| Q-03 | Which base images are supported and which is the documented default? | Project owner | Phase 1 | Answered — ADR-0002 |
| Q-04 | How does a user configure agent authentication inside an environment without copying host credentials? | Project owner | Phase 4 | Answered — ADR-0003 |
| Q-05 | Are compatibility checks a static matrix or adapter-declared capabilities? | Project owner | Phase 1 | Answered — ADR-0001 |

## 9. Implementation plan

Implementation is incremental; do not implement all features at once. Phase order, task ids, dependencies, and done conditions are owned by `specs/tasks.md` and are not duplicated here. Design exit evidence is §10. An open question in §8 must be answered by an ADR before it is treated as decided.

## 10. Acceptance criteria and verification

### 10.1 Verification catalogue

Unit tests — no Podman required:

| ID | Test |
| --- | --- |
| U-01 | Config loading and validation, incl. version mismatch |
| U-02 | Environment resolution |
| U-03 | Active environment selection and `--env` override semantics |
| U-04 | Agent and sandbox provider registries |
| U-05 | Provider/agent/image compatibility checks |
| U-06 | Base image identifier validation |
| U-07 | Filesystem path canonicalization and symlink/traversal rejection |
| U-08 | Mount authorization |
| U-09 | Network policy validation |
| U-10 | CLI argument parsing, including wizard paths |
| U-11 | Runtime detection: Podman preferred, Docker reported unsupported, no fallback |
| U-12 | State volume config validation/migration, ownership, and consent plan |

Podman integration tests — separate and gated:

| ID | Test |
| --- | --- |
| I-01 | Create a persistent environment |
| I-02 | Start a stopped environment |
| I-03 | Reuse an already running environment |
| I-04 | Execute a command inside the environment |
| I-05 | Open an interactive shell |
| I-06 | Install an agent and verify persistence |
| I-07 | Mount an authorized directory |
| I-08 | Reject an unauthorized directory |
| I-09 | Apply and verify network restrictions (real connectivity) |
| I-10 | Stop/restart without losing persistent state |
| I-11 | Prevent operations on unrelated containers |
| I-12 | Handle recreation without silently losing data |
| I-13 | State volume survives recreation; writable-layer loss is reported; unrelated containers untouched |

### 10.2 Acceptance checklist for v1

- [ ] Go CLI with wizard; OpenCode and Podman are the only supported, advertised options. (U-10, I-01)
- [ ] Persistent, independently configured environments with active selection and per-command `--env`. (U-02, U-03, I-01…I-03)
- [ ] One reused managed container per environment; shell and exec work. (I-03, I-04, I-05, I-11)
- [ ] OpenCode installed/configured inside the sandbox and preserved across runs. (I-06, I-10)
- [ ] Agent tools, credentials, and user tools live on the per-environment state volume; recreation preserves them with consent. (U-12, I-13)
- [ ] Explicit, canonicalized, environment-specific mounts; unauthorized dirs rejected with guidance. (U-07, U-08, I-07, I-08)
- [ ] Per-environment network rules with documented, tested enforcement or explicit limitation. (U-09, I-09)
- [ ] Validated, versioned config; actionable errors; no plaintext secrets. (U-01, code review)
- [ ] Selectable supported base images with pinned tags. (U-06)
- [ ] Podman is detected first; Docker is reported as unsupported and never used as a fallback. (U-11)
- [ ] Unit tests accompany each task wherever behavior is testable without Podman, with justification for exceptions.
- [ ] Full unit suite without Podman and gated integration suite as specified above.
- [ ] GitHub Actions runs the unit suite on push/PR using `go-version-file: go.mod`; integration tests stay gated.
- [ ] Installation and usage documentation in `README.md`.

## 11. Glossary and references

| Term | Meaning in this document |
| --- | --- |
| Agent | Tool that runs inside an environment (OpenCode in v1); owns install/config/launch details. |
| Provider | Sandbox lifecycle implementation (Podman in v1). |
| Environment | Persistent workspace binding agent, provider, image, mounts, network rules, sandbox id. |
| Active environment | Global default used when `--env` is absent. |
| Mount authorization | Explicit, environment-specific permission to bind a canonical host path. |
| Network rule | Authorized outbound destination for one environment; not itself enforcement. |
| Overlay | Extra information (security, ownership) layered onto an existing view. |
| ADR | Architecture decision record: context, options, decision, consequences for a lasting choice. |

| ID | Reference |
| --- | --- |
| REF-01 | `AGENTS.md` — rules for OpenCode sessions in this repository. |
| REF-02 | `README.md` — user-facing project entry point. |
| REF-03 | `specs/requirements.md` — what/why artifact with EARS acceptance criteria. |
| REF-04 | `specs/tasks.md` — dependency-ordered implementation tasks. |
| REF-05 | `docs/adr/README.md` — append-only decision records index and template. |
| REF-06 | `opencode.json` and `.opencode/` — default agent, workflow commands, permission guards. |
| REF-07 | IEEE 1016-2009, *Software Design Descriptions* (Inactive-Reserved; structural concepts used, no conformance claim). |
| REF-08 | ISO/IEC/IEEE 42010:2022, *Architecture description* (stakeholder/concern/viewpoint/view concepts). |
