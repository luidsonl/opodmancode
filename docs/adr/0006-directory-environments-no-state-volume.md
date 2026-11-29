# ADR-0006: Directory-scoped environments without a state volume

- Status: Accepted
- Date: 2026-11-28
- Question: Q-02 from `SDD.md` §8 (replaced by this decision)
- Supersedes: ADR-0004
- Decision owner: Project owner

## Context

ADR-0004 made every environment own a labelled Podman named volume at `/state` and supported consent-gated recreation when mounts or images changed. In practice this made the first launch awkward: a user had to create an environment, authorize a directory, recreate the container, and only then launch the agent. It also left `shell`/`exec` broken for environments without a mount because `/workspace` did not exist.

The desired product behavior is closer to `opencode`: `opodmancode CAMINHO` should open the agent for that directory, creating the environment on first use. The project directory is the volume the user cares about; multiple environments may be associated with the same directory, and the last-used one should be reopened automatically. The application must never write to or delete files in that host directory.

## Options considered

1. **Keep state volumes and add auto-authorization** — preserves ADR-0004 but retains the setup/recreate ceremony and two volumes per environment.
2. **One global environment whose mount changes** — simple config, but switching directories loses isolation and makes “last used per directory” impossible.
3. **Directory-scoped environments with no state volume** — the canonical host path is the mount; each environment is a persistent container for that path; installed tools live in the container writable layer and survive stop/start. Replacing the container loses those tools, so immutable settings are chosen at creation and changing them means creating another environment.

## Decision

- A canonical host directory identifies a **volume scope**, not a single environment. Several environments may share it.
- `opodmancode CAMINHO` reopens the last-used environment for that directory. With no environment yet, it prompts for creation choices when a TTY is present and creates one.
- Each environment owns one labelled, persistent Podman container with its canonical directory bind-mounted at `/workspace`. There is no Podman named state volume, no `/state`, no `state_volume` config field, no `volumes` command, and no `env recreate` in v1.
- Agent binaries, configuration, authentication state, caches, and user-installed tools live in the container writable layer. Stop/start preserves them; removing the container discards them. This is explicit and documented.
- `env rm` removes only the owned container and its environment config. It never modifies or deletes the host project directory or any other host file.
- Immutable settings (agent, provider, image, network mode, mount) are selected at creation. Changing them means creating another environment for the same directory; this supersedes ADR-0004's recreation flow.
- Legacy environments created under ADR-0004 are left untouched and are not migrated automatically. They are not selected by the new directory-scoped flow.
- In-sandbox authentication from ADR-0003 remains; the `auth` command is removed and login happens through the agent or `exec`.

## Consequences

- First launch is simple: one command can create, configure, and open an environment.
- Multiple environments can coexist for one project directory; `env ls CAMINHO` shows them and `env use NAME [CAMINHO]` changes the last-used pointer without touching sandbox state.
- Users lose installed tools if they remove a container. The docs must state this; no migration or preservation claim is made.
- Container settings are fixed at creation. Host-service access uses Podman networking (for example `host.containers.internal`) and is documented, not enforced.
- Unit and integration tests replace state-volume/recreation checks with directory-scope, container-only deletion, multiple-environment, and mount-availability checks.
- This ADR supersedes ADR-0004; accepted ADR-0004 remains in the record but is no longer the active design.

## Links

- Requirements: R-02, R-04, R-06, R-07, R-11, R-12, R-21
- Design: `SDD.md` §4.5, §4.7, §4.8, §4.9, §4.10, §8 Q-02
- Verification: U-02, U-03, U-13, U-14, I-12, I-13, I-14
