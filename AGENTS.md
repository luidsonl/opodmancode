# Opodman Code

Greenfield Go CLI for persistent, isolated dev environments that run AI coding agents. Design: `SDD.md`; requirements: `specs/requirements.md`; ordered work: `specs/tasks.md`. v1 supports **OpenCode and Claude Code** with **Podman or Docker** as the sandbox provider.

## Agentic workflow (spec-driven)

- Before coding, read requirements (what/why), design (how), and tasks (order). Work one task at a time in dependency order; do not start a task whose dependencies or `SDD.md` §8 questions are unresolved.
- Requirements use EARS (`WHEN ... THE SYSTEM SHALL ...`); keep implementation detail in `SDD.md`/`tasks.md`. A task is done only when its done condition and verification ids pass.
- Add automated unit tests with each task wherever behavior is testable without Podman/Docker; justify in the task report when a test is not practical.
- If code diverges from a spec, update the owning artifact in the same change. Record hard-to-reverse choices as ADRs in `docs/adr/`; never edit an accepted ADR.

## OpenCode harness

- `opencode.json` selects the `sdd` default agent and denies destructive shell commands. Agent and command definitions live in `.opencode/`.
- Use `/sdd.status` before choosing work, `/sdd.task <id>` to implement one task, and `/sdd.review` after changes. The reviewer is read-only.

## Architecture (hard constraints)

- Core packages depend on interfaces, never concrete adapters: `Agent`, `SandboxProvider`, and narrow core-declared interfaces such as `ClipboardFilter`. OpenCode/Podman/Docker specifics belong in `internal/agent/opencode`, `internal/sandbox/podman`, and `internal/sandbox/docker`, wired via registries. Adding a new agent or provider must not change environment lifecycle logic.
- An environment is an independent, persistent workspace with its own id, agent, provider, mounts and sandbox id — not a language/profile, and not implicitly one provider. Different environments may use different combinations later.
- Do not implement speculative integrations (Codex, Hermes, or other providers/agents) or claim combinations are supported before an adapter exists. Keep interfaces small; no abstractions for hypothetical features.
- Base image / distro is a validated, per-environment sandbox setting. v1 supports `debian:12-slim` (default) and `alpine:3.20` (ADR-0002). Never hardcode one distro or assume one libc/package manager in core; distro-specific install/config steps belong in the agent adapter.

## Runtime behavior

- The global active provider is stored in config and is the only provider selectable for launch/commands (ADR-0010, ADR-0011). `config provider auto|podman|docker` selects it; `auto` resolves Podman if available else Docker and persists the concrete provider. Environments of the inactive provider remain stored but must not be selected, listed as current/selectable, or operated until switching back.
- Detect installed runtimes. The active provider runtime is required; the other runtime is diagnostic only. Never fall back to the inactive provider during operations. Auto resolution is only a config selection step and persists a concrete provider.
- One managed, persistent container per environment in its provider runtime. Resolve env → load config → check active provider/runtime → create if absent / start if stopped / reuse if running → ensure agent → execute. Never use disposable containers (`--rm`) for normal runs.
- Never silently recreate a container or discard writable-layer state. Mount, image, and network mode are chosen at creation; changing them means creating another environment (ADR-0006). There is no `env recreate` and no state volume.
- Only manage containers positively identified as ours via labels (`app=opodmancode`, `managed-by=opodmancode`, `environment-id=...`), and verify every expected label from the environment config before attach/remove. A generic managed container with a different environment id/name is an ownership mismatch, never an absent container. The environment config is canonical; container labels mirror its name, id, directory, mount, and metadata. Never stop/modify/remove unrelated containers.
- Per-directory defaults live in `~/.config/opodmancode/config.json`; `--env` overrides for one command only. `env use NAME [PATH]` changes the environment used for that canonical directory and must not create/start/stop/restart sandboxes. `env ls/list [PATH]` lists covering environments for the active provider (or all active-provider environments when no path is given), marks the selection (or `--env` override) with `current`, and leaves ambiguous lists unmarked. `env rm/remove NAME...` asks for a typed `yes` confirmation (or `--force` for non-interactive use) and removes only the named owned containers/configs and clears pointers. An environment covers its root and descendants; the deepest covering directory wins, and ambiguity requires `env use`. A stale pointer is an error, never a silent fallback. A successful launch records the selection for the target directory.
- A launch path is authorization for that canonical directory only: resolve it, canonicalize symlinks, and mount it read/write at `/workspace`. A covered descendant maps to `/workspace/<relative>`. There is no `volumes` command and no separate authorization step.
- Never auto-mount the home dir, SSH, cloud credentials, browser profiles or password stores. Agents are installed/configured inside the sandbox, never on the host; host credentials are never copied in implicitly.
- v1 has no network rules, `ports` commands, or outbound enforcement (ADR-0005). Containers use provider default networking unless host mode is chosen at creation; STDIO MCP servers need no port rule and HTTP/SSE servers need no Opodman Code rule. Container `-p` publishing is inbound publishing, not outbound access control. Do not advertise restrictions; future enforcement needs a new ADR plus connectivity tests.
- Clipboard copy is one-way from the sandbox to the host: filter OSC 52 out of the agent's launch output and apply it with a host clipboard tool (ADR-0012). Forwarding is a persisted global `on`/`off` setting (default `on`) controlled by `config clipboard` (ADR-0013); when off, the sequence passes through untouched. Never install clipboard shims/daemons in the sandbox, add clipboard mounts, read the host clipboard, or persist/log payloads. Missing tools or write failures pass the sequence through and never fail a launch.
- Process execution: pass argv slices to `os/exec`, never build shell strings or use `sh -c`; forward stdin/stdout/stderr and TTY for interactive sessions; use contexts; handle signals and return actionable errors.

## Config and verification

- Versioned, typed JSON under `~/.config/opodmancode/` (`config.json`, `environments/*.json`). Global config is v2 (defaults + directory pointers); environment config is v3 (name, id, canonical directory, mount, agent/provider/image/network). Validate on load and before writes, handle version mismatches, preserve unknown fields, and skip legacy state-volume environments. No plaintext secrets in config or logs.
- Unit tests must run without Podman/Docker (config, env resolution, registries, compatibility, image validation, path canonicalization, descendant mapping, name generation, CLI parsing, provider isolation). Keep Podman/Docker integration tests separate and gated; cover persistence across stop/start, reuse, mounts, network modes, and unrelated-container safety.
- Decisions are in `SDD.md` §8 and `docs/adr/` (network scope ADR-0005, directory environments/no state volume ADR-0006, global defaults ADR-0007, inheritance/names ADR-0008, supported images/default ADR-0002, in-sandbox auth without an `auth` command ADR-0009 superseding ADR-0003's CLI mechanism, compatibility model ADR-0001, Docker provider and active-provider isolation ADR-0010, auto provider resolution ADR-0011, host OSC 52 clipboard forwarding ADR-0012, configurable clipboard forwarding ADR-0013). Future scope changes need a new ADR before they are treated as decided.
- Build incrementally per `SDD.md` §9 and `specs/tasks.md`. Definition of done: all active (non-superseded) tasks checked, `go test ./...` once `go.mod` exists, gated integration tests pass for enabled providers, and requirements, design, tasks, and code agree.
