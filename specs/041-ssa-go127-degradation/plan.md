# Implementation Plan: SSA Go 1.27 Degradation Fix

**Branch**: `041-ssa-go127-degradation` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/041-ssa-go127-degradation/spec.md`

**Originating issue**: #501 | **Precedent**: vibe-check `x/tools v0.54.0` + Go 1.27.5

---

## Summary

Gaze v2.8.0 cannot build SSA for Go 1.27 modules: every
package degrades, contract coverage is 0% everywhere, and
the warning gives nothing to act on. The fix bumps the Go
directive and `x/tools` to the known-good combination
(Go 1.27.5 + `x/tools v0.54.0`), threads the underlying
load/build error into every degradation diagnostic, and
adds a header-level all-degraded flag so a tooling failure
is not misread as a coverage failure. A bounded second
look determines whether the cited 0% line-coverage anomaly
shares the same root cause.

Technical approach in four work streams:

1. **Toolchain bump** — `go.mod` directive and `x/tools`
   to the vibe-check-validated versions; CI matrix gains
   Go 1.27.
2. **Cause-bearing diagnostics** — a new
   `SSADegradedPackage{Package, Cause}` struct carried
   alongside the existing `[]string`; every diagnostic
   channel (stderr, text, markdown, HTML, JSON) lists the
   per-package cause.
3. **All-degraded header flag** — derived boolean
   `ssa_all_degraded` with a prominent header/callout in
   text+markdown and a JSON flag, suppressed on partial or
   absent degradation.
4. **Coverage anomaly investigation** — reproduce on a
   Go 1.27 fixture; if the toolchain bump resolves it,
   done; if a distinct join bug is found, fix it under
   FR-012/FR-013.

---

## Technical Context

**Language/Version**: Go 1.27.5 (module directive);
`golang.org/x/tools v0.54.0` (minimum supporting Go 1.27
parse and SSA)

**Primary Dependencies**: `golang.org/x/tools` (SSA builder
+ `go/packages` loader), `golang.org/x/mod` (semver),
`charmbracelet/{lipgloss,log}`, `spf13/cobra`,
`santhosh-tekuri/jsonschema` — no new modules

**Storage**: N/A — ephemeral pipeline; no new persistence

**Testing**: Standard `testing` with `-race -count=1
-short` for unit/integration and `-run TestRunSelfCheck`
for e2e; golden files under `internal/*/testdata/`; fake
adapter binaries unchanged

**Target Platform**: CLI binary (darwin/linux x
amd64/arm64), GitHub Actions consumers

**Project Type**: Single Go module CLI

**Performance Goals**: No change in analysis cost;
rendering remains O(rows). The toolchain bump does not
add a new analysis pass

**Constraints**:

- Dogfood thresholds `38/6/8` are protected gates — this
  plan does not change them
- Every new function keeps cyclomatic complexity <= 10 and
  is contract-asserted (Q1/Q2, not GazeCRAPload)
- JSON additions are additive with `omitempty`; existing
  `ssa_degraded` / `ssa_degraded_packages` retain their
  meaning (FR-007)
- No `//go:embed` or scaffold changes beyond the CI
  workflow
- External-analyzer path must not emit SSA diagnostics
  (FR-010 edge case)

**Scale/Scope**: ~6 production files modified, ~3 new or
heavily extended test files; 1 CI workflow edited; 1
`go.mod` bump; a bounded investigation phase

---

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after
Phase 1 design (below).*

### Pre-Design Check

| Principle | Status | Evidence |
|-----------|--------|----------|
| **I. Accuracy** | PASS | Fixes false 0% contract coverage on Go 1.27 — every package falsely degraded. Per-package causes reduce false-diagnosis. Coverage anomaly investigation guards against leaving line coverage silently wrong. |
| **II. Minimal Assumptions** | PASS | No new requirements on host projects beyond the documented Go version. External-analyzer path untouched. Additive JSON fields preserve backward compat. |
| **III. Actionable Output** | PASS | Every degradation warning gains the underlying cause (FR-005/006). All-degraded header prevents misreading tooling failure as coverage failure. Both are machine-readable (JSON flags). |
| **IV. Testability** | PASS | Cause trimming is a pure function. Per-package collection is tested via existing `contractCoverageDeps` injection. All-degraded flag has synthetic-payload unit tests. Coverage strategy specified below. |

**Gate Result**: PASS. No violations.

### Post-Design Re-Check

| Principle | Status | Evidence |
|-----------|--------|----------|
| I | PASS | New degraded Details type carries the real error; no new heuristic inference. Coverage join fix (if needed) has a regression fixture that would fail if 0% returned. |
| II | PASS | New `ssa_degraded_details` / `ssa_all_degraded` are `omitempty` — healthy runs produce byte-identical JSON. External-analyzer consumers see no SSA section. |
| III | PASS | Cause appears on every surface that lists degraded packages (R4). Header callout is prominent and distinct from the per-package list. |
| IV | PASS | Seam verification below covers all three layers. No new seam is untestable without external services. |

---

## Coverage Strategy (Constitution Principle IV — mandatory)

| Surface | Test kind | Contract asserted | Target |
|---------|-----------|-------------------|--------|
| `sanitizeCause` — cause trimming | Unit, table-driven | First line, 200-char cap, path relativization, truncation marker | 100% branches |
| Per-package cause collection (`analyzePackageCoverage` / `buildContractCoverageFunc`) | Unit via `contractCoverageDeps` injection | `SSADegradedDetails` populated with package+cause when `Assess` degrades; dual-field alignment with `SSADegradedPackages` | >= 90% of changed funcs |
| Stderr warning with cause | Unit, `bytes.Buffer` capture | Warning matches `SSA degraded for <pkg>: <cause>` | Branch coverage |
| Text + markdown rendering — per-package causes | Targeted unit or golden | Cause appears beside package name in diagnostics section | Golden or assertion |
| Text + markdown rendering — all-degraded header | Unit, synthetic `Summary` where every package degraded | Header/callout present and before summary; absent on partial/healthy | Branch coverage |
| All-degraded JSON flag | Unit + schema validation | `ssa_all_degraded: true` only when every package degraded; absent otherwise | 100% of flag transitions |
| JSON schema additions | Existing schema validation test extended | New fields accepted, old fields unchanged | No regression |
| External analyzer path | Unit | No SSA diagnostics emitted when SSA not attempted | Branch |
| Coverage anomaly (if distinct bug found) | Regression fixture | Previously 0% function now reports ground-truth coverage | Fails if bug returns |
| Go 1.27 SSA success | Integration (fixture or downstream consumer clone) | Zero degraded packages on Go 1.27 module | SC-001 |

**Ratchets and gates**:

- Package coverage for `internal/crap`, `internal/provider/
  goprovider`, `internal/quality`, `internal/aireport`, and
  `internal/taxonomy` must not fall below the pre-change
  baseline. Baseline is captured in the first task.
- `TestSC003_MappingAccuracy` and other existing ratchets
  stay unchanged.
- Dogfood thresholds stay **38/6/8, unchanged**.
- `gaze crap --format=json ./...` baseline captured before
  Phase 2 and compared at each checkpoint. If a gate would
  fail, work stops and the conflict is reported; the gate
  is never edited.

**Test tiers**: All above is unit or integration under
`-short`. The Go 1.27 fixture run is a quickstart scenario
(SC-001/SC-007). `TestRunSelfCheck` is unaffected.

---

## Seam Verification (DE-007 — layers in this increment)

| Layer | Seam | Test |
|-------|------|------|
| **1. Registration surface** | `go` directive + `x/tools` version in `go.mod` | `go list -m golang.org/x/tools` in task verification; `go build ./...` on Go 1.27 toolchain |
| | CI matrix `go-version` includes `1.27` in both jobs | Workflow YAML parse + `TestCIWorkflow_*` pattern |
| **2. Documented output shape** | Per-package cause in JSON (`ssa_degraded_details: [{package, cause}]`) | Schema validation test on synthetic degraded payload |
| | All-degraded flag in JSON (`ssa_all_degraded: true`) | Flag-transition tests + schema validation |
| | Text/markdown diagnostics list package with cause | Targeted rendering unit or golden |
| | Header/callout for all-degraded before summary | Synthetic all-degraded payload test |
| **3. Write -> read round trip** | Cause written in one package, read back in report payload, rendered identically | `TestAnalyzePackageCoverage_Cause` — injected `assess` error flows to `Summary.SSADegradedDetails[].Cause` |

---

## Project Structure

### Documentation (this feature)

```text
specs/041-ssa-go127-degradation/
├── spec.md                # Feature specification (4 stories, 13 FRs)
├── plan.md                # This file
├── research.md            # Phase 0 (R1–R10)
├── data-model.md          # Phase 1 — SSADegradedPackage + container deltas
├── quickstart.md          # Phase 1 — 7 verification scenarios
├── contracts/             # Phase 1 — see below
├── checklists/requirements.md
└── tasks.md               # Phase 2 (/speckit.tasks — not created here)
```

### contracts/

```text
contracts/
├── cause-format.md        # One-line, 200-char, relativized cause contract
├── degraded-json.md       # Additive JSON: ssa_degraded_details + ssa_all_degraded
└── all-degraded.md        # Header/callout contract: when it appears, what it says
```

### Source Code (repository root)

```text
go.mod                               # go 1.27.5, golang.org/x/tools v0.54.0 + go mod tidy

.github/workflows/test.yml           # matrix: ["1.24", "1.25", "1.27"] in both jobs

internal/taxonomy/types.go           # SSADegradedPackage struct; PackageSummary: + SSADegradedDetails, + SSAAllDegraded

internal/crap/crap.go               # Summary: + SSADegradedDetails []SSADegradedPackage, + SSAAllDegraded *bool

internal/crap/analyze.go             # Options: + SSADegradedDetails, + SSAAllDegraded; compute + propagate
                                     # computeScores or buildSummary: derive SSAAllDegraded from degraded set

internal/crap/report.go              # writeSSADiagnostics: list cause beside package; new writeAllDegradedHeader

internal/crap/crap.html.tmpl         # All-degraded banner when ssa_all_degraded

internal/provider/goprovider/contract.go  # analyzePackageCoverage: capture cause from PackageSummary, append to
                                          #   degradedDetails; warning: "... for %s: %s, ..." with cause
                                          # buildContractCoverageFuncImpl: collect + thread degradedDetails
                                          # sanitizeCause helper (pure)

internal/quality/quality.go          # Assess: populate SSADegradedDetails on degraded path from buildSSA err
                                     # (already logs err — now also stores sanitized cause)

internal/aireport/payload.go         # ReportPayload.Summary: + SSADegradedDetails, + SSAAllDegraded (mirror)

internal/aireport/compact.go         # Compact payload mirrors degraded fields

internal/aireport/render_markdown.go # writeSSACallout: include causes; new writeAllDegradedCallout at top

internal/aireport/runner_steps.go    # Thread degraded details through pipeline steps

internal/report/schema.go            # JSON Schema: SSADegradedPackage def + new fields on Summary/PackageSummary

internal/crap/coverage.go            # Investigate + fix distinct coverage-join bug if found (R7); otherwise untouched
```

**Structure Decision**: No new packages. New types live
in `internal/taxonomy` (shared between `crap` and
`quality`/`aireport`) or `internal/crap` with a taxonomy
re-export — whichever avoids the import cycle. Helpers are
Unexported unless the seam demands it. The CI workflow
change is confined to the `go-version` matrix lists.

---

## Design Decisions (summary; rationale in research.md)

| ID | Decision | Ref |
|----|----------|-----|
| D1 | Go 1.27.5 + x/tools v0.54.0 (latest v0.54.x patch); `go mod tidy` | R1 |
| D2 | CI matrix `["1.24", "1.25", "1.27"]` in both jobs; guards stay on `1.25` | R2 |
| D3 | `SSADegradedPackage{Package, Cause}` additive struct; existing `[]string` retained | R3 |
| D4 | Cause captured from `buildSSA` err in `quality.Assess`, threaded via `PackageSummary` → `analyzePackageCoverage` → `Options` → `Summary` | R4 |
| D5 | `sanitizeCause`: first line, TrimSpace, module-relative, 200-rune cap | R5 |
| D6 | `SSAAllDegraded` derived boolean (`*bool` omitempty in `crap.Summary`, `bool` omitempty in `PackageSummary`); prominent header/callout only when every package degraded | R6 |
| D7 | Coverage anomaly: reproduce first, measure whether toolchain bump resolves it, fix distinct bug only if found | R7 |
| D8 | New JSON fields `ssa_degraded_details` + `ssa_all_degraded` additive, schema updated | R8 |
| D9 | Cause on every channel that lists degraded packages (stderr, text, markdown, HTML, JSON) | R3–R5 |

---

## Phasing (input to /speckit.tasks)

1. **Setup** — capture coverage and CRAP baselines; note
   the current `x/tools` version and CI matrix.
2. **US1 — Go 1.27 SSA (P1)** — `go.mod` bump + `go mod
   tidy`; CI matrix; fixture verification that SSA no
   longer degrades on Go 1.27.
3. **US2 — Cause-bearing diagnostics (P1)** — shared
   `SSADegradedPackage` type; cause capture in
   `quality.Assess`; threading through
   `analyzePackageCoverage` → `crap.Options` →
   `crap.Summary`; warning format change; dual-field
   population; schema update.
4. **US3 — All-degraded header flag (P2)** — derived
   `SSAAllDegraded` boolean; header/callout in text, markdown,
   and HTML; JSON flag; suppression on partial/healthy/
   external-analyzer.
5. **US4 — Coverage anomaly second look (P2)** — reproduce
   on a Go 1.27 fixture; if the toolchain bump already
   fixed it, document and close; if a distinct join bug is
   found, fix + regression test under FR-012/FR-013.
6. **Polish** — docs (`README.md` if install steps changed,
   `docs/` for new JSON fields), website issue,
   `AGENTS.md` Recent Changes, CI parity run, review
   council.

---

## Risks

| Risk | Mitigation |
|------|------------|
| `actions/setup-go` does not yet offer Go 1.27 | Spec assumption covers it; use closest `1.27.x` patch. CI fails fast if unavailable — matrix entry removed or pinned, not left red (edge case). |
| `x/tools v0.54.0` requires a newer `go` than local host (1.26.5) | CI validates on 1.27; local `go build` needs 1.27 toolchain. Document in quickstart. |
| GazeCRAPload ceiling (6) has zero headroom | No logic inflates GazeCRAPload; new functions CC ≤ 10 and contract-asserted; per-phase `gaze crap` comparison; stop-and-report on breach. |
| Over-broad cause strings leak absolute host paths | `sanitizeCause` relativizes to module root (R5); table-driven tests pin it. |
| Coverage anomaly investigation finds no bug (0% was correct) | Document with evidence (FR-011 alternative: SC-005 allows documenting why 0% is correct). No code change. |

---

## Complexity Tracking

No constitution violations, so this section is intentionally empty.
