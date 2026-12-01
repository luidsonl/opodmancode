# Opodman Code

A Go CLI that opens AI coding agents in persistent, isolated environments tied to host directories. v1 supports **OpenCode** with **Podman or Docker** as the sandbox provider.

The main workflow is intentionally short:

```sh
cd "$HOME/projects/myapp"
opodmancode .
```

On first use, Opodman Code creates a named environment for that directory and opens OpenCode inside its persistent container. Later launches reuse the same container. The active provider is selected globally with `config provider auto|podman|docker` (`auto` resolves Podman if available, else Docker, and persists the concrete provider); environments of the other provider stay stored but cannot be selected or operated until you switch back.

## Documentation

| Artifact | Answers | File |
| --- | --- | --- |
| Agent rules | How sessions must work here | [`AGENTS.md`](AGENTS.md) |
| Requirements | What to build and why, with testable EARS criteria | [`specs/requirements.md`](specs/requirements.md) |
| Design | How it is built | [`SDD.md`](SDD.md) |
| Tasks | In what order, with done conditions | [`specs/tasks.md`](specs/tasks.md) |
| Decisions | Why lasting choices were made | [`docs/adr/README.md`](docs/adr/README.md) |
| Installation | Build, install, first launch, and testing instructions | [`docs/installation.md`](docs/installation.md) |

## Install

Requirements: Go 1.26.10+, the runtime for the provider you intend to use (`podman` or `docker`), and one supported image (`debian:12-slim` default or `alpine:3.20`). The other runtime may be installed for diagnostics, but it is never used as a fallback.

```sh
go build -o opodmancode .
mkdir -p "$HOME/.local/bin"
install -m 0755 opodmancode "$HOME/.local/bin/opodmancode"
```

Make sure `$HOME/.local/bin` is in your PATH. There is no `init` or setup wizard: the global config is created on first use.

## First launch

```sh
mkdir -p "$HOME/projects/myapp"
cd "$HOME/projects/myapp"
opodmancode .
```

With a TTY, the first launch prompts for agent, image, and network mode. Pass `--agent`, `--image`, `--network`, or `--name` to skip prompts; without a TTY the stored global defaults are used. Provider is not prompted: it comes from the global active provider. Generated names look like `curious_otter` or `brave_panda`.

`--provider` is accepted on create/launch for explicitness, but it must match the active provider. A mismatch fails before any sandbox change and does not switch providers.

An absolute path works from anywhere:

```sh
opodmancode "$HOME/projects/myapp"
```

The directory is canonicalized and mounted read/write at `/workspace`. A descendant directory reuses the parent environment and maps to `/workspace/<relative>`:

```sh
opodmancode "$HOME/projects/myapp/services/api"
# name: curious_otter
# root directory: /home/.../myapp
# working directory: /workspace/services/api
```

A successful inherited launch records that choice for the child directory. If several active-provider environments cover the same directory, `env use` makes the choice explicit.

## Selecting, listing, and removing environments

`env use` changes the environment used for a canonical directory. It never creates, starts, stops, or restarts a sandbox:

```sh
opodmancode env create "$HOME/projects/myapp" --name curious_otter
opodmancode env create "$HOME/projects/myapp" --name brave_panda

opodmancode env use brave_panda "$HOME/projects/myapp"
# directory /home/.../myapp now uses brave_panda
```

`env ls PATH` (alias: `env list PATH`) lists the active provider's environments that cover that directory, including environments mounted at a parent directory. The environment currently used for that directory is marked `current` in the `IN USE` column:

```sh
opodmancode env ls "$HOME/projects/myapp"
# NAME           DIRECTORY          WORKDIR     ...  PROVIDER  IN USE
# curious_otter  /home/.../myapp     /workspace  ...  podman
# brave_panda    /home/.../myapp     /workspace  ...  podman    current
```

Without a path, `env ls`/`env list` lists all active-provider environments and marks the one used by `$PWD`. Use `whoami [PATH]` for the full selection report (name, id, root directory, mapped workdir, selection source, provider, and sandbox status). `--env NAME` overrides the choice for one command only, including `env ls`, and never changes the stored default. When several active-provider environments cover a directory and no default is stored, no row is marked `current`; run `env use NAME PATH` to choose one.

Environments of the inactive provider remain on disk and their containers are left untouched, but `env ls` does not show them and commands such as `whoami`, `env use`, `launch`, `shell`, `exec`, inspection, and lifecycle operations return an actionable blocked-provider error if they target one. Run `config provider NAME` to switch back.

Removal is explicit and container-only:

```sh
opodmancode env rm brave_panda
# prompt: Remove brave_panda and its container-local state? Type 'yes' to confirm:
# alias: opodmancode env remove brave_panda
```

`env rm`/`env remove` asks you to type `yes`; use `--force` only for non-interactive scripts. On confirmation it deletes the managed container and its config file, clears every directory pointer to it, and leaves host project files untouched. Lifecycle commands are `env inspect NAME`, `env start NAME`, `env stop NAME`, and `env restart NAME`.

## Everyday commands

```sh
opodmancode                                  # help
opodmancode PATH | .                         # launch or reuse the directory environment
opodmancode --env NAME PATH                  # use NAME for this command only

opodmancode env create PATH [--name NAME] [--agent opencode] \
  [--image debian:12-slim|alpine:3.20] [--network default|host] [--provider podman|docker]
opodmancode env ls [PATH]                    # active-provider envs, or those covering PATH; marks "current"
opodmancode env list [PATH]                  # alias of env ls
opodmancode env use NAME [PATH]              # change the environment used for a directory
opodmancode env inspect NAME
opodmancode env start NAME | stop NAME | restart NAME
opodmancode env rm NAME                      # prompt: type 'yes' to confirm removal
opodmancode env rm NAME --force              # non-interactive confirmation
opodmancode env remove NAME                  # alias of env rm

opodmancode whoami [PATH]                    # name, id, root, workdir, selection source, status
opodmancode shell [NAME]
opodmancode exec [NAME] -- COMMAND [ARGS...]

opodmancode config                           # show global settings and environment defaults
opodmancode config edit                       # interactive edit menu
opodmancode config provider auto|podman|docker
opodmancode config clipboard on|off
opodmancode config agent opencode
opodmancode config image debian:12-slim|alpine:3.20
opodmancode config network default|host
opodmancode config git.user.name "Your Name"
opodmancode config git.user.email you@example.com
```

Commands removed from v1: `init`, `setup`, `auth`, `completion`, `volumes`, `env recreate`, `env current`, and `ports`.

## State, images, and networking

- One labelled, persistent container per environment in that environment's provider; stop/start preserves its writable layer.
- There is no state volume and no `/state`. Agent binaries, config, credentials, caches, and user tools live in the container writable layer. OpenCode login happens inside the sandbox via the agent, `shell`, or `exec`; there is no `auth` command. `env rm`/`env remove` discards container-local state and never touches host project files.
- Base image, provider, mount, and network mode are chosen at creation. Changing them means creating another environment; there is no recreation path.
- v1 has no network rules or outbound enforcement. Containers use the active provider's default networking unless `--network host` is chosen at creation. See [ADR-0005](docs/adr/0005-no-network-policy-in-v1.md).
- Switching the global active provider requires that provider's runtime. The other runtime is reported by `config` as diagnostic only; there is no fallback and no cross-provider migration.
- Copy from OpenCode is forwarded from the sandbox to the host clipboard by filtering OSC 52 on the launch output. The host needs `wl-copy` (Wayland), `xclip`/`xsel` (X11), `clip.exe` (WSL/Windows), or `pbcopy` (macOS). If none exists, output is unchanged. Forwarding is on by default and can be turned off with `config clipboard off`; disabling it passes the sequence through without recreating environments or changing mounts. No clipboard shims, mounts, reads, or logs are added; see [ADR-0012](docs/adr/0012-host-osc52-clipboard.md) and [ADR-0013](docs/adr/0013-configurable-clipboard.md).

## Development

Unit tests need neither Podman nor Docker:

```sh
go test ./...
go vet ./...
go build ./...
```

Gated integration suites are separate:

```sh
go test -tags=integration ./...            # Podman suite
go test -tags='integration docker' ./...   # Docker suite
```

Each suite skips when its runtime or test image is unavailable. Implementation follows [`SDD.md`](SDD.md) §9 and [`specs/tasks.md`](specs/tasks.md). In OpenCode, the default `sdd` agent enforces that flow; use `/sdd.status`, `/sdd.task <id>`, and `/sdd.review`. When behavior changes, update the owning artifact in the same change.
