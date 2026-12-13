# Software Design Description: Opodman Code

> Design (**how**) artifact in the agentic SDD workflow. `specs/requirements.md` owns what/why; `specs/tasks.md` owns ordered work. Structure follows IEEE 1016/42010 concepts without claiming formal conformance. Record lasting choices as ADRs in `docs/adr/`.

## Document control

| Field | Value |
| --- | --- |
| Document ID | SDD-OC-001 |
| Design subject | Opodman Code CLI |
| Version | 1.9 |
| Status | Accepted design for directory-scoped v1 with active-provider isolation and configurable host clipboard forwarding |
| Date of issue | 2026-12-01 |
| Audience | Implementers, testers, maintainers, adapter authors, security reviewer |
| Scope | Whole system: Go CLI + OpenCode agent + Podman/Docker providers |
| Workflow role | Design artifact; requirements in `specs/requirements.md`, work order in `specs/tasks.md` |
| Out of scope | Other agents/providers; state volumes; container recreation; host credential sharing; network policy/enforcement (ADR-0005); clipboard reads or sandbox clipboard shims (ADR-0012) |

### Revision history

| Version | Date | Change summary |
| --- | --- | --- |
| 0.1 | 2026-11-28 | Initial product/technical specification captured. |
| 0.2–0.8 | 2026-11-28 | Viewpoints, components, ADR-0001…ADR-0004, lifecycle and verification. |
| 0.9 | 2026-11-28 | Closed Q-01 with ADR-0005: removed v1 network policy, rules, `ports` commands, and enforcement. |
| 1.0 | 2026-11-28 | Closed Q-02 with ADR-0006 and Q-06 with ADR-0007: directory-scoped environments, no state volume, creation-time prompts/defaults, optional host networking, container-only removal. |
| 1.1 | 2026-11-28 | Closed ADR-0008: parent-directory coverage, nearest-scope selection, explicit per-directory defaults, `whoami`, animal names, and environment metadata/labels. |
| 1.2 | 2026-11-28 | Clarified `env use`, `env ls/list` with a `current` indicator, and `env rm/remove` aliases for discoverable directory-scoped selection and removal. |
| 1.3 | 2026-11-28 | Hardened ownership checks with per-environment labels and a distinct mismatch error; reject relative parent traversal; count path depth by components; honor `--env` in `env ls` and surface stale pointers. |
| 1.4 | 2026-11-28 | Added ADR-0009 to align auth specs with the already-removed `auth` command; login is in-sandbox via agent/`shell`/`exec`. |
| 1.5 | 2026-11-29 | `env rm/remove NAME` now asks for a typed `yes` confirmation; `--force` remains the non-interactive bypass. |
| 1.6 | 2026-11-30 | Closed the Docker scope question with ADR-0010: Docker is executable, the global active provider isolates other-provider environments, runtime checks require the active runtime, and `--provider` mismatches fail explicitly. |
| 1.7 | 2026-11-30 | ADR-0011: `config provider auto` resolves Podman if available else Docker, persists the concrete active provider, and fails actionably when neither runtime is installed. No ongoing runtime fallback. |
| 1.8 | 2026-12-01 | ADR-0012: host-side OSC 52 filtering forwards agent clipboard writes to the host clipboard; no sandbox shims, mounts, recreation, or clipboard reads. |
| 1.9 | 2026-12-01 | ADR-0013: clipboard forwarding is a persisted global setting (`on`/`off`, default `on`) controlled by `config clipboard`; disabling passes OSC 52 through without touching environments. |

## 1. Introduction

### 1.1 Product purpose

Opodman Code is a CLI that opens an AI coding agent inside a persistent, isolated container for a chosen host directory. It behaves like a thin launcher: `opodmancode PATH` opens the agent for that directory; if the directory has no environment yet, the CLI creates one.

### 1.2 Scope

v1 supports **OpenCode and Claude Code** with **Podman or Docker** as the sandbox provider. Global config selects one active provider (ADR-0010, ADR-0011); `auto` resolves Podman if available else Docker and persists the concrete provider. Environments of the inactive provider remain stored but are not selectable or operable until the user switches back.

Clipboard copy from a launched agent reaches the host clipboard through a host-side OSC 52 filter when the host has a supported clipboard tool and the global setting is `on` (ADR-0012, ADR-0013). `config clipboard off` disables forwarding and passes launch output through unchanged. This is one-way forwarding from the sandbox to the host; clipboard reads and sandbox clipboard shims are out of scope.

### 1.3 Goals and non-goals

**Goals**

1. One command opens the agent for a directory, creating the environment on first use.
2. One labelled, persistent container per environment; stop/start reuses it.
3. An environment covers its canonical directory and all descendants; a child directory can reuse a parent environment at the matching `/workspace` subpath.
4. Multiple environments may share a directory; `env use` changes the per-directory choice, `env ls/list` shows the candidates with a `current` indicator, and `whoami` reports the active choice.
5. Creation prompts offer agent, image, and network mode, with flags and global defaults for non-interactive use.
6. Least-privilege filesystem and container ownership; no host credential sharing; no network restriction claim.
7. Versioned, validated JSON configuration and actionable errors.
8. Unit tests that do not require Podman or Docker.
9. Agent clipboard copies reach the host clipboard when the host provides a supported clipboard tool and forwarding is enabled.

**Non-goals (v1)**

- Other agents/providers or speculative adapters.
- Named state volumes, `/state`, `env recreate`, or migration of legacy state.
- `init`, `setup`, `auth`, `completion`, `volumes`, or `ports` commands.
- Network rules, port management, or outbound enforcement claims (ADR-0005).
- Modifying or deleting files in the user's project directory.
- Reading the host clipboard, clipboard shims/daemons in the sandbox, or clipboard mounts (ADR-0012).

### 1.4 Design constraints (invariants)

1. Environments are scoped to a canonical host directory and cover its descendants; they are not tied to a language or framework.
2. Core packages depend on interfaces, never concrete adapters: `Agent`, `SandboxProvider`, and narrow core-declared interfaces such as `ClipboardFilter`.
3. No disposable containers; no silent recreation; no state-preservation claim.
4. The host directory is mounted at `/workspace`; the application never writes to or deletes host project files.
5. Manage only containers positively identified as ours by ownership labels.
6. v1 has no network rules or enforcement; active-provider default networking is the default (ADR-0005).
7. Unsupported combinations fail explicitly; no fallback to another env, agent, or provider.
8. Config is versioned and validated; unknown fields are preserved when they may hold future data.
9. No plaintext secrets in config or logs; authentication happens inside the sandbox through the agent, `shell`, or `exec`, with no `auth` command (ADR-0009).
10. `env rm` removes only the owned container and config.

### 1.5 Design languages and conventions

| Language / notation | Used for | Convention |
| --- | --- | --- |
| Mermaid flowchart | Context, composition, dependency views | Arrows point from caller to provider. |
| Mermaid sequenceDiagram | Interaction view | Actors left, external systems right. |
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
| DS-04 | End user (developer) | One-command launch, discoverability, actionable errors. |
| DS-05 | Security reviewer | Trust boundaries, directory mounts, credentials, container ownership. |
| DS-06 | Operator of the host | Rootless Podman or Docker, image storage, TTY, process signals, host networking. |

### 2.2 Design concerns

| ID | Concern | Raised by | Priority |
| --- | --- | --- | --- |
| DC-01 | What is the system boundary and which external entities does it use? | DS-01, DS-04, DS-05 | High |
| DC-02 | How is the software decomposed, and what does each part own? | DS-01, DS-03 | High |
| DC-03 | How do dependencies stay directed so new adapters are additive? | DS-03 | High |
| DC-04 | What is persisted, in what schema, and how is it validated/versioned? | DS-01, DS-04, DS-05 | High |
| DC-05 | How do environments and sandboxes move through lifecycle states? | DS-01, DS-02, DS-04 | High |
| DC-06 | Where are trust boundaries and how is least privilege enforced? | DS-05, DS-04 | High |
| DC-07 | How is the design verified without requiring Podman or Docker for unit tests? | DS-02 | High |
| DC-08 | What host resources and runtime prerequisites are required? | DS-06, DS-01 | Medium |
| DC-09 | How are creation prompts, flags, and errors made explicit? | DS-04, DS-02 | Medium |

## 3. Design viewpoints

### 3.1 Selection

| Viewpoint | Concerns framed | Design elements | Notation | Selected | Rationale |
| --- | --- | --- | --- | --- | --- |
| Context | DC-01 | Actors, external entities, offered services | Flowchart, table | Yes | Establishes boundary before internals. |
| Composition | DC-02 | Components, modules, responsibilities | Flowchart, table | Yes | Shows where functionality lives. |
| Logical | DC-02, DC-03 | Interfaces, domain types, invariants | Go signatures, table | Yes | Contract for implementers and adapters. |
| Dependency | DC-03 | Depends-on relations, cycles | Matrix | Yes | Proves core does not import adapters. |
| Information | DC-04 | Entities, attributes, stores, validation | Table, JSON | Yes | Config is persistent and versioned. |
| Patterns | DC-02, DC-03 | Ports/adapters, registry, directory scope, label ownership | Table | Yes | Names the reuse mechanisms. |
| Interface | DC-01, DC-03, DC-09 | CLI, Go interfaces, files, Podman CLI, MCP | Table, command list | Yes | Binding contract for users and modules. |
| Interaction | DC-05 | Messages, scenarios, failure paths | Sequence diagram, flow text | Yes | Makes launch and removal reviewable. |
| State dynamics | DC-05 | States, events, guards, actions | State table, flow text | Yes | Directory-scoped selection is stateful. |
| Resource | DC-08 | Containers, images, directory mounts, TTY, signals | Table | Yes | Host/runtime prerequisites are non-trivial. |
| Algorithm | DC-02 | Procedural logic | Pseudocode | No | No non-obvious algorithm in v1. |
| Structure | DC-02 | Internal class structure | Class diagram | No | Covered by composition and logical views. |

### 3.2 Conventions

Each view in §4 states its governing viewpoint, concerns addressed, elements shown, and open issues. Element IDs are stable and referenced by §5–§7: `CMP-nn` components, `IF-nn` interfaces, `ENT-nn` entities, `DR-nn` rationale entries, `OV-nn` overlays, `U-nn`/`I-nn` tests. Known questions are collected in §8.

## 4. Design views

### 4.1 Context view

Governs: Context viewpoint. Addresses: DC-01.

```mermaid
flowchart LR
  Dev[Developer] --> CLI["Opodman Code CLI"]
  CLI --> Runtime["Podman or Docker CLI"]
  CLI --> Dir["Canonical project directory"]
  CLI --> Cfg["~/.config/opodmancode/"]
  CLI --> Img["Supported base images"]
  CLI --> HostClip["Host clipboard tool"]
  Runtime --> Container[("Persistent container")]
  Container --> Workspace["/workspace bind mount"]
  Container --> MCP["Host services via provider networking"]
```

The CLI reads/writes its own config, asks the active provider to manage labelled containers, and passes the project directory as a bind mount. It never writes to the project directory itself. When clipboard forwarding is enabled, launch output is scanned for OSC 52 clipboard sequences and applied with the host clipboard tool; other output passes through (ADR-0012, ADR-0013).

### 4.2 Composition view

Governs: Composition viewpoint. Addresses: DC-02.

```mermaid
flowchart TB
  CMP01["CMP-01 cmd (Cobra)"] --> CMP02["CMP-02 app resolver"]
  CMP01 --> CMP10["CMP-10 runtime detection"]
  CMP01 --> CMP11["CMP-11 clipboard filter"]
  CMP02 --> CMP03["CMP-03 environment"]
  CMP02 --> CMP04["CMP-04 config"]
  CMP02 --> CMP09["CMP-09 terminal"]
  CMP03 --> CMP05["CMP-05 directory scope"]
  CMP03 --> CMP07["CMP-07 agent registry + opencode"]
  CMP03 --> CMP08["CMP-08 sandbox registry + podman/docker"]
  CMP03 --> CMP11
  CMP07 --> IF02["IF-02 Sandbox interface"]
  CMP08 --> IF03["IF-03 SandboxProvider interface"]
  CMP08 --> CMP05
  CMP08 --> CMP10
  CMP11 --> IF09["IF-09 Host clipboard tool"]
```

| ID | Component | Responsibility | Realised as |
| --- | --- | --- | --- |
| CMP-01 | CLI command layer | Parse commands/flags, render output, prompt on TTY, print help | `cmd/*.go` |
| CMP-02 | Application resolver | Resolve directory/env/defaults, orchestrate lifecycle, apply `--env` | `internal/app` |
| CMP-03 | Environment manager | Directory-scoped env model, create/list/use/remove | `internal/environment` |
| CMP-04 | Config store | Load/write/validate/version global and environment JSON | `internal/config`, `internal/environment` |
| CMP-05 | Directory scope | Canonicalize a project directory and produce the `/workspace` mount | `internal/volumes` |
| CMP-07 | Agent side | Registry, Agent interface, OpenCode adapter | `internal/agent`, `internal/agent/opencode` |
| CMP-08 | Sandbox side | Registry, SandboxProvider interface, Podman/Docker adapters | `internal/sandbox`, `internal/sandbox/podman`, `internal/sandbox/docker` |
| CMP-09 | Terminal | TTY detection, stdio forwarding, signal handling | `internal/terminal` |
| CMP-10 | Runtime detection | Probe Podman and Docker; require the active runtime and report the other as diagnostic | `internal/runtime` |
| CMP-11 | Clipboard filter | Scan launch output for OSC 52, apply payloads to the host clipboard when enabled, pass other output through | `internal/clipboard` |

### 4.3 Logical view

Governs: Logical viewpoint. Addresses: DC-02, DC-03.

| Type | Kind | Purpose | Invariants |
| --- | --- | --- | --- |
| `Agent` | Interface | Install/configure/version/launch the selected agent in a sandbox | No OpenCode specifics in core. |
| `SandboxProvider` | Interface | Lifecycle, inspect, exec, shell, availability, mount and network configuration | No provider specifics in core; no volume operations; attach/remove require expected ownership labels. |
| `Sandbox` | Interface | Handle passed to an agent; executes inside a sandbox | Provided by provider adapter. |
| `Environment` | Entity | Binds id, name, canonical directory, agent, provider, image, network mode, container name | Not tied to language or project type. |
| `Mount` | Value | Canonical host directory, target `/workspace`, `rw` | One per environment; no symlink/traversal/overlap; provider-applied private relabelling where supported. |
| `SandboxConfig` | Value | Image, labels, mount, network mode | Immutable parts chosen at creation; no state volume. |
| `AgentConfig` / `LaunchOptions` | Value | Agent version/config and launch arguments | Adapter-owned fields. |
| `ExecOptions` / `ShellOptions` | Value | Working directory, env, TTY, stdio | `/workspace` for the environment root or `/workspace/<relative>` for a covered descendant; no shell strings. |
| `GlobalConfig` / `EnvironmentConfig` | Entities | Versioned persistent JSON | Validate on load and before write; global settings include the active provider and clipboard toggle. |
| `Registry<T>` | Generic | Resolve identifier → adapter instance | Unsupported id fails explicitly. |
| `ClipboardFilter` | Interface | Wrap an agent's stdout with OSC 52 forwarding | One-way only; never reads the host clipboard; returns the original writer when unavailable or disabled. |

Conceptual contracts:

```go
type SandboxProvider interface {
    Name() string
    Capabilities() Capabilities
    CheckAvailability(ctx context.Context) error
    Create(ctx context.Context, config SandboxConfig) (Sandbox, error)
    Attach(ctx context.Context, id string, expectedLabels map[string]string) (Sandbox, error)
    Remove(ctx context.Context, id string, expectedLabels map[string]string) error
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

Registries are populated at the composition root. Capability checks live in adapters; v1 capability types declare agents, providers, and images; OpenCode declares both supported providers. Compatibility is adapter-declared (ADR-0001) and validated before lifecycle actions. Unsupported combinations fail without fallback.

### 4.4 Dependency view

Governs: Dependency viewpoint. Addresses: DC-03. Row depends on column.

| Depends on | CMP-01 | CMP-02 | CMP-03 | CMP-04 | CMP-05 | CMP-07 | CMP-08 | CMP-10 | CMP-11 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CMP-01 CLI | — | X | | | | | | X | X |
| CMP-02 App | | — | X | X | | X | X | | |
| CMP-03 Environment | | | — | X | X | X | X | | X (interface) |
| CMP-04 Config | | | | — | | | | | |
| CMP-05 Directory scope | | | | X | — | | | | |
| CMP-07 Agent / OpenCode | | | | | | — | X (via `Sandbox`) | | |
| CMP-08 Sandbox / Podman-Docker | | | | | X | | — | X | |
| CMP-10 Runtime detection | | | | | | | | — | |
| CMP-11 Clipboard filter | | | | | | | | | — |

Cycles: none. Core must not import adapter packages; registration happens in `cmd`. `internal/environment` depends only on the `ClipboardFilter` interface it declares; `cmd` injects `internal/clipboard` (ADR-0012).

### 4.5 Information view

Governs: Information viewpoint. Addresses: DC-04.

| ID | Entity | Key attributes | Store | Classification | Retention |
| --- | --- | --- | --- | --- | --- |
| ENT-01 | Global config | `version`, defaults, clipboard setting, directory→last-used map | `~/.config/opodmancode/config.json` | User config | Until changed by user |
| ENT-02 | Environment config | `id`, `name`, canonical directory, agent, provider, image, network mode, container name | `~/.config/opodmancode/environments/<name>.json` | User config | Until `env rm` |
| ENT-03 | Directory mount | canonical host, target `/workspace`, `rw` | Derived from ENT-02 | Authorization record | With environment |
| ENT-05 | Sandbox state | container id/name, labels, status | Active provider runtime | Operational | With container |
| ENT-06 | Secrets | none stored | Not applicable | Must never be persisted in config or logs | — |
| ENT-07 | Clipboard payload | OSC 52 text, transient in process memory | Not persisted; never logged | Sensitive user data | Duration of one clipboard write |

Global config (v2):

```json
{
  "version": 2,
  "defaults": {
    "provider": "podman",
    "agent": "opencode",
    "image": "debian:12-slim",
    "network": "default"
  },
  "clipboard": "on",
  "git": {
    "user_name": "Your Name",
    "user_email": "you@example.com"
  },
  "directory_environments": {
    "/home/user/projects/api": "curious_otter"
  }
}
```

Environment config (v3):

```json
{
  "version": 3,
  "id": "stable-environment-id",
  "name": "curious_otter",
  "directory": "/home/user/projects/api",
  "mount": { "host": "/home/user/projects/api", "target": "/workspace", "mode": "rw" },
  "agent": { "type": "opencode", "version": "latest" },
  "sandbox": {
    "provider": "podman|docker",
    "image": "debian:12-slim",
    "container_name": "opodmancode-curious_otter",
    "network": "default"
  }
}
```

Validation on load and before writes: supported agent/active provider/image/network mode, clipboard setting (`on`/`off`, defaulting to `on` when absent), canonical absolute directory, effective `/workspace` mount, missing fields, duplicate ids/names, version mismatches. Unknown fields are preserved when discarding them could destroy future-version data. Global v1 configs gain defaults and an empty directory map. Environment configs from the state-volume design are legacy and are skipped by listing/selection rather than silently migrated; the user is told to create a new environment. The environment config is the canonical record of the directory it can access, its name, and its creation metadata; the container mirrors those values as labels.

**Generated names (ADR-0008):** automatic names use a random adjective + animal pair (`curious_otter`, `brave_panda`) with collision checks. `--name` overrides generation. Names allow lowercase letters, digits, `_` and `-` so they are safe as config filenames and container-name suffixes.

**Persistence (ADR-0006, ADR-0009):** there is no named state volume and no `/state`. Agent binaries, configuration, credentials, caches, and user tools live in the container writable layer. Login is performed by OpenCode inside that layer; no CLI credential handling exists. Stop/start preserves them; `env rm` discards them. No preservation across recreation is claimed because recreation is not offered.

**Clipboard (ADR-0012, ADR-0013):** clipboard text is one-way and transient. When the global `clipboard` setting is `on`, the launch output filter decodes OSC 52 payloads in memory, writes them with the host clipboard tool, and discards them; when it is `off`, no filter is installed and the sequences pass through unchanged. Nothing is written to environment config, logs, the workspace, or the container, and the setting requires no environment change. The system never reads the host clipboard.

**Directory mount:** the canonical environment directory is the only host mount, bound read/write at `/workspace`. A descendant target directory maps to `/workspace/<relative>` and is rejected if it escapes the root. The app does not create, edit, or delete files in it. Host credentials, SSH, browser profiles, cloud credentials, and password stores are never implicitly mounted.

**Networking (ADR-0005, ADR-0007, ADR-0010):** v1 has no rule model, `ports` commands, or outbound enforcement. Network mode is chosen at creation: `default` uses the active provider's default networking; `host` passes `--network host`. In normal Podman setups, `host.containers.internal` reaches host services; `127.0.0.1` inside a container means the container itself. Container `-p` publishing remains inbound publishing and is never used as outbound control.

**Base images (ADR-0002):** v1 supports `debian:12-slim` (default) and `alpine:3.20`. Selection is an environment creation choice and a global default. Distro-specific install/config stays in the agent adapter.

### 4.6 Patterns use view

Governs: Patterns use viewpoint. Addresses: DC-02, DC-03.

| Pattern | Applied in | Purpose |
| --- | --- | --- |
| Ports and adapters | CMP-02/03 → CMP-07/08 | Keep core independent of OpenCode and the concrete providers. |
| Registry + identifier resolution | CMP-07, CMP-08 | Resolve config identifiers to adapters; unsupported ids fail. |
| Directory scope | CMP-01/03/05 | Canonical path is explicit authorization and last-used key. |
| Label-based ownership | CMP-08 | Positive identification of managed containers. |
| Consent gate for destructive operations | CMP-01/03/08 | `env rm` prompts for typed `yes`; `--force` skips the prompt for non-interactive use. |
| Context-aware process execution | CMP-08, CMP-09 | `os/exec` argv, stdio/TTY forwarding, signals. |
| Streaming terminal filter | CMP-11 | Decode OSC 52 in launch output without buffering unbounded data; pass everything else through. |

### 4.7 Interface view

Governs: Interface viewpoint. Addresses: DC-01, DC-03, DC-09.

| ID | Interface | Provider | Consumers | Operations | Errors / rules | Specification |
| --- | --- | --- | --- | --- | --- | --- |
| IF-01 | CLI | CMP-01 | DS-04 | Commands below | Help on no args; prompts on TTY; flags override | §4.7 command list |
| IF-02 | `Sandbox` handle | CMP-08 | CMP-07 | Exec, shell, inspect | Context cancellation | §4.3 |
| IF-03 | `SandboxProvider` | CMP-08 | CMP-02/03 | Lifecycle, availability, inspect | Unsupported operation explicit | §4.3 |
| IF-04 | Config files | CMP-04 | CMP-02/03/05 | Load, validate, write, migrate | Validation errors, version mismatch | §4.5 |
| IF-05 | Podman/Docker CLI | External | CMP-08 | Lifecycle/exec argv, labels, network mode | Missing/unavailable active runtime, exit codes | No `sh -c` |
| IF-06 | Host filesystem | External | CMP-05 | Canonical directory bind | Non-directory, symlink/traversal, sensitive path | Never write/delete host files |
| IF-08 | Runtime detection | CMP-10 | CMP-01, CMP-08 | Probe Podman and Docker | Missing active runtime; other runtime diagnostic only | No fallback; argv only |
| IF-09 | Host clipboard tool | External | CMP-11 | Write text on stdin | No supported tool, forwarding disabled, or write failure → pass sequence through | `wl-copy`/`xclip`/`xsel`/`clip.exe`/`pbcopy`; no reads |

```bash
opodmancode                                  # help
opodmancode PATH | .                      # open last-used/covering env or create then launch
opodmancode --env NAME PATH               # one-command override
opodmancode PATH [--name NAME] [--agent opencode] \
  [--image debian:12-slim|alpine:3.20] [--network default|host] \
  [--provider podman|docker]                 # flags skip creation prompts

opodmancode env create [PATH] [--name NAME] [--agent opencode] \
  [--image debian:12-slim|alpine:3.20] [--network default|host] \
  [--provider podman|docker]
opodmancode env ls [PATH]                 # active-provider envs, all or covering PATH; "current" marks the selection
opodmancode env list [PATH]               # alias of env ls
opodmancode env use NAME [PATH]           # change the environment used for PATH
opodmancode env inspect NAME
opodmancode env start NAME | stop NAME | restart NAME
opodmancode env rm NAME                    # prompt: type 'yes' to confirm removal
opodmancode env rm NAME --force            # non-interactive confirmation
opodmancode env remove NAME                # alias of env rm

opodmancode whoami [PATH]                 # current env, name, scope, status
opodmancode shell [NAME]
opodmancode exec [NAME] -- COMMAND [ARGS...]

opodmancode config                         # global settings + environment defaults
opodmancode config edit                     # interactive edit menu
opodmancode config provider auto|podman|docker
opodmancode config clipboard on|off
opodmancode config agent opencode
opodmancode config image debian:12-slim|alpine:3.20
opodmancode config network default|host
opodmancode config git.user.name "Your Name"
opodmancode config git.user.email you@example.com
opodmancode version
```

Without a path argument, directory commands use `$PWD`; `env ls/list` lists active-provider environments but marks the one used by `$PWD`. Without a name argument, `shell` and `exec` use the environment selected for that directory, including one inherited from a parent. `--provider` must match the active provider. Removed commands: `init`, `setup`, `auth`, `completion`, `volumes`, `env recreate`, `env current`, `ports`.

Clipboard forwarding is controlled by `config clipboard on|off` (ADR-0013). When enabled and the host has a supported clipboard tool, launching an agent wraps its stdout with the OSC 52 filter; when disabled or when no tool exists, output is untouched (ADR-0012).

### 4.8 Interaction view

Governs: Interaction viewpoint. Addresses: DC-05.

| Scenario | Trigger | Failure path |
| --- | --- | --- |
| Launch agent | `opodmancode PATH` | Invalid/sensitive path → clear error; no fallback; no host files changed. |
| Reuse parent env | no env at target, but one covers an ancestor | Deepest covering directory wins; target maps to `/workspace/<relative>`; selection is recorded for the target directory. Multiple envs at that scope with no default → list candidates and ask for `env use`. |
| First use of directory | no covering env | With TTY, prompt agent/image/network; create container; open agent. Without TTY, use defaults. Generated name is adjective + animal unless `--name` is supplied. |
| Open shell / exec | `shell`, `exec` | Missing/stopped container → clear error or start; workdir is `/workspace` or the mapped descendant; it always exists because the directory is mounted at creation. |
| Select environment | `env use NAME [PATH]` | Missing env or env that does not cover PATH → clear error; on success print the new selection; no sandbox state change. |
| List environments | `env ls/list [PATH]` | Show only active-provider envs; with a path, show only covering ones; without one, show all active-provider envs; `--env` marks that override as `current` when it is active-provider. Ambiguous lists have no `current` row and print guidance; a stale pointer is shown after the candidate list and returned as an error. |
| Report current env | `whoami [PATH]` | No covering env → clear error; otherwise print name, id, scope, mapped workdir, selection source, and status. |
| Remove environment | `env rm/remove NAME...` | Prompt asks for typed `yes`; declining leaves everything untouched. Confirmation (or `--force`) removes only each named owned container and config; clear every global pointer that referenced each removed NAME. |
| Switch active provider | `config provider auto|podman|docker` | `auto` resolves Podman if available else Docker and persists the concrete provider; explicit podman/docker require that runtime. The change is rejected before saving when no usable runtime is available. The other runtime is reported as diagnostic only. Inactive-provider envs stay stored but blocked. |
| Copy from agent | agent emits OSC 52 on launch output | No host clipboard tool → sequence passes through unchanged; host write failure → sequence passes through; forwarding disabled → sequence passes through; launch never fails because of clipboard forwarding. |
| Configure clipboard | `config clipboard on` or `config clipboard off` | Unsupported value → actionable error before saving; valid change persists without recreating environments or changing mounts. |

Launch sequence:

```mermaid
sequenceDiagram
  actor U as Developer
  participant C as CMP-01 CLI
  participant A as CMP-02 App
  participant E as CMP-03 Environment
  participant G as CMP-04 Config
  participant AG as CMP-07 Agent
  participant SP as CMP-08 Sandbox
  participant P as IF-05 Podman/Docker CLI
  U->>C: opodmancode PATH [flags]
  C->>A: resolve canonical directory and --env override
  A->>G: load defaults and directory→environment pointer
  alt no environment for directory
    C->>U: prompt agent/image/network when TTY
    A->>E: create environment and container config
    E->>SP: Create with labels, /workspace mount, network mode
    SP->>P: active-provider create ...
    A->>G: save environment config and pointer
  else existing environment
    A->>E: resolve last-used/override environment
    E->>SP: Attach and start if stopped
  end
  E->>AG: ensure installed/configured
  AG->>SP: Launch with mapped WorkingDir and filtered stdout (CMP-11)
  SP->>P: active-provider exec --workdir /workspace[/relative] ...
  CMP11-->>HostClip: write decoded OSC 52 text
```

Failure paths name the failing dependency, directory, environment, or container. No unowned container is ever attached, stopped, or removed. A container with generic ownership labels but different `environment-id`/`environment-name` returns `sandbox.ErrOwnershipMismatch`; core never treats that as an absent container and never falls back to creation or deletion.

### 4.9 State dynamics view

Governs: State dynamics viewpoint. Addresses: DC-05.

| From → To | Guard | Action |
| --- | --- | --- |
| Directory no env → env Stopped | Valid directory, chosen options, provider available | Create labelled persistent container with `/workspace` mount and network mode. |
| Stopped → Running | `env start`, launch, shell, or exec | Start existing container; no recreation. |
| Running → Running | Launch/exec/shell | Reuse; ensure agent ready. |
| Running → Stopped | `env stop` | Stop container; writable layer preserved. |
| Any → Absent | `env rm NAME...` + typed `yes` (or `--force`) | Remove only each named owned container and env config; clear pointers as needed. |

Directory selection is a separate state machine per canonical path and active provider: `None → Inherited` picks the deepest covering active-provider environment; `None → Selected` requires creating or explicitly choosing an environment; `Inherited → Selected` via `env use NAME [PATH]` or a successful launch updates only config; removing the selected env clears every pointer that referenced it. `--env` overrides selection for one command and never mutates the stored pointer. Legacy state-volume environments and inactive-provider environments are ignored for selection and never auto-selected.

Persistence: installed agent files, authentication state, caches, and user tools survive stop/start in the container writable layer. There is no recreation path and no claim that data survives container removal. Clipboard payloads are not part of any persisted state.

### 4.10 Resource view

Governs: Resource viewpoint. Addresses: DC-08.

| Resource | Requirement / budget | Notes |
| --- | --- | --- |
| Podman or Docker | The active runtime must be installed and operational; rootless Podman preferred | Availability checked before lifecycle actions; no fallback to the inactive runtime. |
| Containers | One managed persistent container per environment | No disposable containers; removal requires typed `yes` or `--force`. |
| Images | Explicit supported set, pinned tags/digests | `debian:12-slim` default, `alpine:3.20` alternative. |
| Host directory | Canonical existing directory, mounted at `/workspace` | Read/write in container; app never writes/deletes host files. |
| Network | Active-provider default networking or `--network host` at creation | No rules, ports, or enforcement (ADR-0005). |
| Terminal | TTY forwarding for interactive sessions | Signal handling and stdio forwarding required. |
| Host clipboard tool | Optional; one of `wl-copy`, `xclip`, `xsel`, `clip.exe`, or `pbcopy` | Best-effort; absence or failure never blocks launch (ADR-0012). |
| Secrets | None stored in config/logs | In-sandbox login only via agent/`shell`/`exec` (ADR-0009); no `auth` command; host credentials never copied or mounted. |

## 5. Design rationale

| ID | Decision | Options considered | Rationale / trade-off | Concerns | Views |
| --- | --- | --- | --- | --- | --- |
| DR-001 | Go + Cobra + stdlib + JSON | Python/Node CLI; heavier CLI framework; YAML or DB config | Few deps, testable core, explicit versioning. | DC-02, DC-04 | 4.2, 4.5 |
| DR-002 | Podman/Docker CLI via `os/exec`, rootless Podman preferred | Direct runtime API bindings | Simple, no new dependency; trade-off is output parsing and TTY care. | DC-01, DC-08 | 4.7, 4.8 |
| DR-003 | Interfaces + registries, no speculative adapters | Direct calls; monolithic wrapper | New supported adapters are additive; avoids wrapper architecture. | DC-02, DC-03 | 4.3, 4.4 |
| DR-004 | One persistent container per environment | Disposable per command; one shared container | Preserves state and isolates envs; settings fixed at creation. | DC-05, DC-08 | 4.9, 4.10 |
| DR-005 | Canonical directory as explicit mount | Separate `volumes` policy; implicit cwd mount | Simplifies first launch while keeping path explicit; no cross-env authorization. | DC-06 | 4.5, 4.8 |
| DR-006 | No network rules or enforcement in v1 | Config-only allowlist; firewall/proxy enforcement | Config is not a boundary; `-p` is inbound only; default networking documented. | DC-06 | 4.5, 4.10, OV-01 |
| DR-007 | Explicit supported base images with pinned tags | Arbitrary user image strings | Reproducible envs; distro logic stays in adapter. | DC-04, DC-08 | 4.5 |
| DR-008 | No plaintext secrets in config/logs; no auth command | Store tokens or restore `auth` for convenience | Prevents credential leakage; in-sandbox login via agent/`shell`/`exec` only (ADR-0009). | DC-06 | 4.5, 4.10, OV-01 |
| DR-009 | Container-only removal; no recreation | Consent-gated recreation; migration | Matches directory-scoped model; user data untouched; installed tools are lost with container removal. | DC-05 | 4.8, 4.9 |
| DR-010 | Label-based ownership | Name matching; all containers | Prevents managing unrelated containers. | DC-06 | 4.1, OV-01 |
| DR-011 | Adapter-declared compatibility | Static matrix in core; deferred checks | New adapters additive; unsupported combos fail early. | DC-02, DC-03 | 4.3, ADR-0001 |
| DR-012 | Container-local persistence, no state volume | Dedicated `/state` volume; commit + recreate | First launch is simple and no migration is needed; trade-off is losing tools with the container. Supersedes ADR-0004. | DC-05, DC-08 | 4.5, 4.9, ADR-0006 |
| DR-013 | Global defaults with an active provider | No defaults; mixed-provider selection | Prompts and scripts work; provider isolation is explicit and inactive-provider envs remain untouched. Supersedes the inert-Docker behavior in ADR-0007. | DC-04, DC-09 | 4.5, 4.7, ADR-0007, ADR-0010 |
| DR-014 | Nearest covering directory + explicit per-directory default | Exact-directory only; newest-created wins | Reuses parent mounts safely, maps descendants into `/workspace`, and reports ambiguity instead of guessing. | DC-05, DC-09 | 4.5, 4.8, 4.9, ADR-0008 |
| DR-015 | Discoverable selection with `current` marker and plain aliases | Terse `*` marker; `env ls`/`env rm` only | Users can see which environment a directory uses, choose another explicitly, and discover removal without guessing command names. | DC-05, DC-09 | 4.7, 4.8, U-17 |
| DR-016 | Global active provider with blocked other-provider envs | Mixed selection; environment conversion | Isolation is predictable and preserves both runtimes' containers; users switch providers to manage them. Auto resolves and persists concrete (ADR-0011), not ongoing fallback. | DC-03, DC-05, DC-08 | 4.8, 4.9, ADR-0010, ADR-0011 |
| DR-017 | Host-side OSC 52 filter for clipboard forwarding | Container shims; workspace file bridge; terminal-only OSC 52 | OpenCode emits OSC 52 and never calls native clipboard tools, and existing containers cannot gain mounts; filtering the launch stream is the only approach that works without recreation. One-way and best-effort. | DC-04, DC-06 | 4.1, 4.2, 4.7, 4.8, ADR-0012 |
| DR-018 | Configurable clipboard forwarding with a global `on`/`off` setting | Always-on filter; per-launch flag; per-environment setting | Users can opt out without recreating environments or changing mounts; the default stays `on`, so existing behavior is preserved. | DC-04, DC-06 | 4.2, 4.5, 4.7, 4.8, ADR-0013 |

Assumptions: at least one supported runtime CLI remains available on the target host and the configured active runtime is installed; one developer owns the config directory; v1 runs locally. If these fail, revisit DR-002, DR-007, DR-010, and DR-016.

## 6. Design overlays

| ID | Overlay | Applies to | What it adds |
| --- | --- | --- | --- |
| OV-01 | Security zones / trust boundaries | 4.1, 4.2, 4.7, 4.10 | Marks where authorization, ownership, and consent controls apply. |
| OV-02 | Ownership and deletion boundary | 4.2, 4.8, 4.9, 4.10 | Marks resources that may only be managed when labelled and what `env rm` may delete. |

| Component / resource | Zone | Controls at boundary |
| --- | --- | --- |
| CMP-01/02/03 CLI/core | Host, trusted | Validate config, directory, and arguments; no provider/agent specifics. |
| CMP-05 Directory scope | Restricted host data | Canonicalization; no writes/deletes to the project directory. |
| CMP-08 / active provider runtime | Privileged boundary | Label check; active-runtime check; rootless preference for Podman; typed `yes` or `--force` for removal. |
| Container + MCP services | Semi-trusted | No implicit host credentials; default network access with no restriction claim (ADR-0005). |
| Config directory | Sensitive | Validation, versioning, no secrets in files or logs. |

## 7. Traceability to requirements

| Requirement | Summary | Design elements | View | Verification |
| --- | --- | --- | --- | --- |
| R-01 | Modular core with agent/provider interfaces | CMP-02/03/07/08, IF-02, IF-03 | 4.2, 4.3 | U-04, U-05 |
| R-02 | Persistent directory-scoped environments | ENT-02, §4.9 state table | 4.5, 4.9 | U-02, U-13, I-01, I-02, I-03, I-10 |
| R-03 | Security by default, container-only deletion | OV-01, CMP-05, DR-005/009/010, ADR-0006 | 4.5, 4.8, 4.10 | U-07, U-08, U-13, I-07, I-08, I-11, I-14 |
| R-04 | Creation-time configuration and prompts | IF-01, CMP-01, ENT-01, ADR-0006/0007/0010 | 4.5, 4.7, 4.8 | U-10, U-13, U-14, U-18 |
| R-05 | CLI surface, `use`/`ls`/`rm` aliases, removed commands | IF-01, ADR-0005/0006/0007/0010 | 4.7 | U-10, U-17, U-18 |
| R-06 | Active-provider covering-directory selection and `current` indicator | ENT-01, §4.9 selection state, DR-014/016 | 4.5, 4.9 | U-02, U-03, U-13, U-15, U-17, U-18 |
| R-07 | SandboxProvider contract without volumes; ownership-aware attach/remove | IF-03, ADR-0005/0006 | 4.3, 4.7 | U-04, U-12 |
| R-08 | Podman/Docker adapters: CLI, labels, ownership mismatch safety, network mode | CMP-08, IF-05, OV-02 | 4.2, 4.10 | U-12, U-16, U-19, I-01…I-06, I-11, I-12, I-14, D-01…D-05 |
| R-09 | Agent contract; OpenCode installed in sandbox; in-sandbox login without `auth` | IF-02, CMP-07, ADR-0009 | 4.3, 4.8, 4.10 | U-10, I-06 |
| R-10 | Lifecycle flow; no disposable containers | §4.8 flow, §4.9 states | 4.8, 4.9 | I-01, I-02, I-03, I-12 |
| R-11 | Container-only removal; legacy ignored | DR-009, ADR-0006, §4.8/4.9 | 4.8, 4.9, OV-02 | U-13, U-17, I-14 |
| R-12 | Canonical directory mount and descendant mapping; no `volumes` command | CMP-05, ENT-03, IF-06, DR-014 | 4.5, 4.8 | U-07, U-08, U-15, I-07, I-08 |
| R-21 | Container-local persistence; no state volume | DR-012, ADR-0006 | 4.5, 4.9 | U-13, I-10, I-12 |
| R-14 | Versioned, validated config; no secrets | CMP-04, ENT-01/02/06, ADR-0007 | 4.5 | U-01, U-13, U-14 |
| R-15 | `os/exec` argv, TTY, context, signals | IF-05, CMP-09, DR-002 | 4.8 | I-04, I-05 |
| R-16 | Registries and compatibility checks | CMP-07/08, DR-003, DR-011 | 4.3, 4.4 | U-04, U-05, U-19 |
| R-17 | Actionable errors; explicit behavior | IF-01, §4.8 failure paths, DR-016 | 4.7, 4.8 | U-10, U-11, U-14, U-18 |
| R-18 | Test strategy: unit w/o runtimes, gated integration | §10 | 10 | U-01…U-08, U-10…U-21, I-01…I-08, I-10…I-14, D-01…D-05 |
| R-19 | Selectable base images | ENT-02, DR-007, ADR-0002 | 4.5 | U-06 |
| R-20 | Active-runtime detection; auto resolution persists concrete; inactive runtime diagnostic only | CMP-01/08/10, IF-08, ADR-0010/0011 | 4.2, 4.7 | U-11, U-14, U-18 |
| R-22 | Global settings and environment defaults via `config` | ENT-01, IF-01, DR-013, ADR-0007/0010/0011/0013 | 4.5, 4.7 | U-01, U-10, U-14, U-18, U-21 |
| R-23 | Creation-time network mode | ENT-02, IF-03/05, DR-006, ADR-0005/0007/0010 | 4.5, 4.7, 4.10 | U-13, U-14, I-12, D-04 |
| R-24 | Environment name, directory, and metadata record mirrored on the container | ENT-02, IF-03/05, DR-014, ADR-0008 | 4.5, 4.7 | U-13, U-15, U-16, I-12 |
| R-25 | Host clipboard forwarding from agent OSC 52 output | ENT-07, CMP-11, IF-09, DR-017, ADR-0012 | 4.1, 4.2, 4.5, 4.7, 4.8, 4.10 | U-20 |
| R-26 | Configurable clipboard forwarding setting | ENT-01, CMP-11, IF-09, DR-018, ADR-0013 | 4.2, 4.5, 4.7, 4.8 | U-21 |

Untraced design elements: none. Unallocated requirements: none.

## 8. Open questions and ADRs

Each answered question moves into the affected section and is recorded as an ADR under `docs/adr/` (index and template: `docs/adr/README.md`) with context → options → decision → consequences. Until then, do not silently choose an answer.

| ID | Question | Owner (role) | Needed before | Status |
| --- | --- | --- | --- | --- |
| Q-01 | Which outbound enforcement mechanism ships in v1, and what limitation is documented if filtering is incomplete? | Project owner | Phase 6 | Answered — ADR-0005: no v1 rules, ports commands, or enforcement; active-provider default networking documented |
| Q-02 | Which container persistence/migration strategy is reliable enough to automate? | Project owner | Phase 8 | Answered — ADR-0006 supersedes ADR-0004: directory-scoped envs, no state volume, container-only removal, no recreation |
| Q-03 | Which base images are supported and which is the documented default? | Project owner | Phase 1 | Answered — ADR-0002 |
| Q-04 | How does a user configure agent authentication without copying host credentials? | Project owner | Phase 4 | Answered — ADR-0009 supersedes ADR-0003's CLI mechanism; in-sandbox via agent/`shell`/`exec`, no `auth` command |
| Q-05 | Are compatibility checks a static matrix or adapter-declared capabilities? | Project owner | Phase 1 | Answered — ADR-0001 |
| Q-06 | How are provider preference and creation defaults configured globally? | Project owner | Phase 8 | Answered — ADR-0007: `config` stores defaults; refined by ADR-0010 so the stored provider is the active provider |
| Q-07 | How should child directories select an environment and how should it be named? | Project owner | Phase 8 | Answered — ADR-0008 (refines Q-02/Q-06): nearest covering directory, explicit per-directory default, `whoami`, animal names, metadata in env config mirrored on labels |
| Q-08 | How should Docker be executed and how should environments of different providers be isolated? | Project owner | Phase 13 | Answered — ADR-0010: Docker is executable, global active provider blocks other-provider selection, active runtime required, no ongoing fallback, `--provider` mismatch rejected |
| Q-09 | How should a default provider be chosen when the configured default runtime is unavailable? | Project owner | Phase 14 | Answered — ADR-0011: `auto` resolves Podman if available else Docker and persists the concrete provider; fails actionably if neither is installed |
| Q-10 | How should clipboard copies from inside a sandbox reach the host clipboard without recreation, extra mounts, or container-side shims? | Project owner | Phase 15 | Answered — ADR-0012: host-side OSC 52 filter on launch output; best-effort one-way forwarding, pass through on missing tool or failure |
| Q-11 | Should clipboard forwarding be always on, or user-configurable, and at what scope? | Project owner | Phase 16 | Answered — ADR-0013: global persisted `clipboard` setting (`on`/`off`), default `on`, controlled by `config clipboard`; no environment changes |

## 9. Implementation plan

Implementation is incremental; do not implement all features at once. Phase order, task ids, dependencies, and done conditions are owned by `specs/tasks.md` and are not duplicated here. Design exit evidence is §10. An open question in §8 must be answered by an ADR before it is treated as decided.

## 10. Acceptance criteria and verification

### 10.1 Verification catalogue

Unit tests — no Podman or Docker required:

| ID | Test |
| --- | --- |
| U-01 | Config loading, validation, version migration, unknown-field preservation |
| U-02 | Environment resolution for a canonical directory |
| U-03 | Directory last-used pointer and `--env` override semantics |
| U-04 | Agent and sandbox provider registries |
| U-05 | Provider/agent/image compatibility checks |
| U-06 | Base image identifier validation |
| U-07 | Filesystem path canonicalization and symlink/traversal rejection |
| U-08 | Directory-to-`/workspace` mount construction |
| U-10 | CLI parsing, creation prompts/flags, removed commands absent |
| U-11 | Runtime detection: probe Podman and Docker, require the active runtime, no fallback |
| U-12 | Container-only removal, ownership-label mismatch rejection, and legacy isolation |
| U-13 | Directory-scoped creation, auto-naming, last-used selection, no state volume |
| U-14 | Global defaults/config command, network modes, unsupported-provider errors |
| U-15 | Covering-directory selection precedence, inherited workdir mapping, ambiguity/stale pointers, `whoami` output |
| U-16 | Animal-style generated names, collision handling, environment metadata and container labels |
| U-17 | Directory-scoped `env use`, `env ls/list` with `current`/`--env`/stale handling, and `env rm/remove` aliases |
| U-18 | Active-provider config switching, `--provider` mismatch rejection, provider filtering, and blocked selection of inactive-provider envs |
| U-19 | Docker adapter argv/label/mount/network/ownership behavior and registry/compatibility declaration |
| U-20 | OSC 52 parsing (BEL/ST, split writes, whitespace, multiple sequences, bounded size), pass-through for non-clipboard output and on missing/failed host tool, host command selection, and launch wiring |
| U-21 | Clipboard setting defaults to `on`, accepts only `on`/`off`, persists across load/save, is applied by `config clipboard`, and injects the filter only when enabled |

Podman integration tests — separate and gated:

| ID | Test |
| --- | --- |
| I-01 | Create a persistent environment for a directory |
| I-02 | Start a stopped environment |
| I-03 | Reuse an already running environment |
| I-04 | Execute a command inside the environment |
| I-05 | Open an interactive shell in the mounted directory |
| I-06 | Install an agent and keep it across start/stop |
| I-07 | Mount an authorized directory at `/workspace` |
| I-08 | Reject an invalid/sensitive directory |
| I-10 | Stop/restart without losing container-local state |
| I-11 | Prevent operations on unrelated containers |
| I-12 | Create with default/host network mode and no state volume |
| I-13 | Multiple environments for one directory and last-used selection |
| I-14 | `env rm` removes only the owned container and leaves host files untouched |

Docker integration tests — separate and gated behind the Docker integration build tag:

| ID | Test |
| --- | --- |
| D-01 | Create and reuse a persistent labelled Docker container |
| D-02 | Stop/start preserves container-local state |
| D-03 | Mount the canonical directory at `/workspace` and map descendants |
| D-04 | Create with default/host network mode and no state volume |
| D-05 | Reject unrelated/mismatched containers and remove only the owned container |

### 10.2 Acceptance checklist for v1

- [x] `opodmancode` prints help; `opodmancode PATH` opens the agent, creating an environment on first use. (U-10, U-13, I-01)
- [x] Directory-scoped environments with covering-directory selection, last-used per-directory defaults, `--env` override, `whoami`, animal names, and a visible `current` indicator in `env ls/list`. (U-02, U-03, U-13, U-15, U-16, U-17, I-13)
- [x] `env use NAME [PATH]` changes the directory selection and `env rm/remove NAME...` asks for typed `yes` (or `--force`) before removing only the named owned containers/configs and clearing pointers. (U-10, U-17, I-14)
- [x] One reused managed container per environment; shell and exec work in `/workspace`. (I-03, I-04, I-05, I-11)
- [x] OpenCode installed/configured inside the sandbox and preserved across stop/start. (I-06, I-10)
- [x] No state volume; container-local data is discarded only by `env rm`. (U-13, I-12, I-14)
- [x] Canonical directory mounted at `/workspace`; relative and absolute parent traversal, invalid and sensitive paths rejected; host project files never modified. (U-07, U-08, I-07, I-08, I-14)
- [x] Ownership labels are checked against the environment config before attach/remove; mismatched containers produce a distinct error and are never treated as absent. (U-12, U-16, I-01, I-14)
- [x] Covering-directory depth counts path components; `env ls/list` honors `--env`, leaves ambiguous lists unmarked, and reports stale pointers after listing candidates. (U-15, U-17)
- [x] No network policy, port management, or outbound enforcement is advertised; default/host mode documented. (U-14, ADR-0005)
- [x] `config` manages global defaults and the active provider; inactive-provider envs stay stored but blocked; runtime checks require the active provider; `--provider` mismatches fail explicitly. (U-01, U-14, U-11, U-18)
- [x] `init`, `setup`, `auth`, `completion`, `volumes`, `env recreate`, `env current`, and `ports` are not registered; authentication stays in-sandbox via agent/`shell`/`exec`. (U-10, I-06, ADR-0009)
- [x] Validated, versioned config; actionable errors; no plaintext secrets. (U-01, U-14, code review)
- [x] Agent OSC 52 clipboard writes reach the host clipboard when a supported host tool exists; missing tools and write failures pass the sequence through without failing launch; no container shims, mounts, recreation, or clipboard reads. (U-20, ADR-0012)
- [x] Clipboard forwarding is controlled by a persisted global `on`/`off` setting (default `on`); disabling passes OSC 52 through and never recreates environments or changes mounts. (U-21, ADR-0013)
- [x] Unit tests accompany each task wherever behavior is testable without Podman or Docker, with justification for exceptions.
- [x] Full unit suite without Podman/Docker and gated Podman/Docker integration suites as specified above (Docker gated suite passed in this environment; Podman gated suite compiled/skipped cleanly because Podman was not installed).
- [x] GitHub Actions runs unit vet/build/tests on push/PR using `go-version-file: go.mod`; separate jobs run gated Docker integration and Docker-only/Podman-only CLI smoke tests that validate auto provider resolution; Podman integration remains gated and separate.
- [x] Installation and usage documentation in `README.md` and `docs/installation.md` covers both providers and active-provider isolation.

## 11. Glossary and references

| Term | Meaning in this document |
| --- | --- |
| Agent | Tool that runs inside an environment (OpenCode in v1); owns install/config/launch details. |
| Provider | Sandbox lifecycle implementation (Podman or Docker in v1). |
| Environment | Persistent container plus config bound to one canonical directory. |
| Volume scope | Canonical host directory that may have several environments; mounted at `/workspace`. |
| Covers | An environment rooted at `root` covers `root` itself and every descendant directory. |
| Last-used environment | Environment selected automatically for a canonical directory, including an inherited one. |
| Mapped workdir | `/workspace` for the environment root, or `/workspace/<relative>` for a covered descendant. |
| Directory mount | The single `/workspace` bind derived from an environment's canonical directory. |
| Overlay | Extra information (security, ownership) layered onto an existing view. |
| ADR | Architecture decision record: context, options, decision, consequences for a lasting choice. |

| ID | Reference |
| --- | --- |
| ADR-0001 | Adapter-declared compatibility. |
| ADR-0002 | v1 base images: `debian:12-slim` default, `alpine:3.20` alternative. |
| ADR-0003 | In-sandbox OpenCode authentication principle; no host credential copy (CLI mechanism superseded by ADR-0009). |
| ADR-0004 | Superseded state-volume/recreation design. |
| ADR-0005 | No network policy or enforcement in v1. |
| ADR-0006 | Directory-scoped environments without a state volume. |
| ADR-0007 | Global provider preference and creation defaults. |
| ADR-0008 | Inherited directory environments, explicit defaults, `whoami`, and animal names. |
| ADR-0009 | In-sandbox authentication via agent/`shell`/`exec`, with no `auth` command; supersedes ADR-0003's CLI mechanism. |
| ADR-0010 | Docker provider and global active-provider isolation; refines ADR-0007. |
| ADR-0011 | Auto provider selection resolves and persists a concrete provider; refines ADR-0010. |
| ADR-0012 | Host-side OSC 52 clipboard forwarding; one-way, best-effort, no sandbox shims or mounts. |
| ADR-0013 | Clipboard forwarding is a persisted global `on`/`off` setting; refines ADR-0012. |
