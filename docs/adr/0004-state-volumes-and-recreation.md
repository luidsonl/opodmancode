# ADR-0004: State volumes and consent-gated recreation

- Status: Accepted
- Date: 2026-11-28
- Question: Q-02 from `SDD.md` §8
- Decision owner: Project owner

## Context

Podman binds mounts and the base image are fixed at container creation. `podman update` changes only resource limits, health checks, environment, ulimits, and restart policy; it cannot add a volume or change an image. `podman container clone` inherits mounts but cannot redefine them. Upstream requests for adding mounts to running containers remain unimplemented. Editing container config JSON or injecting mounts with `nsenter`/runtime-specific commands is unsupported and not durable.

Users need to add mounts without losing installed tools. `podman commit` preserves arbitrary writable-layer state but is slow, duplicates disk, and carries stale configuration. A design is needed that makes recreation cheap and state preservation provable.

## Options considered

1. **No recreation; new environment per mount change** — zero state loss, but tools must be reinstalled manually and environments multiply.
2. **Commit the writable layer, then recreate** — preserves arbitrary tools, but slow, disk-heavy, and needs label/config sanitization.
3. **Dedicated state volume + consent-gated recreation** — recreate from the base image and reattach the same volume; only volume-backed state is guaranteed.
4. **Runtime-level mount injection** (`nsenter`, `crun mounts add`) — temporary, unsupported, rootless-problematic, and not durable container configuration.

## Decision

Each environment owns one labelled Podman named volume, `opodmancode-<environment-id>-state`, mounted at a fixed path `/state`:

- Agent binaries, configuration, authentication state, caches, and user-installed tools live under `/state`. `HOME`, `XDG_*`, tool prefixes, and `PATH` point at volume-backed paths so tools never accumulate in the container writable layer.
- The container writable layer holds only the core image plus the minimal bootstrap prerequisites needed to install anything (for example `curl`, CA certificates, `bash`, `tar`). These are image-level prerequisites, are recreated with the image, and are not user tools.
- Bind mounts and the base image remain immutable. Changing them requires explicit consent and recreates that one container with the same state volume plus the new settings. Other environments are untouched.
- The consent message enumerates what is preserved (`/state` plus host bind data) and what is lost (writable-layer data outside `/state`). Declining leaves the existing container untouched.
- The state volume is owned by ownership labels, is never adopted from an unlabelled/foreign volume, and is removed only by explicit environment removal.
- Host credentials are never copied, mounted, prompted for, or injected; in-sandbox login remains the only auth mechanism (ADR-0003).

## Consequences

- Recreation is fast and does not need `podman commit`; state preservation is verified by an integration test.
- Only `/state` is guaranteed to survive. Anything written outside it is explicitly listed as lost in the consent prompt.
- Bootstrap prerequisites are the documented image-layer exception; if a user needs additional system packages, they must be declared and reapplied by the adapter, not assumed to persist.
- Config carries the state volume name and is validated/migrated. Provider and adapter interfaces gain small, generic volume/tool-layout capabilities; core stays free of Podman and OpenCode specifics.
- Compliance is verified by U-12 (state volume config/ownership units) and I-12/I-13 (recreation preserves `/state`, reports writable-layer loss, leaves unrelated containers untouched).

## Links

- Requirements: R-02, R-03, R-09, R-11, R-19
- Design: `SDD.md` §4.5, §4.9, DR-009, DR-012, §8 Q-02
- Verification: U-12, I-12, I-13
