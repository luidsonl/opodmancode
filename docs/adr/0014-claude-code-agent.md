# ADR-0014: Claude Code agent support

- Status: Accepted
- Date: 2026-12-12
- Question: Scope extension (not in original Q-01…Q-11)
- Decision owner: Project maintainer

## Context
v1 originally supported only OpenCode. The project is modular (Agent/SandboxProvider registries and adapters), and the user requested Claude Code support without removing OpenCode.

## Options considered
1. Keep OpenCode only — rejects the request.
2. Replace OpenCode with Claude Code — unnecessary and breaks existing environments.
3. Add Claude Code as another agent adapter alongside OpenCode — preserves modularity and existing environments.

## Decision
Add `claude-code` as a supported agent adapter alongside `opencode`.

- Agent id: `claude-code` (CLI/config selection). Launch binary: `claude`.
- Installation/configuration/launch happen inside the sandbox only; no host install and no host credential copy.
- Supported providers/images: `podman|docker` and `debian:12-slim|alpine:3.20` (same supported set as OpenCode, ADR-0002).
- Install method (v1): use the official native installer (`curl -fsSL https://claude.ai/install.sh -o /tmp/claude-install.sh && bash /tmp/claude-install.sh`) after installing curl/bash/ca-certificates; verify with `claude --version`.
- Auth is performed by the user inside the sandbox through the agent/shell/exec (ADR-0009 principle).
- Existing OpenCode environments remain valid; unsupported agent ids still fail explicitly.

## Consequences
- Adds a second agent without changing environment lifecycle logic.
- Claude Code install depends on Node/npm availability in supported images; image/package details remain adapter-owned.
- Future agents follow the same adapter+registry+spec+ADR path.

## Links
Requirements R-01, R-04, R-05, R-09, R-16, R-19, R-24. Tasks T-54.
