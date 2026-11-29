# ADR-0005: No network policy or enforcement in v1

- Status: Accepted
- Date: 2026-11-28
- Question: Q-01 from `SDD.md` §8
- Decision owner: Project owner

## Context

A normal Podman container can reach network destinations available to the host through the default bridge/NAT; `-p` only publishes a container port **inbound** to the host. A config file listing allowed destinations neither grants nor blocks access, so advertising it as a restriction would be a false security claim.

The v1 work had added `ports ls/add/rm` and an `internal/network` rule model. The project owner decided that this management surface is unnecessary: containers already have default network access, and v1 should not claim to restrict it.

## Options considered

1. **Keep `ports` as informational notes with a warning** — preserves the CLI surface, but still suggests that rules mean something and leaves users expecting enforcement.
2. **Implement host firewall or isolated-network enforcement** — real egress control, but requires host privileges and environment-specific setup that cannot be guaranteed for rootless Podman v1.
3. **Use an allowlisting proxy** — simple for HTTP(S), but raw sockets bypass it, so it cannot be a security boundary.
4. **Remove the rule model, commands, and enforcement claims** — smallest honest v1 surface; network access follows Podman defaults, and any future restriction needs a new ADR and tests.

## Decision

v1 has **no per-environment network policy, rule model, `ports` commands, or outbound enforcement**:

- Containers use Podman's default networking. STDIO MCP servers need no port rule; HTTP/SSE MCP servers reach whatever host or network services are already reachable from that container without an Opodman Code port rule.
- Podman `-p` is not used. It is inbound publishing and is never described as outbound control.
- The CLI, config schema, `SandboxConfig`, and provider contract contain no network-rule fields. A legacy `network` JSON field is preserved as an unknown field on load/write but is ignored by the application.
- The documentation makes no network-isolation or restriction claim. R-13, IF-07, ENT-04, U-09, I-09, and CMP-06 are removed from the owning artifacts.
- Future enforcement requires a new ADR, updated requirements/design, and connectivity tests before any restriction is advertised.

## Consequences

- Users are not misled into believing that `ports add` protects the host or limits a container.
- Containers retain default network access. Host file reads, host credential access, and inbound published ports remain separately controlled: none are granted by this decision.
- The code surface is smaller and the config remains forward-compatible by preserving, but not acting on, stale `network` fields.
- Compliance is verified by U-01 (legacy fields preserved and inert), U-10 (`ports` is an unknown command), the unit suite, and documentation review; no I-09 connectivity test is claimed.

## Links

- Requirements: R-03, R-05, R-07, R-14, R-18; R-13 removed
- Design: `SDD.md` §4.3, §4.5, §4.7, §4.10, DR-006, §8 Q-01
- Verification: U-01, U-10
