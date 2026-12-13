# Architecture Decision Records

Accepted decisions are append-only and numbered. Do not edit an accepted ADR; create a new one that sets `Status: Superseded by ADR-nnn` and link it. Each lasting choice made while closing an open question in `SDD.md` §8 gets a record here, linked from that section.

## Template

```md
# ADR-nnn: Short decision title

- Status: Proposed | Accepted | Superseded by ADR-nnn
- Date: YYYY-MM-DD
- Question: Q-nn from SDD.md §8
- Decision owner: TBD

## Context
What forces make this decision necessary?

## Options considered
1. Option — trade-off.
2. Option — trade-off.

## Decision
What will be done.

## Consequences
What becomes easier, what becomes harder, and how compliance is verified.

## Links
Requirements / design elements / tests affected.
```

## Accepted decisions

| ADR | Decision | Question | Status |
| --- | --- | --- | --- |
| [ADR-0001](0001-adapter-declared-compatibility.md) | Adapter-declared compatibility | Q-05 | Accepted |
| [ADR-0002](0002-v1-base-images.md) | v1 base images | Q-03 | Accepted |
| [ADR-0003](0003-in-sandbox-auth.md) | In-sandbox OpenCode authentication principle | Q-04 | Superseded by ADR-0009 (CLI mechanism only) |
| [ADR-0004](0004-state-volumes-and-recreation.md) | State volumes and consent-gated recreation | Q-02 | Superseded by ADR-0006 |
| [ADR-0005](0005-no-network-policy-in-v1.md) | No network policy or enforcement in v1 | Q-01 | Accepted |
| [ADR-0006](0006-directory-environments-no-state-volume.md) | Directory-scoped environments without a state volume | Q-02 | Accepted — supersedes ADR-0004 |
| [ADR-0007](0007-global-config-defaults.md) | Global provider preference and creation defaults | Q-06 | Accepted (refined by ADR-0010) |
| [ADR-0008](0008-directory-inheritance-and-names.md) | Inherited directory environments, explicit defaults, and animal names | Q-07 (refines Q-02/Q-06) | Accepted |
| [ADR-0009](0009-in-sandbox-auth-without-auth-command.md) | In-sandbox authentication without an `auth` command | Q-04 | Accepted — supersedes ADR-0003's CLI mechanism |
| [ADR-0010](0010-docker-provider-and-active-provider.md) | Docker provider and global active-provider isolation | New scope decision | Accepted |
| [ADR-0011](0011-auto-provider-selection.md) | Auto provider selection resolves and persists a concrete provider | Q-09 | Accepted |
| [ADR-0012](0012-host-osc52-clipboard.md) | Host-side OSC 52 clipboard forwarding | Q-10 | Accepted |
| [ADR-0013](0013-configurable-clipboard.md) | Configurable host clipboard forwarding | Q-11 | Accepted |
| [ADR-0014](0014-claude-code-agent.md) | Claude Code agent support | Scope extension | Accepted |

Notes:

- ADR-0003's in-sandbox authentication principle remains active; ADR-0009 supersedes only its removed `auth` CLI command. Login happens through the agent or `shell`/`exec`.
- ADR-0004 is retained for history and is superseded by ADR-0006; no state-volume behavior is part of v1.
- ADR-0007 is refined by ADR-0010: the stored provider is the global active provider, Docker becomes executable, and the earlier inert-Docker behavior is superseded. Other-provider environments stay stored but are blocked from selection and operations.
- ADR-0010 front matter says "New scope question (not in original Q-01…Q-07)"; SDD §8 assigns this as Q-08 and is authoritative for the question id. ADR-0010 links predate D-01…D-05 being cataloged in SDD §10.1.
- ADR-0011 refines ADR-0010: `auto` is accepted as input but resolves to and persists a concrete active provider (Podman preferred, then Docker). No ongoing runtime fallback or dynamic active-provider flip occurs after resolution.
- ADR-0012 adds a host-side OSC 52 filter for clipboard forwarding. It does not change sandbox mounts, container creation, config versions, or provider behavior.
- ADR-0013 refines ADR-0012: forwarding is a persisted global `on`/`off` setting (default `on`) managed by `config clipboard`, with no environment or mount changes.

