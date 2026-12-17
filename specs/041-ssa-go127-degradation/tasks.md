# Tasks: SSA Go 1.27 Degradation Fix

**Input**: Design documents from `specs/041-ssa-go127-degradation/` (spec.md, plan.md, research.md, data-model.md, contracts/)
**Branch**: `041-ssa-go127-degradation` | **Date**: 2026-12-13
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/ (all present)

**Organization**: Tasks grouped by user story. Each story is independently testable.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US4)
- File paths are absolute to plan.md Project Structure

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Capture baselines and verify starting state

- [x] T001 Capture pre-change baselines: run `go list -m golang.org/x/tools`, `go test -race -count=1 -short ./...` coverage package percents for `internal/crap`, `internal/provider/goprovider`, `internal/quality`, `internal/aireport`, `internal/taxonomy`, and `gaze crap --format=json ./...` CRAPload/GazeCRAPload numbers; save to task artifact for gate comparison
- [x] T002 Verify starting state: confirm `go.mod` is `go 1.25.0` + `x/tools v0.43.0`, `.github/workflows/test.yml` matrix is `["1.24","1.25"]` in both jobs, and `internal/taxonomy/types.go` / `internal/crap/crap.go` have no `SSADegradedDetails` fields

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared types that all user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [x] T003 [P] Add `SSADegradedPackage` struct in `internal/taxonomy/types.go` with `Package string json:"package"` and `Cause string json:"cause"`, GoDoc, placed near `PackageSummary` (preferred shared location per R3/R4)
- [x] T004 Add `SSADegradedDetails []SSADegradedPackage json:"ssa_degraded_details,omitempty"` and `SSAAllDegraded bool json:"ssa_all_degraded,omitempty"` to `taxonomy.PackageSummary` in `internal/taxonomy/types.go`, preserving existing `SSADegradedPackages` and `SSADegraded`
- [x] T005 Add `SSADegradedDetails []SSADegradedPackage json:"ssa_degraded_details,omitempty"` and `SSAAllDegraded bool json:"ssa_all_degraded,omitempty"` to `crap.Summary` in `internal/crap/crap.go` (single nullability contract per spec-review advisory: plain `bool` + `omitempty`, byte-identical JSON to the contract's `*bool` prose — nil-vs-false never distinguished)
- [x] T006 Add `SSADegradedDetails []SSADegradedPackage` and `SSAAllDegraded bool` to `crap.Options` in `internal/crap/analyze.go` (single nullability contract per spec-review advisory)
- [x] T007 Update `internal/report/schema.go` — add `SSADegradedPackage` definition and `ssa_degraded_details` / `ssa_all_degraded` to `CrapReport` and `QualitySchema` (contracts/degraded-json.md)
- [x] T008a Mirror degraded fields into report pipeline: add `SSADegradedDetails` + `SSAAllDegraded` to `internal/aireport/payload.go` ReportPayload summary (T008 split per file per spec-review advisory)
- [x] T008b Mirror degraded fields into report pipeline: add `SSADegradedDetails` + `SSAAllDegraded` to `internal/aireport/compact.go` compact payload (T008 split per file per spec-review advisory)
- [x] T008c Mirror degraded fields into report pipeline: add degraded carry-through fields in `internal/aireport/runner_steps.go` step results (T008 split per file per spec-review advisory)

**Checkpoint**: Foundation ready — user story implementation can now begin. `go vet ./...` and `go test -race -count=1 -short ./...` pass on foundational types alone (healthy runs produce byte-identical JSON).

---

## Phase 3: User Story 1 — Go 1.27 module gets contract coverage (Priority: P1) 🎯 MVP

**Goal**: Gaze builds SSA for Go 1.27 modules; contract coverage, GazeCRAP, and quadrants populated, no version-gap degradation
**Independent Test**: Build Gaze from this change and run `gaze report ./... --format=json --coverprofile=...` against a Go 1.27 fixture (go 1.27.5 with a 1.27 language feature); verify degraded count 0 and contract coverage non-nil (quickstart.md §2)

### Implementation for User Story 1

- [x] T009 [US1] Bump `go` directive in `go.mod` to `go 1.27.5` (per R1; if `actions/setup-go` offers `1.27` as latest patch, directive pins to vibe-check-validated `1.27.5`)
- [x] T010 [US1] Bump `golang.org/x/tools` to `v0.54.0` (or latest `v0.54.x` patch carrying Go 1.27 support) in `go.mod`, run `go mod tidy`, verify `go list -m golang.org/x/tools` and `go build ./...` on Go 1.27 toolchain
- [x] T011 [US1] Update CI matrix in `.github/workflows/test.yml` — change `go-version: ["1.24", "1.25"]` to `["1.24", "1.25", "1.27"]` in both `unit-and-integration` and `e2e` jobs; keep release-validation guards on `1.25` and threshold check on `1.24` per R2
- [x] T012 [US1] Verify fix on Go 1.27 module: build `gaze` (`go build -o /tmp/gaze ./cmd/gaze`), run `gaze report` and `gaze crap --coverprofile=... --format=json` against Go 1.27 fixture or a downstream consumer clone at `go 1.27.5`; assert SC-001 — zero version-gap degraded packages, `avgContractCoverage` non-nil, quadrant_counts non-zero, no version-gap warning (SC-002)
- [x] T013 [US1] Verify no regression on Go 1.24/1.25: run existing test suite on older fixtures, compare CRAP/GazeCRAP/contract coverage within regression tolerances vs T001 baselines; `CI OK` passes on all three matrix entries (SC-006, SC-007)

**Checkpoint**: US1 fully functional — Go 1.27 modules get contract coverage, older modules unchanged. Dogfood thresholds `38/6/8` unchanged; `gaze crap --format=json ./...` baseline compared, gate not edited.

---

## Phase 4: User Story 2 — Degradation warnings explain why (Priority: P1)

**Goal**: Every degraded-package diagnostic includes the underlying load/build cause, sanitized to one line, on every channel
**Independent Test**: Run against a module where one package intentionally fails SSA; verify stderr warning and report diagnostics both name package and include underlying error text (quickstart.md §3)

### Tests for User Story 2 (write first, ensure they fail before implementation)

- [x] T014 [P] [US2] Unit tests for `sanitizeCause` in `internal/provider/goprovider/contract_test.go` — table-driven: first line only, TrimSpace, 200-rune cap with `…` marker, module-relative path replacement, empty/whitespace → `unknown`, multi-line with stack trace trimmed (contracts/cause-format.md)
- [x] T015 [P] [US2] Contract tests for dual-field alignment and schema: synthetic degraded payload where `SSADegradedPackages` and `SSADegradedDetails` index-aligned, same cardinality, same order; healthy payload byte-identical; schema accepts new fields, old fields unchanged

### Implementation for User Story 2

- [x] T016 [US2] Implement `sanitizeCause(cause string, moduleDir string) string` in `internal/provider/goprovider/contract.go` per research.md R5 — split on `\n` take [0], TrimSpace, `strings.ReplaceAll` moduleDir→`.`-relative, truncate to 200 runes with `…` (depends on T014)
- [x] T017 [US2] Capture cause in `internal/quality/quality.go` — when `buildSSA(testPkg)` fails in `Assess`, sanitize `err` via `sanitizeCause` and store in `PackageSummary.SSADegradedDetails[0].Cause` (single-entry per Assess call, shape matching multi-package container per R4); update warning at `quality.go:132` to use sanitized cause
- [x] T018 [US2] Thread cause in `internal/provider/goprovider/contract.go:analyzePackageCoverage` — on `summary.SSADegraded == true`, read `summary.SSADegradedDetails[0].Cause` into local `degradedDetails` slice alongside `degradedPkgs`; change warning from `warning: SSA degraded for <pkg>, contract coverage unavailable` to `warning: SSA degraded for <pkg>: <cause>, contract coverage unavailable` with sanitized cause
- [x] T019 [US2] Thread cause in `internal/provider/goprovider/contract.go:buildContractCoverageFuncImpl` — collect `degradedDetails` across `pkgPaths` loop, return via `crap.Options.SSADegradedDetails` (Options path per R4, avoids ContractCoverageProvider interface change); also handle load-error source from `packages.Load` errors via same channel
- [x] T020 [US2] Propagate in `internal/crap/analyze.go` — copy `SSADegradedDetails` from `Options` into `Summary.SSADegradedDetails` (same cardinality/order as `SSADegradedPackages`)
- [x] T021 [US2] Render causes in `internal/crap/report.go:writeSSADiagnostics` — list `"<package>: <cause>"` per entry instead of package name alone
- [x] T022 [US2] Render causes in `internal/aireport/render_markdown.go:writeSSACallout` — include cause beside package name in diagnostics section
- [x] T023 [US2] Render causes in `internal/crap/crap.html.tmpl` — degraded packages list shows cause
- [x] T024 [US2] Add per-package cause collection tests via `contractCoverageDeps` injection in `internal/provider/goprovider/contract_test.go` and `internal/crap/analyze_test.go` — inject failing `Assess`, assert `Summary.SSADegradedDetails[].Cause` non-empty, degraded warning captured on `bytes.Buffer` matches `SSA degraded for <pkg>: <cause>` (SC-002)

**Checkpoint**: US1 and US2 both work — Go 1.27 SSA succeeds and any remaining degradation explains why on stderr, text, markdown, HTML, and JSON (SC-003).

---

## Phase 5: User Story 3 — All-degraded flagged as tooling failure (Priority: P2)

**Goal**: When every analyzable package is degraded, header-level tooling-limitation notice and machine-readable flag; suppressed on partial/healthy/external-analyzer
**Independent Test**: Synthesize payload where every package degraded, verify text, markdown, and JSON all carry header/summary flag distinct from per-package list; verify partial-degraded run has no header (quickstart.md §4)

### Implementation for User Story 3

- [x] T025 [P] [US3] Add `SSAAllDegraded` derivation in `internal/crap/analyze.go` — `allDegraded = len(SSADegradedPackages) > 0 && len(SSADegradedPackages) == totalPackagesAttempted` where `totalPackagesAttempted = len(pkgPaths)` in `buildContractCoverageFuncImpl` path; set `Summary.SSAAllDegraded = &true` only when true (nil otherwise for omitempty)
- [x] T026 [P] [US3] Add `SSAAllDegraded` derivation in `internal/aireport` pipeline — compute from `crap.Summary` or from `len(degradedPkgs)+len(healthy)` in runner, thread via `payload.go`/`compact.go`/`runner_steps.go`
- [x] T027 [US3] Text header notice in `internal/crap/report.go` — new `writeAllDegradedHeader` before `--- Summary ---`, wording per contracts/all-degraded.md: `⚠ SSA analysis degraded in all packages — contract coverage and GazeCRAP are unavailable due to a tooling limitation, not a coverage gap.` + per-package list with causes; keep existing `writeSSADiagnostics` for per-package section
- [x] T028 [US3] Markdown callout in `internal/aireport/render_markdown.go` — new `writeAllDegradedCallout` as `> ⚠️` block at top of document before first section, suppressed otherwise; per R6
- [x] T029 [US3] HTML banner in `internal/crap/crap.html.tmpl` when `ssa_all_degraded`
- [x] T030 [US3] Tests for all-degraded flag: synthetic all-degraded payload → `ssa_all_degraded == true` and header/callout present before summary; partial-degraded → flag absent and no header; healthy → both absent; external analyzer path → no SSA diagnostics at all (FR-010, SC-004, contracts/all-degraded.md negative cases)

**Checkpoint**: US1–US3 all work — tooling failure unmistakable, coverage failure distinct. JSON `gaze report` in `GITHUB_STEP_SUMMARY` (`.github/workflows/test.yml:155`) will carry header when all-degraded.

---

## Phase 6: User Story 4 — Anomalous 0% line coverage second look (Priority: P2)

**Goal**: Determine whether `(*Dispatcher).Sessions` 0% anomaly shares SSA root cause or is a distinct coverage-join/path-normalization bug; fix minimal bug if found or document why 0% is correct
**Independent Test**: On the downstream consumer fixture, verify previously-0% function reports non-zero line coverage, or document why 0% is correct (SC-005)

### Implementation for User Story 4

- [x] T031 [US4] Reproduce anomaly: on Go 1.27 fixture (or downstream consumer clone), run `go test -coverprofile=coverage.out ./...` for ground truth, then `gaze crap --coverprofile=coverage.out ./... --format=json` and compare; check `(*Dispatcher).Sessions` and similar previously-0% functions (FR-011, quickstart.md §6)
- [x] T032 [US4] Triage: if toolchain bump (Phase 3) already resolved 0% (non-zero after fix), document evidence and close with no further code change (R7 step 2 satisfied, SC-005 alternative)
- [x] T033 [US4] If anomaly persists, audit `internal/crap/coverage.go` — `funcCoverage` block-to-function overlap, `findFunctions` AST extents, `resolveFilePath` profile→file mapping, `internal/crap/analyze.go:computeScores` join; known risks: `resolveFilePath` `""` silent drop, `findFunctions` fresh parse FileSet, `funcCoverage` early-break on `profile.Blocks` order
- [x] T034 [US4] If distinct join bug found, fix under FR-012/FR-013 — minimal change so unaffected functions’ CRAP/GazeCRAP/contract coverage unchanged, add regression test in `internal/crap/coverage_test.go` that would fail if 0% misreporting returned; if no bug (0% is correct measurement), document with evidence per SC-005

**Checkpoint**: US4 resolved — either fixed or documented with evidence. No scope creep beyond coverage-join/path-normalization paths.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Docs, schema, and CI parity

- [x] T035 [P] Update JSON schema docs and references — `docs/reference/json-schemas.md` with `ssa_degraded_details` and `ssa_all_degraded`, `internal/report/schema.go` already done in T007 but verify example payloads
- [x] T036 [P] Update install/CI docs if needed — `README.md` install steps (Go 1.27 toolchain note), `docs/guides/ci-integration.md` if matrix change affects consumers
- [x] T037 Update `AGENTS.md` Recent Changes entry for this feature (toolchain bump, cause-bearing diagnostics, all-degraded flag, matrix)
- [x] T038 File website issue in `unbound-force/website` for new JSON fields (`ssa_degraded_details`, `ssa_all_degraded`) and toolchain docs
- [x] T039 Run `quickstart.md` validation — all 7 scenarios §1–§7 pass: toolchain version, Go 1.27 SSA success, cause-bearing warnings, all-degraded header, no regression on 1.24/1.25, coverage anomaly, CI verification
- [x] T040 CI parity run — `go test -race -count=1 -short ./...` and `go test -race -count=1 -run TestRunSelfCheck -timeout 30m ./cmd/gaze/...` and `golangci-lint run` all pass locally; push and verify `CI OK` with three-entry matrix (`1.24`, `1.25`, `1.27`) green, dogfood `gaze report` JSON (thresholds 38/6/8) consistent with pre-change baseline per plan.md Coverage Strategy

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Setup — BLOCKS all user stories; defines `SSADegradedPackage` and container deltas
- **User Stories (Phase 3+)**: All depend on Foundational
  - US1 (P1) — no dependencies on other stories; delivers MVP (toolchain bump)
  - US2 (P1) — depends on US1 toolchain being in place for Go 1.27 cause-bearing verification, but implementation can start in parallel with US1’s code changes (shared foundational types)
  - US3 (P2) — depends on US2’s per-package cause plumbing (needs `SSADegradedDetails` to render); can be prepared in parallel
  - US4 (P2) — depends on US1’s toolchain bump to triage whether 0% anomaly persists; investigation starts after US1
- **Polish (Final Phase)**: Depends on all desired user stories being complete

### Within Each User Story

- Tests (if included) written and shown failing before implementation
- `sanitizeCause` pure function before consumers that call it (T014 → T016)
- Cause capture (T017) → threading (T018–T020) → rendering (T021–T023) in US2
- Derivation (T025–T026) → header/callout (T027–T029) → tests (T030) in US3

### Parallel Opportunities

- T003–T008 foundational type additions can be batched in parallel where files differ (`taxonomy`, `crap`, `report/schema`, `aireport`)
- T014 and T015 (US2 tests) can run in parallel (different assertions)
- T025 and T026 (US3 derivation in crap vs aireport) can run in parallel
- T035 and T036 (docs updates) can run in parallel

---

## Implementation Strategy

### MVP First (User Stories 1–2)

1. Complete Phase 1: Setup (T001–T002)
2. Complete Phase 2: Foundational (T003–T008) — CRITICAL, blocks all stories
3. Complete Phase 3: User Story 1 (T009–T013) — **MVP**: Go 1.27 SSA works
4. Complete Phase 4: User Story 2 (T014–T024) — **MVP+**: warnings explain why
5. STOP and VALIDATE: Test US1+US2 independently via quickstart.md §2–§3

### Incremental Delivery

1. Setup + Foundational → foundation ready
2. Add US1 (T009–T013) → Test independently → Demo MVP (Go 1.27 SSA)
3. Add US2 (T014–T024) → Test independently → Demo (cause-bearing diagnostics)
4. Add US3 (T025–T030) → Test independently → Demo (all-degraded header)
5. Add US4 (T031–T034) → Investigate; fix only if distinct bug found
6. Polish (T035–T040) → CI green, docs, website issue

---

## Notes

- [P] tasks = different files, no dependencies — safe to parallelize
- [Story] label maps task to user story for traceability; T001–T008 are shared (no story label)
- Each user story independently completable and testable per spec.md Independent Test
- Commit after each task or logical group; `go vet` after each phase
- Constitution Principle III (Actionable Output) is the driver for US2/US3 — every diagnostic channel is a contract
- If `golang.org/x/tools v0.54.0` latest patch differs at implementation time, use latest `v0.54.x` and document per R1
- If `actions/setup-go` lacks Go 1.27, use closest `1.27.x` patch and document; never leave matrix red per spec edge case
