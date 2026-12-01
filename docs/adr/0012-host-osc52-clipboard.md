# ADR-0012: Host-side OSC 52 clipboard forwarding

- Status: Accepted
- Date: 2026-12-01
- Question: Q-10 from SDD.md §8
- Decision owner: Project owner

## Context

Copying from OpenCode inside a sandbox did not reach the host clipboard. OpenCode's bundled executable copies by emitting an OSC 52 terminal sequence; inspection of the shipped binary found OSC 52 support but no `wl-copy`, `xclip`, `xsel`, `pbcopy`, or `clipboardy` strings, so a container-side clipboard shim would never be invoked. The OSC 52 sequence did not reach the host clipboard because the terminal path between the sandbox and the host drops or does not implement it.

The constraints are: no recreation of existing environments, no state volume, no extra host mounts, no implicit credentials, and no workspace pollution. Mounts and network mode are fixed at creation (ADR-0006), so a host-side broker socket cannot be added to an existing environment.

## Options considered

1. **Container-side daemon plus native clipboard shims** — installs `wl-copy`/`xclip`/`xsel`/`pbcopy` shims in the sandbox and streams payloads over a sidecar. Rejected: OpenCode never calls these tools, so the shims are dead code; it also adds container-side files and a process that must be installed and cleaned up.
2. **Host-side OSC 52 filter on the launch output stream** — decode OSC 52 sequences as they pass through the CLI, write the payload with a host clipboard tool, and remove the sequence. Pass other output through unchanged. If no host tool exists, or the write fails, leave the original sequence untouched so a capable terminal can still handle it.
3. **File bridge in the mounted workspace** — rejected: it pollutes the project directory and can leak clipboard data into a shared mount.

## Decision

Use option 2. `internal/clipboard` provides a streaming writer that recognizes OSC 52 (`ESC ] 52 ; targets ; base64` terminated by BEL or `ESC \`), decodes the payload, and applies it with the host clipboard tool for the platform (Wayland `wl-copy`, X11 `xclip`/`xsel`, WSL/Windows `clip.exe`, macOS `pbcopy`). `Manager.Launch` wraps the agent's stdout when a filter is configured and flushes partial sequences when the stream ends.

The filter is best-effort and one-way. It never reads the host clipboard, never installs tools or shims in the sandbox, never mounts anything, and never persists or logs clipboard payloads. If no host tool is found, `Wrap` returns the original writer unchanged. If a write fails, the original sequence is forwarded. Clear sequences (empty payload) are consumed but do not clear the host clipboard, so an agent clearing its own terminal selection cannot wipe the user's clipboard. Payload size and buffered sequences are bounded.

## Consequences

- Existing environments are untouched; no container is recreated and no config version changes.
- Copy works even when the intervening terminal drops OSC 52, because the payload is applied by the host tool before the sequence reaches that terminal.
- Hosts without a supported clipboard tool keep the previous behavior (the sequence passes through) and are not blocked from launching.
- Only OSC 52 is bridged. Agents or terminals that copy through another mechanism are out of scope until they are shown to be supported.
- Clipboard payloads are transient process memory only; there is no read-back path and no audit trail by design.
- Compliance: unit tests cover parsing, split writes, both terminators, pass-through, write failure, clear sequences, size limits, host command selection, and manager wiring; no Podman or Docker is required.

## Links

- Requirements: R-25
- Design: SDD.md §4.2, §4.3, §4.7, §4.8, §4.10, §8 Q-10, §10.1 U-20
- Tasks: T-49, T-50
- Related: ADR-0006 (no extra mounts or recreation), ADR-0009 (no host credential sharing)
