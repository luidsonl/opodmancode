# ADR-0008: Inherited directory environments, explicit defaults, and animal names

- Status: Accepted
- Date: 2026-11-28
- Question: refinement of Q-02/Q-06 from `SDD.md` §8
- Decision owner: Project owner

## Context

ADR-0006 made an environment belong to one canonical directory and selected the last-used environment for that exact directory. That is too narrow for a real project tree: if an environment already mounts `/repo`, opening `/repo/services/api` should be able to use it. The agent would then start in `/workspace/services/api` rather than at the mount root.

The user also wants a `whoami` command that reports the current environment, and environment names that look like Docker-generated container names (adjective + animal) instead of `dirname-1`.

## Options considered

1. **Exact-directory only** — keep ADR-0006 as written; a child directory always creates another environment. Rejected: duplicates containers and ignores an existing usable mount.
2. **Any environment that covers the path, newest wins** — pick by creation time. Rejected: timestamps are fragile, multiple ancestors can match, and the choice would be implicit.
3. **Nearest covering scope + explicit per-directory default** — an environment may be used from its own directory or any descendant; the nearest (deepest) mounted directory wins; ambiguity inside the same scope is resolved by that scope's stored default or reported explicitly; `env use` writes that default without touching containers.

## Decision

- An environment with canonical directory `root` **covers** a target directory when `target == root` or `target` is under `root`.
- `opodmancode CAMINHO` selects from covering environments:
  1. `--env NAME` wins for one command and never changes stored state.
  2. A stored default for the exact target directory wins if it exists and still covers the target. A stale pointer is an error, not a silent fallback.
  3. Otherwise the environment from the deepest covering directory wins. If several environments cover from that same directory, the default stored for that directory wins; with no default, the command reports the candidates and asks for `env use NAME CAMINHO`.
  4. With no covering environment, the CLI creates one for the target directory.
- On a successful launch or explicit `env use`, the selected name is stored as the default for the canonical target directory. This makes `.` reopen the same environment next time and makes `whoami` report it. Inheritance from a parent directory is recorded for the child directory too, so the next launch does not need to repeat discovery.
- The launch working directory is the target path relative to the environment root: `root` → `/workspace`, `root/child` → `/workspace/child`. Paths that escape the root are rejected.
- `env ls CAMINHO` lists every covering environment, including ones mounted at parent directories. `whoami [CAMINHO]` reports the selected environment, name, root, working directory, selection source, and sandbox status.
- Generated names use an adjective + animal pair (`curious_otter`, `brave_panda`) from a fixed word list, using crypto-random selection and collision checks. `--name` overrides generation. Names are limited to lowercase letters, digits, `_` and `-` so they are safe as config filenames and container-name suffixes.
- The per-directory pointer remains only in the global config under `~/.config/opodmancode/config.json`; nothing is written into the project directory.
- The **environment config** is the canonical record: it stores `name`, `id`, canonical `directory`, the effective `mount` (host → `/workspace`), and creation metadata (`agent`, `provider`, `image`, `network`). The managed container mirrors those values as labels (`environment-name`, `environment-id`, `directory`, `workspace`, `mounts`, `agent`, `provider`, `image`, `network`, `version`) for inspection and ownership checks. Dynamic descendant pointers stay in global config because labels are immutable after creation.

## Consequences

- Parent environments are reused instead of duplicated, while exact-directory environments still take precedence because they are deeper.
- Ambiguity is explicit: the user runs `env use NAME CAMINHO` to choose. No hidden “newest” heuristic.
- `whoami` and `env ls` need to understand coverage and workdir mapping, not just exact directory equality.
- Removing an environment clears every global pointer that referenced it, including inherited child-directory defaults.
- Animal names are friendlier but not semantic; `--name` remains available for scripted/meaningful names.
- ADR-0006's auto-name `dirname-N` rule and exact-directory-only selection are superseded; its no-state-volume and container-only-removal rules remain.

## Links

- Requirements: R-02, R-04, R-05, R-06, R-11, R-12, R-17, R-22
- Design: `SDD.md` §4.5, §4.7, §4.8, §4.9, §8 Q-02/Q-06
- Verification: U-02, U-03, U-13, U-14, U-15, I-13, I-14
