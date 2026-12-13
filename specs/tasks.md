# Tasks: Opodman Code v1

| Field | Value |
| --- | --- |
| Status | In progress — v1 maintained through ADR-0013 (configurable clipboard forwarding) |
| Role in SDD | **Ordered work** artifact. Requirements: `requirements.md`. Design: `SDD.md`. |

Rules: one task at a time, in dependency order; add unit tests when behavior is testable without Podman or Docker; `[x]` only when the done condition and verification ids pass; update the owning artifact in the same change; write an ADR before treating an SDD §8 question as decided; append follow-up tasks instead of silently widening scope. Requirement ids reference `requirements.md`; U/I/D ids reference `SDD.md` §10.

## Phase 0 — Resolve blocking questions

- [x] T-00 Resolve Q-03 (supported base images + default), Q-05 (compatibility model), Q-04 (in-sandbox auth), Q-02 (persistence strategy), Q-01 (network enforcement), Q-06 (global defaults), Q-07 (inheritance/selection/names) as needed by their phase. **Done:** Q-05 ADR-0001; Q-03 ADR-0002; Q-04 ADR-0009 (supersedes ADR-0003's CLI mechanism); Q-01 ADR-0005; Q-02 ADR-0006 supersedes ADR-0004; Q-06 ADR-0007; Q-07 ADR-0008 (nearest covering directory, explicit defaults, `whoami`, animal names, environment metadata). Affected artifacts updated.

## Phase 1 — Foundation (depends on T-00 for Q-03/Q-05)

- [x] T-01 Initialize Go module and Cobra root command. Refs R-05. **Done:** `go build ./...` and `go test ./...` pass; U-10 covers root parsing.
- [x] T-01A Add GitHub Actions unit-test workflow using `go-version-file: go.mod`. Refs R-18. Depends on T-01. **Done:** `.github/workflows/test.yml` runs `go test ./...` on push/PR with no Podman dependency; integration tests stay gated.
- [x] T-01B Implement runtime detection module: probe Podman first, report Docker as unsupported, no fallback. Refs R-20. Depends on T-01. **Historical/superseded by ADR-0010 and T-43…T-46:** Docker is now executable when active, the inactive runtime is diagnostic only, and no fallback remains. U-11 passes with injected probes, without Podman or Docker.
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

## Phase 4 — OpenCode integration (depends on Phase 3; Q-04 resolved in ADR-0009, superseding ADR-0003's CLI mechanism)

- [x] T-12 Implement in-sandbox OpenCode install, verification, configure, version, and launch. Refs R-09. **Done:** I-06 passes with a real persistent container; unit tests cover Debian/Alpine install steps, skip-if-present, configure, version, argv/stdio launch, manager ensure/launch, and CLI launch forms.
- [x] T-13 Implement deliberate in-environment auth guidance/mechanism. Refs R-09. **Historical/superseded by ADR-0009:** ADR-0003's `auth` command was removed with the setup-era CLI; no `auth` command is registered in v1. Its in-sandbox principle remains, and login happens through OpenCode via `shell`/`exec`; tests still prove no credential injection and no host credential paths.
- [x] T-12A Store OpenCode binary, config, credentials, caches, and user tool prefixes on `/state`; keep only core image + bootstrap prerequisites in the container layer. Refs R-09, R-11, R-19, R-21. Depends on T-10A. **Done:** U-12 passes in `internal/agent/opencode/opencode_test.go`, `internal/environment/manager_test.go`, and `cmd/exec_test.go`: historical volume-backed paths in install/configure/launch, `HOME`/`XDG_*`/tool prefixes propagated to commands and shells, declarative package manifest applied idempotently per container; gated I-13 proved tools and config survived recreation. This task is superseded by ADR-0006; there is no state volume and no `auth` command.

## Phase 5 — Filesystem authorization (depends on Phase 3; T-00 for Q-02)

- [x] T-14 Implement canonicalization, symlink/traversal/overlap/conflict validation, and per-env mount authorization. Refs R-03, R-12. Depends on T-07A. **Done:** U-07 and U-08 pass in `internal/volumes/volumes_test.go` and `internal/environment/manager_test.go`: existing absolute directories are canonicalized, symlink/traversal/sensitive paths are rejected, host/target overlaps and reserved destinations fail, and authorizations are scoped to one environment.
- [x] T-15 Wire `volumes ls/add/rm` and cwd launch authorization guidance. Refs R-05, R-12. Depends on T-14. **Done:** U-10 passes in `cmd/volumes_test.go` and `cmd/launch_test.go`: authorization is per-env, `.`/absolute launch paths are resolved against stored mounts, and unauthorized paths fail with `volumes add` guidance without starting a sandbox; gated I-07/I-08 pass in `internal/sandbox/podman/mount_integration_test.go` (`internal/sandbox/podman/lifecycle_test.go` covers `:Z` argv).
- [x] T-16 Implement consent-gated recreation that reattaches the state volume; enumerate preserved/lost data. Refs R-11, R-19. Depends on T-10A, T-12A, T-15. **Done:** ADR-0004 linked; U-12 passes in `internal/environment/manager_test.go` and `cmd/env_test.go` (plan lists preserved `/state` + host bind data and lost writable-layer data, `--yes` required, config saved only after replacement exists); gated I-12/I-13 pass in `internal/environment/recreation_integration_test.go`: declining changes nothing, consented recreation reattaches state, keeps new host mounts, loses writable-layer data, and leaves unrelated containers untouched.

## Phase 6 — Network scope (closed by ADR-0005)

- [x] T-17 Remove the per-environment rule model and `ports ls/add/rm` from v1. Refs R-03, R-05. Depends on T-00. **Historical/superseded by T-30/T-31:** Q-01 is answered by ADR-0005; U-01 and U-10 passed for removing rule/port commands. A later directory-launcher task reintroduced `network` as a creation-time setting; there are still no network rules, port commands, or outbound enforcement.
- [x] T-18 Close outbound enforcement and MCP transport handling as out of scope for v1. Refs R-03. Depends on T-17. **Done:** ADR-0005 linked; no enforcement is claimed, no I-09 is required; Podman default networking and STDIO/HTTP/SSE MCP behavior are documented in `SDD.md` §4.5 and §4.10.

## Phase 7 — Hardening and documentation (depends on Phases 1–6)

- [ ] T-19 Review all error paths for actionable diagnostics and no implicit fallbacks. Refs R-17. **Superseded by T-30…T-38; retained for history and not an acceptance criterion.**
- [x] T-20 Run full unit suite and gated integration suite. Refs R-18. **Done:** `go test ./...`, `go vet ./...`, and `go build ./...` pass without Podman; all I-01…I-08 and I-10…I-14 pass in `go test -tags=integration ./...` with Podman.
- [ ] T-21 Verify persistence, migration, and no-unrelated-container claims; update `SDD.md` §10 evidence. Refs R-02, R-11, R-18. **Superseded by T-30…T-38; retained for history and not an acceptance criterion.**
- [x] T-22 Complete `README.md` install/usage docs and cross-artifact consistency review. Refs R-05. **Done:** `README.md` links [`docs/installation.md`](docs/installation.md) with build/install/launch/test/uninstall commands matching the CLI; SDD reviewer found no stale ids or drift across `requirements.md`, `SDD.md`, and this file.

## Phase 8 — Directory launcher redesign (depends on T-00; supersedes state-volume behavior)

Legacy state-volume tasks T-05, T-07A, T-10A, T-12A, T-13, T-15, T-16, T-19 and T-21 are retained for history but superseded by T-30…T-38. They are not acceptance criteria for the redesigned v1.

- [x] T-30 Version global config to v2 with creation defaults and a canonical-directory → environment pointer map. Refs R-06, R-14, R-22. Depends on T-00. **Done:** U-01 and U-14 pass: v1 configs migrate to v2 without losing unknown fields, defaults validate, stale/invalid pointers are reported, and nothing is written into project directories.
- [x] T-31 Version environment config to v3 with root directory, effective `/workspace` mount, network mode, and creation metadata; remove state-volume and recreation fields. Refs R-02, R-11, R-21, R-24. Depends on T-30. **Done:** U-13 and U-16 pass: new schema validates, legacy state-volume configs are skipped with an actionable error, names allow Docker-style `_`, and metadata is mirrored in container labels.
- [x] T-32 Implement directory canonicalization (symlink resolving) and descendant→`/workspace/<relative>` mapping. Refs R-12. Depends on T-31. **Done:** U-07, U-08 and U-15 pass without Podman: symlinks resolve, traversal/sensitive paths fail, and escaping descendants are rejected.
- [x] T-33 Implement animal-name generation with collision checks and `--name` override. Refs R-04, R-24. Depends on T-31. **Done:** U-16 passes: generated names match `adjective_animal`, repeated generation avoids existing names, and explicit names validate.
- [x] T-34 Implement covering-directory selection: `--env` override, exact pointer, deepest ancestor, same-scope default, ambiguity/stale errors, and pointer recording. Refs R-05, R-06, R-17. Depends on T-32, T-33. **Done:** U-02, U-03, U-13 and U-15 pass: nested trees, overrides, multiple envs per directory, stale pointers, and no implicit fallbacks are covered.
- [x] T-35 Rework environment manager for directory creation/list/inspect/use/remove without volumes or recreation; remove provider volume operations. Refs R-02, R-03, R-07, R-11, R-24. Depends on T-31, T-34. **Done:** U-04, U-12 and U-13 pass; `env rm` removes only the owned container/config, clears all pointers to it, and host files are untouched.
- [x] T-36 Rework CLI surface: no-arg help, path launch with creation prompts/flags, scoped `env create/ls/use`, `whoami`, `config`, and removal of obsolete commands. Refs R-04, R-05, R-17, R-22. Depends on T-35. **Historical/superseded by ADR-0010 and T-43…T-46:** U-10, U-11, U-14 and U-15 passed for the CLI surface; the inert-Docker behavior was replaced by executable Docker with active-provider isolation. `whoami` output includes name/scope/status.
- [x] T-37 Move OpenCode state from `/state` to the container writable layer and keep `shell`/`exec` workdir correct for root and descendants. Refs R-09, R-21. Depends on T-35. **Done:** U-04, U-08 and I-06 pass: no `/state` paths remain, install/config/launch use container-local HOME/XDG/PATH, and workdir is never hardcoded when no mount exists.
- [x] T-38 Update docs and gated integration suite for the directory launcher. Refs R-18, R-20, R-23. Depends on T-36, T-37. **Done:** `README.md` and `docs/installation.md` describe first launch, inheritance, `env use`, `whoami`, `config`, network modes, and container-only deletion; `go test ./...`, `go vet ./...`, `go build ./...`, and gated I-01…I-08/I-10…I-14 pass.

## Phase 9 — Environment discovery and removal clarity

- [x] T-39 Make per-directory environment selection discoverable and explicit. Refs R-05, R-06, R-11, R-17, R-18. Depends on T-38. **Done:** U-10 and U-17 pass: `env use NAME [PATH]` changes the stored environment for that canonical directory without touching sandboxes; `env ls/list [PATH]` lists covering environments and marks the one in use with a visible `current` indicator (including for `$PWD` when no path is given); `env rm/remove NAME` removes only the owned container and config and clears pointers (later refined by T-42 with typed `yes`; `--force` bypass); docs and specs describe these commands and aliases; `go test ./...`, `go vet ./...`, and `go build ./...` pass.

## Phase 10 — Final review corrections

- [x] T-40 Fix the high/medium findings from the final spec review. Refs R-05, R-06, R-07, R-08, R-12, R-17, R-18. Depends on T-39. **Done:** U-07, U-08, U-12, U-15, U-16 and U-17 pass: relative and absolute parent traversal are rejected; directory depth counts path components; attach/remove verify every label from the environment config and return a distinct ownership-mismatch error instead of treating a mismatched container as absent; `env ls/list` honors `--env`, leaves ambiguous lists unmarked with guidance, and reports stale pointers after printing candidates; ADR status, SDD, requirements, and guides are aligned; `go test ./...`, `go vet ./...`, and `go build ./...` pass with gated integration unchanged.

## Phase 11 — Auth spec alignment

- [x] T-41 Align auth specs with the removed `auth` command. Refs R-05, R-09, R-17, R-18. Depends on T-40. **Done:** ADR-0009 records that ADR-0003's in-sandbox principle remains but its CLI mechanism is removed; requirements, SDD, task history, ADR index, and guides no longer describe `opodmancode auth` as available; login is through OpenCode via `shell`/`exec`; U-10 asserts the command is absent and I-06 covers in-sandbox persistence; `go test ./...`, `go vet ./...`, and `go build ./...` pass.

## Phase 12 — Typed removal confirmation

- [x] T-42 Replace the `--force`-only removal guard with an interactive typed-`yes` confirmation. Refs R-05, R-11, R-17, R-18. Depends on T-41. **Done:** `env rm/remove NAME` prompts for `yes` and leaves everything untouched when declined or unreadable; `--force` remains the non-interactive bypass; U-10 covers prompt, decline, and confirmation; requirements, SDD (v1.5), guides, and AGENTS.md are aligned; `go test ./...`, `go vet ./...`, and `go build ./...` pass.

## Phase 13 — Docker provider and active-provider isolation (ADR-0010)

- [x] T-43 Close Q-08 and align the owning artifacts with ADR-0010. Refs R-04, R-05, R-06, R-08, R-18, R-20, R-22, R-23. **Done:** SDD v1.6 records Docker as executable, global active-provider isolation, active-runtime checks, and `--provider` mismatch rejection; requirements R-20/R-22/R-23 no longer describe Docker as inert or Podman-only; SDD §§7–10 add Q-08, DR-016, U-18/U-19 and D-01…D-05; no code task is marked complete by this documentation task.
- [x] T-44 Implement the Docker sandbox adapter and register OpenCode/Docker compatibility. Refs R-01, R-08, R-15, R-16, R-18. Depends on T-43. **Done:** U-05 and U-19 pass without Docker: Docker argv/labels/no-`--rm`/mount/network/ownership behavior and OpenCode/Docker compatibility declarations are unit-tested; a separately gated Docker integration suite covers D-01…D-05 but is not required for this unit done condition.
- [x] T-45 Make the global active provider authoritative in config, runtime detection, and environment core. Refs R-14, R-20, R-22. Depends on T-43. **Done:** U-01, U-11 and the core portions of U-18 pass without Podman/Docker: the config schema treats provider as the active provider, the active runtime is required, the inactive runtime is diagnostic only, no fallback exists, manager/Get/List and resolver return `ErrProviderBlocked` for inactive-provider environments, and blocked lifecycle operations make no sandbox changes. CLI verification U-14 is completed by T-46.
- [x] T-46 Wire CLI provider switching, listing, selection, and mismatch rejection. Refs R-04, R-05, R-06, R-17. Depends on T-44 and T-45. **Done:** U-10, U-15, U-17 and U-18 pass without Podman/Docker: `config provider` validates the active runtime before saving and reports the inactive runtime as diagnostic only, `env ls/list` filters to the active provider, `whoami`/`env use`/`launch`/`shell`/`exec`/`env inspect`/lifecycle/removal produce actionable `ErrProviderBlocked` errors, and `--provider` mismatches fail before sandbox changes without switching providers.
- [x] T-47 Update guides and verify the complete feature. Refs R-18, R-20, R-23. Depends on T-46. **Done:** `README.md` and `docs/installation.md` describe both providers, active-provider switching/isolation, active-runtime requirement, and separate gated integration suites; `go test ./...`, `go vet ./...`, and `go build ./...` pass; gated Docker integration (`go test -count=1 -tags='integration docker' ./...`) passed with Docker enabled; Podman gated suite (`go test -count=1 -tags=integration ./...`) compiled and skipped cleanly because Podman is not installed in this environment; `/sdd.review` (session `ses_dd1f434bcffeIdIv5vII56yJ8N`) found no spec-drift/hard-rule violations for T-43–T-47.

## Phase 14 — Auto provider resolution (ADR-0011)

- [x] T-48 Add `auto` provider resolution that persists a concrete provider. Refs R-04, R-17, R-20, R-22. Depends on T-47. **Done:** ADR-0011 records the decision; `config provider auto` and fresh default resolution pick Podman if available else Docker and persist the concrete provider; neither-runtime case fails actionably before saving; active-provider isolation/no ongoing fallback remain unchanged; CI workflow builds the binary and smoke-tests CLI on Docker-only and Podman-only runners (Docker-only smoke validated locally on this Docker-only machine; Podman-only job configured in workflow); `go test ./...`, `go vet ./...`, `go build ./...` pass.

## Phase 15 — Host clipboard forwarding (ADR-0012)

- [x] T-49 Close Q-10 with a clipboard approach that works with existing environments. Refs R-25, R-03, R-18. Depends on T-48. **Done:** ADR-0012 records that OpenCode emits OSC 52 and never calls native clipboard tools, so container-side shims are rejected; requirements R-25, SDD §§1–5, 7–10 (Q-10, DR-017, CMP-11, IF-09, ENT-07, U-20), and the ADR index are aligned; no recreation, mounts, credentials, or workspace writes are introduced.
- [x] T-50 Implement the host-side OSC 52 filter and wire it into agent launch. Refs R-25, R-15, R-18. Depends on T-49. **Done:** `internal/clipboard` parses BEL/ST-terminated OSC 52 across split writes with bounded buffering, selects a platform host tool, passes through non-clipboard output, missing-tool cases, and write failures, and never logs payloads; `Manager.Launch` wraps and flushes stdout through an injected `ClipboardFilter`; U-20 passes without Podman/Docker; `go test ./...`, `go vet ./...`, and `go build ./...` pass.

## Phase 16 — Configurable clipboard forwarding (ADR-0013)

- [x] T-51 Add a persisted `on`/`off` clipboard setting and apply it to launch. Refs R-25, R-26, R-22, R-18. Depends on T-50. **Done:** ADR-0013 records the decision and refines ADR-0012; global config v2 gains `clipboard` defaulting to `on` with validation and unknown-field preservation; `config clipboard on|off` persists the value and rejects unsupported values without saving; the manager injects the filter only when enabled; U-21 passes without Podman/Docker; `go test ./...`, `go vet ./...`, and `go build ./...` pass.

## Definition of done for the project

All active (non-superseded) tasks `[x]`, all U/I checks passing, all questions Q-01…Q-11 resolved by ADRs, superseded state-volume behavior absent from code/docs, and no drift between requirements, design, tasks, and code. Gated Podman and Docker integration suites are run for enabled providers before final acceptance.

## Phase 17 — Multi-environment removal

- [x] T-52 Allow `env rm/remove` to remove multiple environments in one command. Refs R-05, R-11, R-17. Depends on T-42. **Done:** `env rm/remove NAME...` accepts one or more names, prompts once with the full name list (or `--force`), removes each owned container/config, clears pointers for each removed environment, prints a per-environment removal result, and reports failures per name without touching unrelated environments; existing removal tests and `TestEnvRemoveMultipleNames` pass (U-10).

## Phase 18 — Stop on exit

- [x] T-53 Add global `stop_on_exit` config for launch, shell, and exec. Refs R-05, R-10, R-14, R-17, R-22. Depends on T-38. **Done:** Global config stores `stop_on_exit` (`on`/`off`, default `off`) with validation/unknown-field preservation; `config stop-on-exit on|off` and config display/edit expose it; when enabled, launch/shell/exec stop the owned environment sandbox after exit (using a non-cancelled context) and report stop failures without masking the original command error; `TestShellStopOnExitStopsSandbox` and `TestExecStopOnExitStopsSandbox` pass.

## Phase 19 — Claude Code agent

- [x] T-54 Add Claude Code agent support alongside OpenCode. Refs R-01, R-04, R-05, R-09, R-16, R-19, R-24. Depends on T-04, T-12. **Done:** ADR-0014 records the scope/compatibility decision; config/CLI accept `claude-code` as an agent; `internal/agent/claudecode` implements the Agent/EnvProvider contract (in-sandbox npm install, version check, launch, git config) for supported images/providers; registries wire OpenCode and Claude Code; unit tests pass without Podman/Docker. **Assumption:** Claude Code is installed via `npm install -g @anthropic-ai/claude-code` and launched as `claude` (documented in ADR-0014); real-provider integration verification remains gated.
