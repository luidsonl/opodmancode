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
| [ADR-0003](0003-in-sandbox-auth.md) | In-sandbox OpenCode authentication | Q-04 | Accepted |
| [ADR-0004](0004-state-volumes-and-recreation.md) | State volumes and consent-gated recreation | Q-02 | Accepted |
| [ADR-0005](0005-no-network-policy-in-v1.md) | No network policy or enforcement in v1 | Q-01 | Accepted |
