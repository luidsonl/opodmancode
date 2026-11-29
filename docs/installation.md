# Installing and testing Opodman Code

This guide covers building the CLI, installing it, opening a first environment, and running the test suites. v1 supports **only OpenCode + Podman**.

## 1. Prerequisites

1. **Go 1.26.10 or newer** — `go version`
2. **Podman** — `podman version` and `podman info` must work for your user. Rootless Podman is preferred.
3. **A supported base image**, pulled locally:

   ```sh
   podman pull debian:12-slim
   ```

   The alternative is `alpine:3.20` (`podman pull alpine:3.20`). Arbitrary images are rejected.

4. Internet access inside the container for the first OpenCode install. The agent is installed inside the sandbox; nothing is installed into your host user account.

Docker is detected only as an unsupported diagnostic. There is no Docker fallback.

## 2. Build and install

From the repository directory:

```sh
go build -o opodmancode .
./opodmancode version
mkdir -p "$HOME/.local/bin"
install -m 0755 opodmancode "$HOME/.local/bin/opodmancode"
```

Make sure `$HOME/.local/bin` is in your PATH:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Then open a new terminal and check:

```sh
opodmancode version
```

Alternative: `go install .` writes to `$(go env GOPATH)/bin/opodmancode`.

There is no `init` or `setup` command. The global config (`~/.config/opodmancode/config.json`) is created on first use with these defaults:

```text
provider: podman
agent: opencode
image: debian:12-slim
network: default
```

Change them with `opodmancode config provider|agent|image|network VALUE`. A stored `docker` provider preference is allowed but fails explicitly until an adapter exists.

## 3. First launch

Open a project directory directly:

```sh
mkdir -p "$HOME/projects/myapp"
cd "$HOME/projects/myapp"
opodmancode .
```

With a TTY, the first launch prompts for agent, image, and network mode. Press Enter to accept a default shown in brackets. To skip prompts, pass the creation flags:

```sh
opodmancode "$HOME/projects/myapp" \
  --name curious_otter \
  --agent opencode \
  --provider podman \
  --image debian:12-slim \
  --network default
```

Without a TTY, the global defaults are used. If `--name` is omitted, Opodman Code generates a unique `adjective_animal` name.

The command creates a labelled, persistent container, mounts the canonical directory at `/workspace`, installs OpenCode inside the container, and opens it. There is no separate authorization step: the path you pass is the authorization for that environment.

## 4. Directory coverage and selection

An environment rooted at `/projects/myapp` covers that directory and every descendant:

```sh
cd "$HOME/projects/myapp/services/api"
opodmancode .
whoami_output=$(opodmancode whoami .)
```

The descendant launch reuses the parent environment, opens at `/workspace/services/api`, and records the choice for that child directory. Later `.` launches in the same child reuse it.

Selection precedence:

1. `--env NAME PATH` for this command only (never writes a stored default).
2. The default stored for the exact canonical directory by `env use NAME PATH`.
3. The environment from the deepest covering directory. If several environments cover that scope, the stored default for the root wins; otherwise the command lists candidates and asks you to run `env use`.
4. If no environment covers the directory, first launch creates one.

A stale stored pointer is reported as an error; Opodman Code never silently picks another environment.

Useful inspection commands:

```sh
opodmancode env ls                         # every environment; marks the one used by $PWD as "current"
opodmancode env ls "$HOME/projects/myapp"  # environments covering that directory, "current" marks the selection
opodmancode env list "$HOME/projects/myapp" # alias of env ls
opodmancode whoami                         # current directory
opodmancode whoami "$HOME/projects/myapp/services/api"
```

The `IN USE` column contains `current` on the environment selected for the target directory, or on the `--env` override for that command. If several environments cover the directory and no default is stored, no row is marked `current`. The `env ls` list is read-only: it never changes the selection. `whoami` prints the name, stable id, root directory, mapped working directory, selection source, sandbox status, and creation metadata. It also does not start or stop a sandbox.

## 5. Everyday commands

```sh
# Launch or reuse an environment for a directory
opodmancode .
opodmancode "$HOME/projects/other"

# Create without launching, then choose it explicitly
opodmancode env create "$HOME/projects/other" --name brave_panda
opodmancode env use brave_panda "$HOME/projects/other"
# directory /home/.../other now uses brave_panda

# Lifecycle and inspection
opodmancode env ls                                 # or: env list
opodmancode env ls "$HOME/projects/other"          # covering envs; "current" marks the active one
opodmancode env inspect brave_panda
opodmancode env stop brave_panda
opodmancode env start brave_panda
opodmancode env restart brave_panda

# Commands and shells inside the environment
opodmancode shell brave_panda
opodmancode exec brave_panda -- git --version    # use the exact environment name
opodmancode --env brave_panda .                  # one-command override

# Remove only that environment's container and config
opodmancode env rm brave_panda
# prompt: Remove brave_panda and its container-local state? Type 'yes' to confirm:
# alias: opodmancode env remove brave_panda
```

`env create` does not change any directory default; use `env use` for that. `env use` changes the environment used by the canonical directory and never creates, starts, stops, or restarts a sandbox. `--env` is a one-command override and never changes the stored default. `env rm`/`env remove` asks you to type `yes` before removing only the owned container and config and clearing pointers to the removed environment; `--force` skips the prompt for scripts.

OpenCode authentication is performed inside the sandbox. There is no `opodmancode auth` command in v1: start a shell with `opodmancode shell NAME` (or use `exec`) and run the agent's own login there. No host credentials are copied, mounted, or injected (ADR-0009).

## 6. Where state lives

| Location | Purpose |
| --- | --- |
| `~/.config/opodmancode/config.json` | Global creation defaults and canonical directory → environment pointers (v2) |
| `~/.config/opodmancode/environments/<name>.json` | Canonical environment record: name, id, directory, `/workspace` mount, agent/provider/image/network (v3) |
| Container writable layer | OpenCode binary, config, credentials, caches, and user tools |

There is no named state volume and no `/state`. Stop/start preserves the writable layer; `env rm NAME` (or `env remove NAME`) asks for typed `yes` and then removes only the owned container and its config file, clearing all pointers to it. Host project files are never created, modified, or deleted by Opodman Code.

Legacy state-volume environment configs are skipped rather than migrated; create a new environment for the directory.

## 7. Networking

v1 has no network rules, `ports` commands, or outbound enforcement (ADR-0005). Containers use Podman default networking unless created with `--network host`.

- With default networking, reach host services at `host.containers.internal:PORT` in normal Podman setups.
- With `--network host`, services bound to `127.0.0.1:PORT` on the host are reachable at the same address inside the container.
- `127.0.0.1` inside a default-network container is the container itself.
- Podman `-p` is inbound publishing, not outbound access control.

Changing network mode requires creating another environment.

## 8. Testing this repository

Unit tests do not need Podman:

```sh
go test ./...
go vet ./...
go build ./...
```

Gated Podman integration tests need Podman and a local image. They skip when those are unavailable:

```sh
go test -tags=integration ./...
```

Override the image with `OPODMANCODE_TEST_IMAGE=alpine:3.20`. The suite covers container reuse, stop/start persistence, `/workspace` mounts, default/host networking, ownership, unrelated-container safety, and container-only removal.

A quick manual smoke test is the sequence in section 3, followed by `whoami`, `shell`, `exec`, and `env rm NAME` with typed `yes`.

## 9. Troubleshooting

- **`runtime check` fails** — install/start Podman and rerun `podman info`.
- **`unsupported base image`** — pull one of `debian:12-slim` or `alpine:3.20`.
- **`no environment covers directory`** — run `opodmancode PATH` to create one, or `env use NAME PATH` to select an existing environment that covers it.
- **`multiple environments cover ...; run env use`** — run `env ls PATH` to see the candidates; no row is marked `current` because no default was stored. Then run the printed `env use NAME PATH` command.
- **`which environment is in use here?`** — run `opodmancode whoami PATH` for the full report or `env ls PATH` for the candidate list with the `current` indicator. `opodmancode --env NAME env ls PATH` marks NAME for that command only.
- **`stale directory environment pointer`** — the stored default was removed or no longer covers the directory; `env ls PATH` prints the candidates and then returns the error. Pick one with `env use NAME PATH`.
- **`managed sandbox ownership mismatch`** — a labelled container belongs to a different environment. Opodman Code will not start, stop, or remove it; inspect the environment config and container labels before changing anything.
- **`remove an environment`** — run `env rm NAME` (or `env remove NAME`) and type `yes` at the prompt; nothing is removed if you decline. Use `--force` only in non-interactive scripts.
- **`provider docker is configured but no Docker adapter exists`** — run `opodmancode config provider podman` and create a new environment.
- **OpenCode install fails** — check container network access and rerun launch; the installer runs inside the sandbox.
- **Permission denied on the mount** — the Podman adapter uses private SELinux relabelling (`:Z`); check that Podman/SELinux is healthy on your host.

## 10. Uninstalling

Remove each environment first. This deletes its managed container and config and leaves host files untouched:

```sh
opodmancode env ls
opodmancode env rm NAME                # or: env remove NAME; type 'yes'
opodmancode env rm NAME --force        # non-interactive scripts only
```

Then remove the binary and, if you no longer want any settings:

```sh
rm "$HOME/.local/bin/opodmancode"
rm -rf "$HOME/.config/opodmancode"
```

Opodman Code never removes unrelated Podman containers.
