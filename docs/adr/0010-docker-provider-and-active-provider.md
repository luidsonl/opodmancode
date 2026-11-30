# ADR-0010: Docker provider and active-provider isolation

- Status: Accepted
- Date: 2026-11-30
- Question: New scope question (not in original Q-01…Q-07)
- Decision owner: Project owner

## Context

v1 shipped OpenCode + Podman only. Docker detection existed as diagnostics, and `config provider docker` stored an inert preference that failed at use. Users want Docker as a real, configurable provider. They also want provider isolation: once the active provider is Docker, Podman environments must not be selectable; once Podman is active, Docker environments must not be selectable.

This is a lasting, hard-to-reverse scope change that conflicts with ADR-0007's "Docker preference is inert until an adapter exists" behavior and with the original "v1 supports only OpenCode + Podman" scope.

## Options considered

1. **Per-environment provider with mixed selection** — flexible, but violates the requested isolation and makes runtime/ownership behavior ambiguous.
2. **Global active provider with environment conversion** — risky; Podman and Docker containers are different runtimes and conversion is not reliable.
3. **Global active provider with blocked other-provider environments** — chosen. Environments keep their config/container identity, but commands only select/list/operate environments whose provider matches the active provider. Switching providers requires the selected runtime to be available.

## Decision

- Add a Docker sandbox adapter implementing `SandboxProvider` with the same ownership-label, no-`--rm`, argv-only, and mount/network invariants as Podman.
- `config provider podman|docker` sets the **global active provider**. The active provider is the only provider that environment commands may resolve, create, list as selectable, or launch.
- Environments whose provider differs from the active provider remain stored and their containers remain untouched, but they are **blocked from selection and lifecycle operations** until the user switches back. `env ls/list` filters to active-provider environments only. `whoami`, `env use`, `launch`, `shell`, `exec`, and lifecycle commands return an actionable blocked-provider error when targeting an inactive-provider environment.
- Runtime detection probes Podman and Docker. The active provider's runtime is required; the other runtime is diagnostic only. There is no fallback to the inactive provider.
- `--provider` on create/launch must match the active provider. A mismatch is an actionable error before any sandbox change; it does not switch providers.
- Supported base images remain `debian:12-slim` and `alpine:3.20`. Network modes remain `default` and `host`, applied at creation by the selected provider.

## Consequences

- Docker becomes a supported executable provider; docs/specs/tests must stop describing it as diagnostic-only/inert.
- Provider isolation is explicit and predictable, but users must switch providers to manage existing environments of the other runtime.
- Existing Podman environments remain valid after switching to Docker; they are not deleted, migrated, or silently used.
- Compliance is verified by unit tests for config/selection/filtering/mismatch/runtime checks and gated integration tests for Docker when available; Podman integration remains gated separately.

## Links

- Requirements: R-01, R-03, R-04, R-05, R-06, R-08, R-14, R-16, R-17, R-20, R-22
- Design: `SDD.md` context/composition/interface/interaction/state/resource/traceability
- Verification: U-01, U-04, U-05, U-10, U-11, U-14, U-15, U-17, new U-18/U-19; I-01…I-14 Podman, new Docker-gated integration IDs as added
