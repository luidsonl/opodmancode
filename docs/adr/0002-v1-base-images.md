# ADR-0002: v1 base images

- Status: Accepted
- Date: 2026-11-28
- Question: Q-03 from `SDD.md` §8
- Decision owner: Project owner

## Context

Base images are a validated per-environment setting. Core must not hardcode a distro or assume one package manager, but v1 needs a bounded set so image validation, OpenCode installation, and documentation are testable. Supporting every requested distro at once would multiply install paths without evidence of need.

## Options considered

1. Debian default plus Alpine — two images cover glibc/apt and musl/apk with a small matrix.
2. Debian, Ubuntu, Alpine, and Arch — broader user choice, but four package/runtime paths to implement and verify.
3. Debian only — smallest surface, but no distro choice and no musl validation.

## Decision

v1 supports `debian:12-slim` as the default and `alpine:3.20` as the alternative. Each environment stores a supported image identifier with a concrete tag or digest. Arbitrary image strings are rejected in core. Ubuntu and Arch require a later ADR before they are advertised.

## Consequences

- Agent adapters own distro-specific install and configuration steps for apt and apk.
- Core validates only against the declared supported set.
- U-06 verifies accepted and rejected image identifiers.
- Adding another distro is an additive adapter/registry change plus a spec update.

## Links

- Requirement: R-19
- Design: §4.5, DR-007, ENT-02
- Verification: U-06
