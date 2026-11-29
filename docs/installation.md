# Installing and testing Opodman Code

This guide covers building the CLI from this repository, installing it on your computer, and running a first environment. v1 supports **only OpenCode + Podman**.

## 1. Prerequisites

Install these first:

1. **Go 1.26.10 or newer** — `go version`
2. **Podman** — `podman version` and `podman info` must work for your user. Rootless Podman is preferred.
3. **A supported base image**, pulled locally:

   ```sh
   podman pull debian:12-slim
   ```

   The alternative is `alpine:3.20` (`podman pull alpine:3.20`). These are the only supported v1 images.

4. **Internet access inside the container** for the first OpenCode install. The agent is installed inside the sandbox; nothing is installed into your host user account.

Docker is detected only as an unsupported diagnostic. There is no Docker fallback.

## 2. Build and install

From the repository directory:

```sh
go build -o opodmancode .
```

Try it without installing:

```sh
./opodmancode version
```

Install it into your PATH:

```sh
mkdir -p "$HOME/.local/bin"
install -m 0755 opodmancode "$HOME/.local/bin/opodmancode"
```

Make sure `$HOME/.local/bin` is in your PATH. Add this to `~/.bashrc`, `~/.zshrc`, or your shell profile if needed:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Then open a new terminal and check:

```sh
opodmancode version
```

Alternative — install into Go’s bin directory:

```sh
go install .
```

This writes to `$(go env GOPATH)/bin/opodmancode`; that directory must also be in your PATH.

## 3. First-time setup

Run the wizard once:

```sh
opodmancode init
```

Press Enter to accept each default:

```text
Agent (opencode) [opencode]:
Provider (podman) [podman]:
Image (debian:12-slim, alpine:3.20) [debian:12-slim]:
```

Setup checks Podman and writes `~/.config/opodmancode/config.json`. It does not create a sandbox. To run it again later:

```sh
opodmancode setup --force
```

## 4. Create and use an environment

Create one environment. `--agent` and `--provider` default to the only supported values; `--image` defaults to `debian:12-slim`, so pass `--image alpine:3.20` if that is the image you pulled:

```sh
opodmancode env create development
opodmancode env use development
opodmancode env ls
```

`env create` creates a labelled, persistent container but leaves it stopped until you launch or start it. `env use` selects it as the default for later commands; you can instead pass `--env development` to each command.

Authorize an existing project directory before launching. Use a specific project path, not your home directory:

```sh
mkdir -p "$HOME/projects/myapp"
opodmancode volumes add "$HOME/projects/myapp"
opodmancode volumes ls
```

Mounts are immutable container settings. Because `env create` already created the container, apply the new authorization with a consent-gated recreation:

```sh
opodmancode env recreate development
opodmancode env recreate development --yes
```

The first command prints the plan and changes nothing; the second replaces only the owned container and reuses the same `/state` volume.

Launch OpenCode in that directory:

```sh
cd "$HOME/projects/myapp"
opodmancode .
```

Or use an absolute path from anywhere:

```sh
opodmancode "$HOME/projects/myapp"
```

If the directory is not authorized, the command prints the exact `volumes add PATH` command to run first. A launch never mounts a directory implicitly.

For OpenCode authentication, run the in-sandbox login flow:

```sh
opodmancode auth development
```

No host credentials are copied, mounted, or injected.

## 5. Everyday commands

```sh
opodmancode env ls                       # list environments
opodmancode env use development          # choose the default environment
opodmancode --env development .          # override the default for one command

opodmancode shell development            # interactive shell in the sandbox
opodmancode exec development -- git --version

opodmancode env stop development
opodmancode env start development
opodmancode env restart development
opodmancode env inspect development
```

To apply a new mount or change the image, recreate with explicit consent:

```sh
opodmancode env recreate development --image alpine:3.20
opodmancode env recreate development --image alpine:3.20 --yes
```

Omit `--image` to apply only newly authorized mounts while keeping the current image. The first command prints what is preserved (`/state` and host bind data) and what is lost (writable-layer data outside `/state`). Nothing changes until `--yes` is supplied.

To remove an environment and its managed container/state volume:

```sh
opodmancode env rm development --force
```

If it is the active environment, also pass `--use OTHER` or `--clear-active`.

## 6. Where state lives

| Location | Purpose |
| --- | --- |
| `~/.config/opodmancode/config.json` | Active environment selection |
| `~/.config/opodmancode/environments/<name>.json` | Per-environment config and mounts |
| Podman volume `opodmancode-<env-id>-state`, mounted at `/state` | Agent binaries, config, auth state, caches, and user tools |
| Container writable layer | Core image plus bootstrap prerequisites; not guaranteed across recreation |

Stop/start preserves the writable layer. Recreation preserves only `/state` and host bind data.

## 7. Testing this repository

Unit tests do not need Podman:

```sh
go test ./...
go vet ./...
go build ./...
```

Gated Podman integration tests need Podman and a local image. Tests skip when those are unavailable:

```sh
go test -tags=integration ./...
```

Most integration tests honor `OPODMANCODE_TEST_IMAGE`:

```sh
OPODMANCODE_TEST_IMAGE=alpine:3.20 go test -tags=integration ./...
```

The I-12/I-13 recreation tests currently pin `debian:12-slim`, so full coverage requires that image locally even when the override is set.

A quick manual smoke test is the launch sequence in section 4: create an environment, authorize a project directory, launch OpenCode, then run `shell`/`exec` and `stop`/`start`.

## 8. Uninstalling

Remove each environment first, which deletes its managed container, owned state volume, and config:

```sh
opodmancode env ls
opodmancode env rm NAME --force
```

Then remove the binary and, if you no longer want any settings:

```sh
rm "$HOME/.local/bin/opodmancode"
rm -rf "$HOME/.config/opodmancode"
```

Opodman Code never removes unrelated Podman containers or volumes.

## 9. Troubleshooting

- **`runtime check` fails** — install/start Podman and rerun `podman info`.
- **`unsupported base image`** — pull one of `debian:12-slim` or `alpine:3.20`; arbitrary images are rejected.
- **`directory is not authorized`** — run the printed `opodmancode volumes add PATH` command for the same environment, then `opodmancode env recreate NAME --yes` to apply the mount to an existing container.
- **OpenCode install fails** — check container network access and rerun launch; the installer runs inside the sandbox.
- **Permission denied on a mount** — the Podman adapter uses private SELinux relabelling (`:Z`); check that Podman/SELinux is healthy on your host.
- **No active environment** — run `opodmancode env use NAME` or pass `--env NAME`.
