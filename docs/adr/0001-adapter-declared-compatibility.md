# ADR-0001: Adapter-declared compatibility

- Status: Accepted
- Date: 2026-11-28
- Question: Q-05 from `SDD.md` §8
- Decision owner: Project owner

## Context

Core must reject unsupported agent, provider, and base-image combinations before creating or starting a sandbox. A static compatibility matrix in core would force core changes whenever an adapter is added, conflicting with the ports/adapters constraint. Deferring checks would allow unsupported combinations to reach container creation.

## Options considered

1. Adapter-declared capabilities — adapters declare what they support; the registry combines declarations and validates before sandbox creation.
2. Static matrix in core — simple to read, but core gains adapter-specific knowledge and every new adapter edits lifecycle code.
3. Defer checks — fastest initially, but unsupported combinations can reach sandbox creation and produce late, confusing failures.

## Decision

Compatibility is adapter-declared. Agent and provider adapters expose the combinations they support; registries validate a requested combination against those declarations before any sandbox is created or started. Core owns the validation flow, not the compatibility facts. Unsupported combinations fail explicitly with no fallback.

## Consequences

- Adding an agent or provider remains additive; core lifecycle code does not change.
- Adapter interfaces gain a small capability/declaration method that must stay stable.
- Compatibility facts live beside adapters and need unit tests in U-04/U-05.
- A new base-image family needs an adapter declaration before it can be selected.

## Links

- Requirement: R-16
- Design: §4.3, §4.7, DR-003, DR-011, CMP-07/08, IF-02/03
- Verification: U-04, U-05
