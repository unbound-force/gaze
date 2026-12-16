# Research: SSA Go 1.27 Degradation Fix

**Feature**: `041-ssa-go127-degradation`
**Date**: 2026-12-13
**Spec**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md)

Each entry follows the Decision / Rationale / Alternatives format.

---

## R1: Go toolchain and x/tools version

**Decision**: Bump `go` directive to `go 1.27.5` and
`golang.org/x/tools` to `v0.54.0`. Both values track the
vibe-check precedent cited in the spec. If `v0.54.0` is
not the latest patch when the change lands, use the latest
`v0.54.x` that still carries the Go 1.27 parse support.

**Rationale**: The spec names `x/tools v0.54.0` built with
Go 1.27.5 as the known-good combination. `v0.43.0` (the
current pin) predates Go 1.27 syntax and cannot build SSA
for Go 1.27 source. The `go` directive at `1.27.5` sets the
language version the module is authored for; the toolchain
implication is that CI and installers run Go 1.27.x. The
host Go at time of writing is 1.26.5, so local verification
needs the 1.27 toolchain or a fixture built under the new
directive.

**Alternatives considered**:
- Bump `x/tools` without bumping the `go` directive. Rejected:
  `x/tools v0.54.0` declares `go 1.24` minimum in its own
  `go.mod`, so the directive could stay lower, but the spec
  explicitly asks for both to move and the CI matrix must
  include 1.27.
- Use `go 1.27.0` instead of `1.27.5`. Deferred to
  verification: if `actions/setup-go` offers only `1.27`
  (latest patch), that resolves to `1.27.5` at workflow
  time anyway. The `go.mod` directive is pinned to the
  exact version vibe-check validated.

---

## R2: CI Go-version matrix

**Decision**: Add `1.27` to the matrix, keeping `1.24` and
`1.25` so the supported range stays covered:

```yaml
go-version: ["1.24", "1.25", "1.27"]
```

Both `unit-and-integration` and `e2e` jobs carry the same
list. The conditional guards (`if: matrix.go-version ==
'1.25'`) that gate release-validation scripts stay on
`1.25` (they test invariants, not the toolchain). The
threshold check (`gaze report` JSON gate) stays on `1.24`.

**Rationale**: FR-003 asks for parity with the new
toolchain while retaining existing coverage. Three entries
is the minimal honest matrix. The release workflows are
unchanged.

**Alternatives considered**:
- Drop `1.24`. Rejected: FR-004 requires no regression on
  older modules; keeping the matrix proves it.
- Add `1.26`. Rejected: not asked for, adds CI cost.

---

## R3: Per-package cause model

**Decision**: Introduce a new struct that pairs package
identity with its degradation cause, and carry it alongside
the existing `[]string` field:

```go
type SSADegradedPackage struct {
    Package string `json:"package"`
    Cause   string `json:"cause"`
}
```

Affected containers gain an additive field:

```go
// crap.Summary
SSADegradedPackages []string             `json:"ssa_degraded_packages,omitempty"`
SSADegradedDetails  []SSADegradedPackage `json:"ssa_degraded_details,omitempty"`

// taxonomy.PackageSummary
SSADegraded         bool                 `json:"ssa_degraded"`
SSADegradedPackages []string             `json:"ssa_degraded_packages,omitempty"`
SSADegradedDetails  []SSADegradedPackage `json:"ssa_degraded_details,omitempty"`

// aireport report pipeline equivalents
// (payload.go, compact.go — same additive field)
SSADegradedDetails  []SSADegradedPackage `json:"ssa_degraded_details,omitempty"`
```

`SSADegradedPackages` is retained verbatim for backward
compatibility (FR-007). New code populates both. Consumers
that only read `ssa_degraded_packages` keep working.

The cause is captured at the point SSA or package loading
fails:

- In `quality.Assess` (`internal/quality/quality.go:123`),
  the `err` from `buildSSA(testPkg)` is already available
  but discarded after logging. It becomes the cause.
- In `provider/goprovider/contract.go:377`, the degraded
  warning in `analyzePackageCoverage` currently has no
  cause. It gains the cause from the per-package assess
  path (see R4).
- In `analysis.LoadAndAnalyze` (`internal/analysis/`), load
  errors (`packages.Load` with `packages.NeedDeps` etc.)
  are the other source. Those errors flow through
  `buildContractCoverageFuncImpl` via the `loadAndAnalyze`
  dep.

**Rationale**: FR-007 explicitly allows a new field but
forbids breaking the existing one. A struct array is the
minimal extension that satisfies every diagnostic channel
(FR-005).

**Alternatives considered**:
- Replace `[]string` with `[]SSADegradedPackage`. Rejected:
  breaks existing JSON consumers despite FR-007.
- Encode cause as `"<pkg>: <cause>"` in the existing
  `[]string`. Rejected: conflates identity with message
  and breaks consumers that treat the field as a package
  path.

---

## R4: Cause capture and threading

**Decision**: The cause string is trimmed at the point of
capture to one line / 200 chars (R5) and relativized where
it contains absolute paths (module-root prefix stripped).

Threading:

1. `quality.Assess` already receives `testPkg.PkgPath` and
   `err`. When `ssaDegraded = true`, store the cause in a
   new `PackageSummary.SSADegradedCause string` field
   (single package per `Assess` call) or, equivalently,
   return it as `SSADegradedDetails` with one entry. The
   second form is preferred because it matches the
   multi-package container shape.
2. `analyzePackageCoverage` receives the `*PackageSummary`
   from `assess`. On `summary.SSADegraded == true`, read
   the cause from `summary.SSADegradedDetails[0].Cause` (or
   the new scalar) and append to its own `degradedDetails`
   slice alongside `degradedPkgs`.
3. `buildContractCoverageFuncImpl` / `GoContractCoverageProvider.Build`
   return `([]string, []SSADegradedPackage)` or keep the
   existing signature and populate `crap.Options.SSADegradedDetails`
   directly. The `Options` path is preferred to avoid
   changing the `ContractCoverageProvider` interface mid-cycle;
   `Options` already carries `SSADegradedPackages` on other
   paths.
4. `crap.Analyze` copies `SSADegradedDetails` from options
   into `Summary.SSADegradedDetails`.

The stderr warning changes from:

```
warning: SSA degraded for <pkg>, contract coverage unavailable
```

to:

```
warning: SSA degraded for <pkg>: <cause>, contract coverage unavailable
```

The `quality.Assess` warning at `quality.go:132` already
includes `err` — it gains the same trimming.

**Rationale**: The error is already in scope at every
degradation site; the change is to preserve it instead of
discarding it and to carry it in the existing degraded
collection.

**Alternatives considered**:
- Infer cause from `packages.Package.Errors`. Rejected:
  those are load errors, not the SSA build error that
  triggers the degraded path in `quality.Assess`.

---

## R5: Cause sanitization

**Decision**: One-line, 200-char cap. Implementation:

```go
func sanitizeCause(cause string, moduleDir string) string {
    // 1. First line only (split on \n, take [0]).
    // 2. TrimSpace.
    // 3. Relativize: if cause contains moduleDir, replace
    //    with "."-relative form (strings.ReplaceAll).
    // 4. Truncate to 200 runes, append "…" if truncated.
}
```

Absolute paths are relativized to the module root using the
same convention as `pathglob.Rel`. No new PII redaction
beyond that — the spec assumption covers it.

**Rationale**: FR-006 requires one-line, no stack trace,
paths relativized. 200 chars balances actionability with
readability in text/markdown tables.

---

## R6: All-degraded header flag

**Decision**: A derived boolean computed at render time:

```
allDegraded = len(SSADegradedPackages) > 0
           && len(SSADegradedPackages) == totalPackagesAttempted
```

Containers gain:

```go
// crap.Summary
SSAAllDegraded *bool `json:"ssa_all_degraded,omitempty"`

// taxonomy.PackageSummary (for report payload)
SSAAllDegraded bool `json:"ssa_all_degraded,omitempty"`

// aireport.ReportPayload.Summary (or equivalent summary field)
// same field, populated from crap.Summary or computed
```

The pointer form in `crap.Summary` keeps the field absent
(`omitempty`) when not all-degraded, so existing JSON for
healthy runs is byte-identical. Non-nil `true` only when
every analyzable package degraded.

Text rendering: a header-level block **before** the summary,
using the existing style system:

```
  ⚠ SSA analysis degraded in all packages — contract
    coverage and GazeCRAP are unavailable due to a
    tooling limitation, not a coverage gap.
    Degraded packages: <list with causes>
```

Markdown rendering: a `> ⚠️` callout at the top of the
document, before the first section (in `internal/aireport/
render_markdown.go:writeSSACallout` or a new
`writeAllDegradedCallout`).

JSON: `summary.ssa_all_degraded: true`.

The flag MUST NOT appear when:

- Only a subset degraded (FR-010).
- No packages degraded.
- SSA diagnostics absent (external analyzer path).

**Rationale**: The condition is a property of the whole
run, not a single package. Computing it from the degraded
list and the attempted-package count avoids a new tracking
path — the attempted count is `len(pkgPaths)` in
`buildContractCoverageFuncImpl` or `len(degradedPkgs) +
len(healthyPkgs)` in the report pipeline.

**Alternatives considered**:
- Store `TotalPackagesAttempted int`. Rejected: adds a field
  for a single derived boolean. If needed later, it can be
  added under the same `omitempty` discipline.

---

## R7: Coverage anomaly investigation

**Decision**: Investigate the 0% line-coverage anomaly
before committing to a fix. The investigation is a
first-class phase with a go/no-go on FR-012:

1. Reproduce on the downstream consumer or a minimal fixture: run
   `go test -coverprofile=coverage.out ./...` to get
   ground-truth coverage, then `gaze crap --coverprofile
   coverage.out ./...` and compare.
2. Check whether the SSA/toolchain bump alone resolves it.
   If `(*Dispatcher).Sessions` moves off 0%, the root cause
   was the Go 1.27 parse gap (FR-012 satisfied, no separate
   fix).
3. If it persists, audit `internal/crap/coverage.go`:
   `funcCoverage` (block-to-function overlap), `findFunctions`
   (AST function extents), `resolveFilePath` (profile entry
   → file mapping), and the cover-profile join in
   `internal/crap/analyze.go:computeScores`. Known risks:
   - `resolveFilePath` returning `""` silently drops profile
     entries (line 74 warning) — functions in unresolvable
     files fall to 0%.
   - `findFunctions` uses `parser.ParseFile(fset, filePath,
     nil, 0)` with no `parser.ParseComments` — functional
     but coverage overlap uses byte positions from a fresh
     parse, not the loader's `FileSet`.
   - `funcCoverage` early-break on `StartLine > endLine`
     assumes `profile.Blocks` sorted by `StartLine` — true
     per `cover.ParseProfiles` but worth verifying for
     Go 1.27 cover output shape.
4. If a distinct bug is found, fix it under FR-012/FR-013
   and add a regression test where the fixture's ground
   truth is non-zero but Gaze reported 0%.

**Rationale**: FR-011 asks for a second look, not a blind
fix. The toolchain bump may already resolve it; committing
to a coverage-join rewrite before measuring would be wasted
scope.

**Alternatives considered**:
- Fix coverage join speculatively. Rejected: violates YAGNI
  and risks score regressions for unaffected functions.

---

## R8: Serialization and schema

**Decision**: The new JSON fields are additive with
`omitempty`:

- `ssa_degraded_details` — array of `{package, cause}`
- `ssa_all_degraded` — boolean (pointer in `crap.Summary`)

`internal/report/schema.go` gains the new definitions.
Existing schema fields retain their meaning. The
`QualitySchema` and `CrapReport` schemas are updated
together — they share the degraded model.

---

## R9: Testing strategy for new surfaces

**Decision**: Coverage strategy per constitution Principle
IV:

| Surface | Test kind | What is asserted |
|---------|-----------|------------------|
| Cause trimming (`sanitizeCause`) | Unit, table-driven | First line, 200-char cap, path relativization |
| Per-package cause collection | Unit via `contractCoverageDeps` injection | `SSADegradedDetails` populated when `Assess` degrades |
| Dual-field population | Unit | Both `SSADegradedPackages` and `SSADegradedDetails` carry the same package set |
| All-degraded flag: true | Unit, synthetic payload where every package degraded | `ssa_all_degraded == true`, header callout present |
| All-degraded flag: false | Unit, partial degradation + healthy | Flag absent, no header |
| External analyzer path | Unit | No SSA diagnostics emitted |
| Text/markdown rendering | Golden or targeted unit | Cause appears beside package name; header before summary |
| JSON schema | Schema validation test | New fields accepted, old fields unchanged |
| Coverage anomaly | Regression fixture (if distinct bug found) | Previously 0% function now non-zero |

---

## R10: Risk: GazeCRAPload ceiling

**Finding**: The dogfood thresholds are `38/6/8` with
GazeCRAPload at its ceiling (6). This plan does not add
logic that inflates GazeCRAPload — the toolchain bump and
diagnostic surfaces are measurement or display changes.

**Mitigation**: Every new function keeps CC ≤ 10 and is
contract-asserted. A `gaze crap --format=json ./...`
baseline is captured before Phase 2 and compared at each
checkpoint. If a gate would fail, implementation stops.
