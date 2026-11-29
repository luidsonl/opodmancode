# Opodman Code

A modular Go CLI for managing persistent, isolated development environments in which AI coding agents run.

**Status: implementation complete through Phase 6; hardening and final verification remain.** The CLI, persistent Podman/OpenCode environments, mount authorization, state volumes, and consent-gated recreation are in place. Work follows a spec-driven development (SDD) loop: requirements → design → tasks → implementation.

## Documentation

| Artifact | Answers | File |
| --- | --- | --- |
| Agent rules | How sessions must work here | [`AGENTS.md`](AGENTS.md) |
| Requirements | What to build and why, with testable EARS criteria | [`specs/requirements.md`](specs/requirements.md) |
| Design | How it will be built | [`SDD.md`](SDD.md) |
| Tasks | In what order, with done conditions | [`specs/tasks.md`](specs/tasks.md) |
| Decisions | Why lasting choices were made | [`docs/adr/README.md`](docs/adr/README.md) |
| Installation | Build, install, first environment, and testing instructions | [`docs/installation.md`](docs/installation.md) |
| OpenCode harness | Default agent, commands, permission guards | [`opencode.json`](opencode.json), [`.opencode/`](.opencode/) |

## Install

Requirements: Go 1.26.10+, Podman, and one supported image (`debian:12-slim` default or `alpine:3.20`).

```sh
go build -o opodmancode .
mkdir -p "$HOME/.local/bin"
install -m 0755 opodmancode "$HOME/.local/bin/opodmancode"
opodmancode init
```

Make sure `$HOME/.local/bin` is in your PATH. Then create and launch an environment:

```sh
mkdir -p "$HOME/projects/myapp"
opodmancode env create development
opodmancode env use development
opodmancode volumes add "$HOME/projects/myapp"
opodmancode env recreate development --yes
opodmancode "$HOME/projects/myapp"
```

The `env recreate --yes` step applies the newly authorized mount to the container created by `env create`. See [`docs/installation.md`](docs/installation.md) for the full install, testing, troubleshooting, and uninstall guide.

## What v1 will provide

- One CLI for environment lifecycle, launch, shell, exec, and mount authorization.
- Persistent environments with independently selected agent, sandbox provider, and base image (`debian:12-slim` default, `alpine:3.20` alternative).
- OpenCode as the initial agent and Podman as the initial provider.
- Explicit host-directory authorization; no v1 network policy or enforcement (containers use Podman default networking, [ADR-0005](docs/adr/0005-no-network-policy-in-v1.md)).
- Runtime detection that prefers Podman and reports Docker as unsupported without falling back to it.
- Least-privilege defaults: no automatic credential sharing, no disposable containers, no unowned containers.

The central goal is a modular environment manager, not a wrapper around OpenCode or Podman.

## Development

Implementation follows the phases in [`SDD.md`](SDD.md) §9 and the ordered tasks in [`specs/tasks.md`](specs/tasks.md). In OpenCode, the default `sdd` agent enforces that flow; use `/sdd.status`, `/sdd.task <id>`, and `/sdd.review`. Unit tests do not require Podman, and GitHub Actions runs them on push/PR. Podman integration tests are separate and gated. When behavior changes, update the owning artifact in the same change.
