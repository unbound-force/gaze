## Why

Issue #473. `gaze crap` joins per-function line coverage to per-function
complexity on `(file, start_line)` alone — the function name is not part
of the key. In `internal/crap/analyze.go`:

- `buildCoverMap` writes `exact[coverKey{file, line}]` and
  `basename[coverKey{base(file), line}]` — plain map assignment, so when
  two or more functions in one file start on the same line they share one
  key and **every** function on that line receives the coverage of
  whichever coverage entry was written last.
- `lookupCoverage` looks up `(file, line)`, then `(basename, line)`,
  never consulting the names both sides already carry
  (`FuncCoverage.FuncName` and `FunctionComplexity.Function`).

The defect is rare in gofmt'd Go (two `func` declarations can share a
line only in unformatted code) but common for external analyzers over
TypeScript/JavaScript, where arrow functions and callbacks routinely
share a line (e.g. `rows.filter((r) => r.active).map((r) => r.id)`).
Observed on zero-dot-force/reading-stone (lcov coverage input,
zero-dot-force/reading-stone#59): the analyzer reports each callback as
its own function in both complexity and coverage with the same
`start_line` and distinct names, and its coverage entries are sorted by
(file, start_line, function) — so under the positional join every
function on the line gets the coverage of the alphabetically last name.
A fully covered callback can score 0%, an uncovered one 100%, and those
wrong percentages flow into CRAP scores, CRAPload, GazeCRAP quadrants,
and every gate downstream (`gaze crap`, `gaze report`, both Go-native
and `--analyzer` modes — they all join through `crap.Analyze`).

The basename fallback index has the same weakness independently: two
files with the same basename (`src/a/index.ts` vs `src/b/index.ts`)
collide on any shared line, again with an arbitrary last-write winner.

This is an Accuracy violation (Principle I): gaze currently reports
coverage numbers that do not correspond to any real per-function
measurement. The fix follows the issue's suggested three-step join:
name first, then positional keys only when unambiguous.

## What Changes

- Make the coverage join name-aware: `lookupCoverage` tries
  `(file, start_line, name)` first, using the function names both sides
  of the join already carry. No provider interface, protocol, or JSON
  shape changes — `FuncCoverage.FuncName` and
  `FunctionComplexity.Function` exist today and are simply unused in
  the join.
- Refuse ambiguous positional fallbacks: when the name-keyed lookup
  misses, `(file, start_line)` is used only when **exactly one**
  coverage entry maps to that key. This preserves today's behavior for
  any analyzer whose coverage and complexity names don't match exactly
  (issue step 2) while ending the arbitrary last-write winner on
  shared lines.
- Apply the same discipline to the basename index: a basename key
  (named or positional) is used only when exactly one coverage entry
  maps to it, so same-basename files (`index.ts` in two directories)
  can no longer cross-contaminate.
- Make the join order-independent: results must not depend on the order
  coverage entries arrive (today's last-write-wins makes them depend on
  it — reading-stone's sorted input is precisely what made the bug
  deterministic but wrong).
- Update the join's unit tests (the current `buildCoverMap` /
  `lookupCoverage` tests assert the positional-only maps directly) and
  add regression tests for the same-line collision, the basename
  collision, the name-mismatch fallback, and order independence.

CRAP/GazeCRAP formulas, quadrants, fix strategies, summary aggregation,
JSON schema, and output formats are untouched. Only the value feeding
`Score.LineCoverage` changes — and only for inputs where it is
currently arbitrary.

## Out of Scope

- Changes to the external analyzer protocol (`internal/protocol/`) or
  provider interfaces (`internal/crap/provider.go`) — both sides of the
  join already carry names.
- Name normalization or fuzzy name matching between analyzers (exact
  string equality only; the unambiguous positional fallback exists
  precisely because names may not match).
- The contract-coverage join (`ContractCoverageProvider`), the
  cognitive-complexity join (`cognitiveKey`, already name-keyed), and
  the baseline comparison join (`file:function` key, already
  name-aware).
- New CLI flags, output fields, or JSON schema properties.
- Diagnostics/warnings for ambiguous keys (see design D6 — recorded as
  a deliberate non-goal).

## Capabilities

### New Capabilities
- `crap-coverage-join`: the join that attaches per-function line
  coverage to per-function complexity in the CRAP pipeline — lookup
  precedence (name first, then unambiguous positional keys, exact path
  before basename), ambiguity refusal, and order independence.

### Modified Capabilities
- None

### Removed Capabilities
- None

## Impact

### Files Modified
- `internal/crap/analyze.go`: `coverKey`/`coverMaps` gain name-keyed
  maps and per-key entry counts; `buildCoverMap` counts entries per
  key; `lookupCoverage` implements the four-tier lookup ladder.
- `internal/crap/crap_test.go`: rewrite the five direct
  `buildCoverMap`/`lookupCoverage` map-internals tests as behavior
  tests; add collision, fallback, basename, and order-independence
  regression tests.
- `internal/crap/analyze_internal_test.go`: adapt the `makeCoverMap`
  test helper (and its ~10 `computeScores` call sites, if signature
  changes) to the new `coverMaps` shape.
- `internal/crap/bench_test.go`: `BenchmarkBuildCoverMap` compiles
  unchanged (same signature); optionally give benchmark entries names.
- New external-package test file in `internal/crap` using
  `internal/provider/mockprovider` for one `Analyze`-level end-to-end
  collision regression (first real consumer of the mocks; external
  `package crap_test` avoids the import cycle).
- Docs: `docs/reference/cli/crap.md` (a short "Coverage matching"
  subsection documenting lookup precedence), `AGENTS.md` (Recent
  Changes).

### Behavioral Changes
- Functions sharing a `(file, start_line)` with distinct names now get
  their own coverage percentage instead of the last-written one
  (fixes the reading-stone symptom end to end: CRAP, CRAPload,
  quadrant counts, and worst-offender lists become correct).
- A function whose name matches no coverage entry on an ambiguous
  (multi-entry) shared line now scores 0% line coverage instead of an
  arbitrary neighbor's percentage — the conservative, deterministic
  result.
- Same-basename files no longer cross-contaminate via the basename
  index when their shared (basename, line) key is ambiguous.
- Go-native runs are effectively unchanged: gofmt'd Go has at most one
  function per (file, line), so every positional key stays
  unambiguous, and where Go coverage names (gocyclo format) match
  complexity names the new name-keyed tier returns the same value the
  positional tier did.
- JSON output shape, exit codes, and thresholds are unchanged.

### Adjacent Module Impact
- `gaze report` (`internal/aireport/runner_steps.go` → `crap.Analyze`)
  and external-analyzer mode (`internal/adapter/coverage.go` →
  `convertCoverage`, which already populates `FuncName`) inherit the
  fix with no code changes of their own.
- `internal/crap/contract.go` (contract coverage builder) does not use
  `coverMaps` and is untouched.
- Coverage ratchets and CRAPload gates: gaze's own dogfood numbers
  should not move (Go-native, no shared lines); a scoped check is a
  verification task.

## Constitution Alignment

Assessed against the Gaze project constitution
(`.specify/memory/constitution.md`, v1.4.0).

### I. Accuracy

**Assessment**: PASS

The change removes a correctness defect: per-function line coverage
currently assigned by map-write order is replaced by the coverage entry
that names the same function, and ambiguous keys are refused rather
than resolved arbitrarily. Known-good and known-bad scenarios are
pinned by automated regression tests (same-line distinct names, name
mismatch with a single entry, ambiguous positional key, basename
collision, reversed input order), per the principle's requirement that
accuracy claims be backed by regression tests.

### II. Minimal Assumptions

**Assessment**: PASS

No new assumptions about the host project: the join uses exact name
string equality only when it is available, and every existing
name-mismatched analyzer keeps today's result through the
unambiguous-positional fallback. No annotation, restructuring, or
configuration is required of any project or analyzer, and already
supported environments (Go-native) retain identical behavior.

### III. Actionable Output

**Assessment**: PASS

Per-function coverage, CRAP, and quadrant classifications become
truthful for shared-line functions, so remediation guidance
(`add_tests`, `add_assertions`, …) points at functions that actually
lack coverage instead of functions that merely shared a line with an
uncovered neighbor. Output remains available in the same
human-readable and machine-readable formats, and results are
comparable across runs — the join becomes deterministic in input
order, where it is currently order-dependent.

### IV. Testability

**Assessment**: PASS

The join is a pair of pure functions over plain input slices
(`buildCoverMap`, `lookupCoverage`), testable in isolation with
table-driven tests and no external services; the end-to-end symptom is
pinned through mock providers. The coverage strategy for the changed
code is specified in the tasks (unit regression table plus one
`Analyze`-level test, ≥90% line coverage ratchet on the changed
functions per project precedent).
