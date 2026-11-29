# Tasks: Opodman Code v1

| Field | Value |
| --- | --- |
| Status | In progress — implementation complete through Phase 6; hardening and final verification pending |
| Role in SDD | **Ordered work** artifact. Requirements: `requirements.md`. Design: `SDD.md`. |

Rules: one task at a time, in dependency order; add unit tests when behavior is testable without Podman; `[x]` only when the done condition and verification ids pass; update the owning artifact in the same change; write an ADR before treating an SDD §8 question as decided; append follow-up tasks instead of silently widening scope. Requirement ids reference `requirements.md`; U/I ids reference `SDD.md` §10.

## Phase 0 — Resolve blocking questions

- [x] T-00 Resolve Q-03 (supported base images + default), Q-05 (compatibility model), Q-04 (in-sandbox auth), Q-02 (migration strategy), Q-01 (network enforcement) as needed by their phase. **Done:** Q-05 ADR-0001; Q-03 ADR-0002; Q-04 ADR-0003; Q-02 ADR-0004 (state volume + consent-gated recreation; tools on `/state`, core image only in container); Q-01 ADR-0005 (no v1 rule model, `ports` commands, or enforcement; Podman default networking). Affected artifacts updated.

## Phase 1 — Foundation (depends on T-00 for Q-03/Q-05)

- [x] T-01 Initialize Go module and Cobra root command. Refs R-05. **Done:** `go build ./...` and `go test ./...` pass; U-10 covers root parsing.
- [ ] T-01A Add GitHub Actions unit-test workflow using `go-version-file: go.mod`. Refs R-18. Depends on T-01. **Progress:** workflow added and YAML validated. **Done:** push/PR run `go test ./...` with no Podman dependency; integration tests stay gated.
- [x] T-01B Implement runtime detection module: probe Podman first, report Docker as unsupported, no fallback. Refs R-20. Depends on T-01. **Done:** U-11 passes with injected probes, without Podman or Docker.
- [x] T-02 Implement versioned global config load/write/validate with unknown-field preservation. Refs R-06, R-14. **Done:** U-01 (round trip, version mismatch, unknown fields) and U-03 (active selection) pass.
- [x] T-03 Define `Agent`, `SandboxProvider`, and supporting types in core packages. Refs R-01, R-07, R-09. **Done:** U-04 interface tests pass; core packages import no adapters.
- [x] T-04 Implement agent and sandbox registries with compatibility checks. Refs R-01, R-16. **Done:** U-04 (registry resolution, duplicate/unsupported failures) and U-05 (adapter-declared compatibility) pass.
- [x] T-05 Implement first-run wizard and `init`, registering OpenCode/Podman only. Refs R-04, R-19, R-20. **Done:** U-06, U-10 and U-11 pass; unsupported options are not shown.
- [x] T-06 Add base-image supported set with pinned tags/digests and documented default. Refs R-19. **Done:** ADR-0002 linked; U-06 validates Debian default, Alpine alternative, and rejects arbitrary images.

## Phase 2 — Environments (depends on Phase 1)

- [x] T-07 Implement environment model, per-environment JSON config, and lifecycle commands (`create`, `ls`, `inspect`, `start`, `stop`, `restart`, `rm`). Refs R-02, R-05. **Done:** U-02 passes: stable ids, per-env persistence, reuse without recreation, supported-only choices, consent-gated removal.
- [x] T-08 Implement active environment selection, `--env` override, and list marker. Refs R-06. **Done:** U-03 passes: `env use` has no sandbox side effects, `--env` is one-command only, stale/missing active states error, active removal requires replacement or clear.
- [x] T-07A Add per-environment state volume to config schema with validation and v1→v2 migration. Refs R-02, R-11, R-14. Depends on T-07; Q-02 answered in ADR-0004. **Done:** U-12 passes in `internal/environment/config_test.go`: deterministic volume name/ownership validation, unknown fields preserved, v1 configs migrate without loss.

## Phase 3 — Podman integration (depends on Phase 2; T-00 for Q-02)

- [x] T-09 Implement Podman availability/runtime checks and argv-based process execution with context and signal handling. Refs R-08, R-15. **Done:** U-11 covers availability; executor tests prove argv-only execution, context cancellation, and signal forwarding; no `sh -c` in product code.
- [x] T-10 Implement labelled container creation, inspect, start, stop, restart, remove, exec, shell, and reuse. Refs R-02, R-08, R-10. **Done:** unit tests cover argv/labels/ownership; gated I-01…I-05 and I-11 Podman integration tests pass locally.
- [x] T-11 Implement terminal/TTY forwarding and actionable provider errors. Refs R-15, R-17. **Done:** I-04, I-05 pass with gated Podman exec; unit tests cover auto/forced TTY, stdio forwarding, and provider-error context; §4.8 failure paths updated.
- [x] T-10A Implement labelled state volume lifecycle and attach it at sandbox creation. Refs R-02, R-08, R-11. Depends on T-07A. **Done:** U-12 passes in `internal/sandbox/podman/lifecycle_test.go` and `internal/environment/manager_test.go`: argv-only volume create/inspect/remove, ownership labels enforced, foreign volumes rejected, state mount present in `SandboxConfig`; gated I-13 proves persistence across container recreation.

## Phase 4 — OpenCode integration (depends on Phase 3; Q-04 resolved in ADR-0003)

- [x] T-12 Implement in-sandbox OpenCode install, verification, configure, version, and launch. Refs R-09. **Done:** I-06 passes with a real persistent container; unit tests cover Debian/Alpine install steps, skip-if-present, configure, version, argv/stdio launch, manager ensure/launch, and CLI launch forms.
- [x] T-13 Implement deliberate in-environment auth guidance/mechanism. Refs R-09. **Done:** ADR-0003 linked; `auth` prints adapter-owned instructions and opens an interactive shell; unit tests prove no credential injection and no host credential paths.
- [x] T-12A Store OpenCode binary, config, credentials, caches, and user tool prefixes on `/state`; keep only core image + bootstrap prerequisites in the container layer. Refs R-09, R-11, R-19, R-21. Depends on T-10A. **Done:** U-12 passes in `internal/agent/opencode/opencode_test.go`, `internal/environment/manager_test.go`, and `cmd/exec_test.go`: volume-backed paths in install/configure/launch/auth, `HOME`/`XDG_*`/tool prefixes propagated to commands and shells, declarative package manifest applied idempotently per container; gated I-13 proves tools and config survive recreation.

## Phase 5 — Filesystem authorization (depends on Phase 3; T-00 for Q-02)

- [x] T-14 Implement canonicalization, symlink/traversal/overlap/conflict validation, and per-env mount authorization. Refs R-03, R-12. Depends on T-07A. **Done:** U-07 and U-08 pass in `internal/volumes/volumes_test.go` and `internal/environment/manager_test.go`: existing absolute directories are canonicalized, symlink/traversal/sensitive paths are rejected, host/target overlaps and reserved destinations fail, and authorizations are scoped to one environment.
- [x] T-15 Wire `volumes ls/add/rm` and cwd launch authorization guidance. Refs R-05, R-12. Depends on T-14. **Done:** U-10 passes in `cmd/volumes_test.go` and `cmd/launch_test.go`: authorization is per-env, `.`/absolute launch paths are resolved against stored mounts, and unauthorized paths fail with `volumes add` guidance without starting a sandbox; gated I-07/I-08 pass in `internal/sandbox/podman/mount_integration_test.go` (`internal/sandbox/podman/lifecycle_test.go` covers `:Z` argv).
- [x] T-16 Implement consent-gated recreation that reattaches the state volume; enumerate preserved/lost data. Refs R-11, R-19. Depends on T-10A, T-12A, T-15. **Done:** ADR-0004 linked; U-12 passes in `internal/environment/manager_test.go` and `cmd/env_test.go` (plan lists preserved `/state` + host bind data and lost writable-layer data, `--yes` required, config saved only after replacement exists); gated I-12/I-13 pass in `internal/environment/recreation_integration_test.go`: declining changes nothing, consented recreation reattaches state, keeps new host mounts, loses writable-layer data, and leaves unrelated containers untouched.

## Phase 6 — Network scope (closed by ADR-0005)

- [x] T-17 Remove the per-environment rule model and `ports ls/add/rm` from v1. Refs R-03, R-05. Depends on T-00. **Done:** Q-01 is answered by ADR-0005; U-01 and U-10 pass in `internal/environment/config_test.go` and `cmd/root_test.go`: legacy `network` JSON is preserved but inert, `ports` is an unknown command, and no network fields remain in config, `SandboxConfig`, or the provider contract.
- [x] T-18 Close outbound enforcement and MCP transport handling as out of scope for v1. Refs R-03. Depends on T-17. **Done:** ADR-0005 linked; no enforcement is claimed, no I-09 is required; Podman default networking and STDIO/HTTP/SSE MCP behavior are documented in `SDD.md` §4.5 and §4.10.

## Phase 7 — Hardening and documentation (depends on Phases 1–6)

- [ ] T-19 Review all error paths for actionable diagnostics and no implicit fallbacks. Refs R-17. **Done:** failure-path checklist in `SDD.md` §4.8 satisfied.
- [x] T-20 Run full unit suite and gated integration suite. Refs R-18. **Done:** `go test ./...`, `go vet ./...`, and `go build ./...` pass without Podman; all I-01…I-08 and I-10…I-13 pass in `go test -tags=integration ./...` with Podman.
- [ ] T-21 Verify persistence, migration, and no-unrelated-container claims; update `SDD.md` §10 evidence. Refs R-02, R-11, R-18. **Done:** acceptance checklist items are evidenced.
- [x] T-22 Complete `README.md` install/usage docs and cross-artifact consistency review. Refs R-05. **Done:** `README.md` links [`docs/installation.md`](../docs/installation.md) with build/install/setup/launch/test/uninstall commands matching the CLI; SDD reviewer found no stale ids or drift across `requirements.md`, `SDD.md`, and this file.

## Definition of done for the project

All tasks `[x]`, all U/I checks passing, all questions Q-01…Q-05 resolved by ADRs, and no drift between requirements, design, tasks, and code.
