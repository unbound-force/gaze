# Feature Specification: SSA Go 1.27 Degradation Fix

**Feature Branch**: `041-ssa-go127-degradation`

**Created**: 2026-12-13

**Status**: Draft

**Input**: User description: "Fix SSA degradation on
Go 1.27 modules (issue #501): bump golang.org/x/tools
(and the Go toolchain/directive) so gaze builds SSA for
Go 1.27 modules — gaze v2.8.0 pins x/tools v0.43.0
(go.mod: go 1.25.0), which cannot build SSA for Go 1.27
modules (vibe-check fixed the same wall by moving to
x/tools v0.54.0 built with Go 1.27.5); update the CI
Go-version matrix for parity. Surface the underlying SSA
degradation cause (the load or build error) in warnings,
not only that degradation happened — the current warning
gives consumers nothing to act on. Flag prominently in the
report header when every package is degraded, so a
0%-contract-coverage-everywhere report reads as a tooling
problem rather than a coverage problem. Second-look
anomalous 0% line-coverage figures (e.g.
(*Dispatcher).Sessions at 0% in a heavily tested package)
— may be the same root cause or a separate issue."

Originating issue: #501

## Background

Gaze v2.8.0 pins `golang.org/x/tools v0.43.0` and
`go 1.25.0` in `go.mod`. On Go 1.27 modules (for example
a downstream consumer at `go 1.27.5`, CI run 49132160834),
`gaze report` degrades SSA in every package: 30 packages
log `warning: SSA degraded for <pkg>, contract coverage
unavailable`, contract coverage is 0% everywhere, and the
recommendations say to resolve degradation in 30 packages
while keeping coverage at 0% across 1041 tests.

The likely cause is the old `x/tools` not understanding
Go 1.27 source. The sibling project vibe-check fixed the
same wall by moving to `x/tools v0.54.0` built with
Go 1.27.5. The current warning does not include the
underlying error, so consumers have nothing to act on.
A report where every package is degraded also looks like
a coverage problem rather than a tooling problem.

Related: #122 (bump Go to 1.26) is adjacent but stops
short of 1.27.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Go 1.27 module gets contract coverage (Priority: P1)

A developer maintains a Go 1.27 module (go directive
1.27.x). They run `gaze report` or `gaze crap` on that
module with the current Gaze release.

Today every package degrades and contract coverage is
unavailable. After the fix, SSA builds for Go 1.27 code
and contract coverage, GazeCRAP, and quadrants are
produced for the same module with no degradation that is
attributable to the Go version gap.

**Why this priority**: This is the core of #501. Without
it every Go 1.27 consumer gets a useless report and the
tool appears broken on the current Go release.

**Independent Test**: Build Gaze from this change and run
`gaze report ./... --format=json --coverprofile=...` (or
native coverprofile generation) against a fixture module
with `go 1.27.5` and a known Go 1.27 language feature
that previously triggered degradation; verify SSA
degradation count is zero (or only for packages with
genuine build errors) and contract coverage is populated.

**Acceptance Scenarios**:

1. **Given** a Go 1.27 module with a valid
   `go 1.27.5` directive, **When** `gaze report` runs
   with a coverprofile, **Then** no package is marked
   SSA-degraded due to Go-version incompatibility and
   `summary.avgContractCoverage` (or equivalent) is
   non-nil with coverage data for tested packages.

2. **Given** the same Go 1.27 module, **When**
   `gaze crap --coverprofile=...` runs, **Then**
   GazeCRAP scores and quadrant counts are computed
   (not all zero) and no version-gap warning appears.

3. **Given** Gaze built from this change, **When**
   it analyzes a Go 1.24 or Go 1.25 module, **Then**
   existing behavior is preserved (no regressions in
   SSA success, contract coverage, or CRAP scores).

---

### User Story 2 - Degradation warnings explain why (Priority: P1)

A developer or CI operator sees an SSA degradation
warning. Today the warning only says which packages
degraded, not why. They cannot tell whether it is a
toolchain gap, a load error, a build constraint, or a
package-specific problem.

After the fix, every degradation warning and every report
surface that lists degraded packages includes the
underlying cause (the load or build error that triggered
degradation), trimmed to an actionable one-line summary.

**Why this priority**: Actionable output is a
constitutional requirement (Principle III). A warning
without a cause gives consumers nothing to act on and was
called out explicitly in #501.

**Independent Test**: Run Gaze against a module where one
package intentionally fails SSA (for example a package
with a syntax that the installed toolchain cannot parse);
verify the warning on stderr and the report diagnostics
both name the package and include the underlying error
text.

**Acceptance Scenarios**:

1. **Given** SSA construction fails for package P with
   underlying error E, **When** any Gaze command that
   triggers SSA runs, **Then** the diagnostic on stderr
   names P and includes a concise rendering of E.

2. **Given** one or more degraded packages, **When**
   `gaze report` or `gaze crap` renders its text, JSON,
   or HTML output, **Then** the degraded-packages section
   lists each package with its cause, not only its name.

3. **Given** the underlying error contains a file path
   or version string, **When** the cause is rendered,
   **Then** it is sanitized to one line and does not
   leak absolute host paths beyond the module-relative
   form already used elsewhere.

---

### User Story 3 - All-degraded flagged as tooling failure (Priority: P2)

A developer opens a report where every package is
SSA-degraded. Today the report shows 0%
contract coverage everywhere and reads like a coverage
problem. They cannot distinguish a tooling failure from a
real coverage gap.

After the fix, a report where every analyzable package is
degraded carries a prominent header-level flag that the
results are tooling-limited and contract coverage should
not be interpreted as a coverage signal.

**Why this priority**: Prevents misinterpretation of the
most severe degradation mode, called out explicitly in
#501 as a desired behavior.

**Independent Test**: Synthesize a payload where every
package is degraded (or run against a fixture that
degrades everywhere) and verify the text, markdown, and
JSON outputs all carry the all-degraded flag in their
header/summary area, distinct from the per-package list.

**Acceptance Scenarios**:

1. **Given** a run where every package is SSA-degraded,
   **When** `gaze report` renders text or markdown,
   **Then** the header area contains a prominent notice
   that SSA is degraded in all packages and contract
   coverage / GazeCRAP are unavailable due to a tooling
   limitation.

2. **Given** the same all-degraded run, **When** JSON
   output is produced, **Then** a top-level summary flag
   indicates all-packages-degraded so automation can
   branch on it.

3. **Given** a run where only some packages are
   degraded, **When** the report renders, **Then** the
   all-degraded header notice MUST NOT appear (only the
   per-package section from User Story 2 appears).

---

### User Story 4 - Anomalous 0% line coverage second look (Priority: P2)

A developer sees `(*Dispatcher).Sessions` at 0%
line coverage in a heavily tested package in the same
#501 report. That figure is suspected to be wrong and
may share the SSA root cause or may be a separate
coverage-join issue.

After the fix, the investigation determines whether the
0% line-coverage anomalies are caused by the same
Go 1.27 / x/tools gap, by a coverage-join bug, or by
correct measurement of untested code, and applies the
minimal fix if a bug is found.

**Why this priority**: Lower than the SSA fix itself
but part of #501's ask. It guards against shipping a
toolchain bump that fixes contract coverage while
leaving line coverage silently wrong.

**Independent Test**: On the downstream consumer fixture (or a
minimal reproduction), verify `(*Dispatcher).Sessions`
and similar previously-0% functions report non-zero
line coverage after the change, or document why 0% is
correct.

**Acceptance Scenarios**:

1. **Given** a heavily tested package where a function
   is known to be exercised (e.g. via `go test -cover`
   on the fixture), **When** `gaze report` or
   `gaze crap` joins coverage, **Then** that function
   MUST NOT be reported at 0% line coverage solely due
   to a join or path-normalization bug.

2. **Given** the investigation finds the 0% anomaly
   shares the SSA/toolchain root cause, **When** the
   toolchain fix lands, **Then** the anomaly is resolved
   and no separate coverage-join change is required.

3. **Given** the investigation finds a distinct
   coverage-join bug, **When** the fix is applied,
   **Then** existing CRAP and GazeCRAP scores for
   unaffected functions remain unchanged.

### Edge Cases

- **Go 1.27 language feature in test files only**:
  SSA degradation MUST be assessed per package that
  Gaze analyzes; a feature in `*_test.go` that does
  not affect non-test SSA SHOULD NOT degrade the
  package.

- **Mixed module versions in CI**: the CI matrix
  MUST cover the Go versions Gaze claims to support;
  a matrix entry that cannot build Gaze due to the
  `go` directive MUST be removed or updated, not left
  red.

- **Underlying error is verbose or multi-line**:
  the cause rendered in warnings MUST be trimmed to a
  single line (first line or first N characters) with
  no stack trace.

- **No coverprofile available**: contract coverage
  being unavailable for that reason MUST NOT trigger
  the all-degraded flag; the flag is for SSA
  degradation only.

- **External analyzer path**: SSA degradation
  surfaces are for the native Go provider; external
  analyzer runs MUST NOT show SSA diagnostics.

- **Downgrade scenario**: if a consumer pins an older
  Go toolchain via `GOTOOLCHAIN`, Gaze MUST still
  produce the cause-bearing warning rather than a
  bare degraded notice.

## Requirements *(mandatory)*

### Functional Requirements

#### Toolchain and dependency bump

- **FR-001**: Gaze MUST build SSA for Go 1.27 modules
  (go directive `go 1.27` / `go 1.27.x`) so that
  contract coverage is available on those modules.

- **FR-002**: The `golang.org/x/tools` dependency MUST
  be bumped to a version that supports Go 1.27
  (v0.54.0 or newer, matching the vibe-check precedent
  of building with Go 1.27.5), and the `go` directive
  in `go.mod` MUST be updated accordingly.

- **FR-003**: The CI Go-version matrix in
  `.github/workflows/test.yml` MUST be updated for
  parity with the new toolchain (adding Go 1.27 and
  retaining or updating the existing entries so the
  matrix covers the supported range).

- **FR-004**: The change MUST NOT break analysis of
  Go 1.24 and Go 1.25 modules; existing contract
  coverage, GazeCRAP, and CRAP results for those
  versions MUST remain within the current regression
  tolerances.

#### Actionable degradation diagnostics

- **FR-005**: When SSA construction or package loading
  fails for a package, Gaze MUST capture the underlying
  error and surface it alongside the degraded package
  identity in every diagnostic channel that reports
  degradation (stderr warning, text report, markdown
  report, HTML, and JSON summary).

- **FR-006**: Each per-package cause string MUST be a
  one-line, actionable summary of the underlying error
  (trimmed, no stack trace, absolute paths relativized
  to the module root where applicable).

- **FR-007**: The existing degraded-packages list
  (`SSADegradedPackages` and equivalent summary fields)
  MUST be extended to carry per-package causes without
  breaking the existing JSON schema for non-degraded
  runs; a new field or structure MAY be added but the
  existing `ssa_degraded` / `ssa_degraded_packages`
  fields MUST retain their meaning.

#### All-degraded header flag

- **FR-008**: When every analyzable package in a run is
  SSA-degraded, Gaze MUST render a prominent
  header-level notice in text and markdown reports
  stating that SSA is degraded in all packages and that
  contract coverage and GazeCRAP are unavailable due to
  a tooling limitation (not a coverage gap).

- **FR-009**: The same all-degraded condition MUST be
  exposed as a machine-readable flag in the JSON output
  (for example `ssa_all_degraded` or equivalent) so
  that CI automation can distinguish it from partial
  degradation.

- **FR-010**: The header flag MUST NOT appear when
  only a subset of packages is degraded, when no
  packages are degraded, or when SSA diagnostics are
  absent (external analyzer path).

#### Coverage anomaly second look

- **FR-011**: Gaze MUST investigate the anomalous 0%
  line-coverage figures cited in #501 (exemplified by
  `(*Dispatcher).Sessions` at 0% in a heavily tested
  package) and determine whether they share the SSA
  root cause or stem from a separate line-coverage
  join or path-normalization issue.

- **FR-012**: If the investigation identifies a distinct
  bug in line-coverage joining or path matching that
  causes tested functions to be reported at 0%, Gaze
  MUST fix that bug so that functions exercised by
  `go test -cover` are not misreported at 0%.

- **FR-013**: Any fix applied under FR-012 MUST NOT
  alter CRAP, GazeCRAP, or contract coverage for
  functions not affected by the bug, and MUST be
  covered by a regression test that would fail if the
  0% misreporting returned.

### Key Entities

- **Go 1.27 module**: a module whose `go` directive is
  `1.27` or `1.27.x` and whose source may use Go 1.27
  language or stdlib features.

- **SSA degradation**: the condition where `analysis`
  or `quality` cannot build SSA for a package, causing
  contract coverage and GazeCRAP to be unavailable for
  that package.

- **Underlying cause**: the load or build error that
  triggered degradation (for example a parse error due
  to an unsupported Go version, or an `x/tools` panic
  message).

- **All-degraded run**: a run where every package Gaze
  attempted to analyze is in the degraded set.

- **Line coverage**: per-function line coverage from
  the `go test -coverprofile` join, distinct from
  contract coverage.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On a Go 1.27 fixture module that
  previously degraded in every package under Gaze
  v2.8.0, a build of Gaze from this change produces
  zero SSA-degraded packages (or only packages with a
  genuine build error) and non-nil contract coverage.

- **SC-002**: Every SSA degradation warning emitted on
  stderr includes both the package path and the
  underlying cause on the same logical line; a warning
  that names only the package without a cause is
  considered a failure.

- **SC-003**: Every report surface that lists degraded
  packages (text, markdown, HTML, JSON) includes the
  per-package cause; no surface lists only package
  names after the change.

- **SC-004**: In an all-degraded run, the report
  header contains the prominent tooling-limitation
  notice and the JSON summary carries the
  all-degraded flag; in a partially-degraded run,
  neither appears.

- **SC-005**: The anomalous 0% line-coverage case
  cited in #501 is resolved: either the function is no
  longer reported at 0% when exercised by tests, or the
  investigation documents with evidence why 0% is the
  correct measurement.

- **SC-006**: CI passes on the updated Go-version
  matrix including Go 1.27, and no existing test that
  passed on Go 1.24/1.25 regresses.

- **SC-007**: Install via
  `go install github.com/unbound-force/gaze/v2/cmd/gaze@latest`
  on a Go 1.27 toolchain succeeds and the installed
  binary analyzes a Go 1.27 module without SSA
  degradation attributable to the version gap.

## Assumptions

- **Vibe-check precedent is applicable**: moving to
  `x/tools v0.54.0` built with Go 1.27.5 is assumed
  sufficient to fix the Go 1.27 SSA wall; if the
  chosen `x/tools` version differs, the plan will
  document the selected version and why.

- **CI runner availability**: GitHub Actions is
  assumed to provide a Go 1.27 setup via
  `actions/setup-go`; if not yet available the matrix
  will use the closest available 1.27.x patch.

- **Cause verbosity**: underlying errors may be
  multi-line; trimming to the first line or first 200
  characters is assumed acceptable for actionability
  without losing diagnosis.

- **Path sanitization**: absolute paths in underlying
  errors will be relativized to the module root using
  the existing path conventions; no new PII or secret
  redaction is assumed beyond that.

- **Coverage anomaly scope**: the second look is
  bounded to the coverage-join and path-normalization
  code paths; a full coverage subsystem rewrite is out
  of scope.

- **Issue #501 evidence is representative**: the
  downstream consumer CI run cited in #501 is assumed to be
  reproducible with a Go 1.27 fixture; the plan may
  add a minimal reproduction if that repo is not
  available in CI.

