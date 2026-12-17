## Context

`BuildQualityFromMappings` (`internal/adapter/quality.go`) is the
sole builder of quality reports in external-analyzer mode, used by
both `gaze quality --analyzer` and `gaze report --analyzer`. Per test
function it:

1. collects the distinct target functions referenced by the test's
   mappings into `targetSet` (a `map[funcKey]struct{}`),
2. unions the targets' side effects into one `effects` slice by
   iterating `for fk := range targetSet` (deduplicated by effect ID),
3. computes contract coverage via the shared
   `quality.ComputeContractCoverage(effects, taxonomyMappings)`,
   which emits `Gaps`/`GapHints` in `effects` order,
4. labels the report with `testMappings[0]`'s target as
   `TargetFunction` ("display purposes only").

Three ordering defects follow:

- **Map iteration nondeterminism (the reported bug).** Go randomizes
  map iteration per iteration, so step 2 produces a different
  `effects` order on every call. Gaps, gap hints, and ambiguous
  effects inherit that order. `reports` is sorted afterwards, but
  gaps within a report are not.
- **Label mismatch (the reported bug).** `Gaps` is the union across
  all targets, but every renderer labels each gap row with the
  report-level `TargetFunction` — the first target. For a
  multi-target test, rows are misattributed.
- **Non-total sorts (same output path).** `reports` is sorted by
  `TestFunction` only, and `buildQualitySummary` sorts
  `WorstCoverageTests` by percentage only, both with unstable
  `sort.Slice`. Ties (same test name in different files; equal
  percentages) resolve according to the pre-sort order, which comes
  from `mappingsByTest` map iteration — another run-to-run coin
  flip that re-orders the worst-tests table and the gaps table.

The Go-native path (`internal/quality/quality.go`, `quality.Assess`)
builds one report per test-target pair and never unions targets, so
it is unaffected — and the epic forbids touching it.

Renderers that display gap rows today:

- `internal/aireport/render_markdown.go` `writeGapRows` — the
  "Coverage Gaps in Worst Tests" table (the observed surface),
  labels every row `t.TargetFunction.QualifiedName()`.
- `internal/quality/report.go` `writeGapsSection` — text output;
  gap lines carry no function name at all (the report header carries
  the first target).
- `internal/quality/html.go` + `quality.html.tmpl` — gap list items
  carry no function name.
- `internal/aireport/compact.go` — the compact AI payload projects
  `Gaps`/`GapHints` into `compactContractCoverage` but carries no
  per-gap function, and re-sorts compact reports by percentage only
  (same tie hole).

## Goals / Non-Goals

### Goals

- Two runs of `gaze quality --analyzer` / `gaze report --analyzer`
  on identical input produce byte-identical JSON (epic #449
  constraint).
- Gap rows in every renderer name the function that owns the gap,
  not the first target of a multi-target test (epic #449
  constraint).
- Regression test: a multi-target test built repeatedly asserts gap
  order and per-gap labels.
- Keep quality scores bit-identical (epic #449 constraint): only
  ordering and additive attribution change.
- Keep `internal/quality/quality.go` and
  `quality.ComputeContractCoverage` unmodified (epic #449
  constraint).

### Non-Goals

- Fixing any other epic #449 piece (determinism or labeling issues
  outside this quality path).
- Populating per-gap owners in the Go-native path (its reports are
  per test-target pair; the report-level label is already correct
  there).
- Changing the external analyzer protocol (`test_mapping` shape,
  `internal/protocol/`).
- Reordering single-target reports' gaps beyond what determinism
  requires (their order is already stable given identical analyzer
  input and stays as-is).
- Editing epic #449's body (automation owns progress reporting).

## Decisions

### D1: Sort the target iteration, preserve within-target order

**Decision**: Collect `targetSet` keys into a slice and sort by
(package, function) before building the unioned `effects` slice.
Within each target, keep `effectsByFunc`'s order (analysis-result
order). Keep the ID deduplication. The comparison is Go's native
byte-wise lexicographic string ordering, and the sort is total by
construction: the adapter's `funcKey` IS the (package, function)
pair, so the collected key slice holds no duplicates and no two
distinct keys tie. Mappings whose targets share a package and
function name collapse into one key — the pre-existing `funcKey`
grouping semantics, unchanged here — so they form one target group,
never two tied entries, and no map-iteration-order fallback remains
anywhere on the output path.

**Rationale**: This removes the only in-process source of
nondeterminism (map iteration) while making the smallest possible
behavioral change: single-target reports — the overwhelming majority
— keep exactly their current effect order, so their JSON is
byte-identical to pre-change output given identical analyzer input.
Multi-target reports change from random order to a canonical
target-grouped order, which also reads well in the rendered table
(consecutive rows share a target).

**Alternatives rejected**:
- *First appearance in `testMappings`*: also deterministic, but
  ties the effect order to the analyzer's mapping emission order;
  the alphabetical sort is canonical regardless of analyzer
  behavior.
- *Sort the final `effects` slice by (Location, ID)*: fully
  canonical, but changes single-target reports' gap order too, and
  location strings sort lexicographically — `file.ts:99:5` would
  sort after `file.ts:100:5` — an ordering that looks wrong to
  humans and invites "fix the line-number sort" follow-ups.
  Determinism does not require a location sort; it requires a total,
  reproducible order.

### D2: Carry per-gap owners as `GapTargets []FunctionTarget` on
`ContractCoverage`

**Decision**: Add `GapTargets []taxonomy.FunctionTarget` to
`taxonomy.ContractCoverage` with `json:"gap_targets,omitempty"`,
documented as parallel to `Gaps` (`len(GapTargets) == len(Gaps)`
when populated). It follows the exact precedent of `GapHints`, the
existing parallel-to-`Gaps` metadata slice. Populated only by the
external-analyzer path.

**Mechanism**: Generalize the adapter's `locationByFunc` map to
`targetByFunc map[funcKey]taxonomy.FunctionTarget` (the analysis
results already carry full `FunctionTarget`s, including location —
the current map stores a projection of the same data). After
`ComputeContractCoverage` returns, join each `cc.Gaps[i].ID` back to
its owning `funcKey` via an ID→`funcKey` index built from
`effectsByFunc` while assembling the union, and append
`targetByFunc[key]` to `cc.GapTargets` in gap order. The join is
total by construction: every gap is an element of `effects`, and
every element of `effects` came from exactly one `effectsByFunc`
entry. (Effect IDs hash pkg+func+type+location, so an ID cannot
legitimately map to two functions; a malformed analyzer that reuses
IDs resolves first-wins in the index — the report remains
deterministic.)

**Why the adapter populates it post-computation**: the epic forbids
touching `internal/quality/quality.go`, and
`ComputeContractCoverage` is shared with the Go-native path whose
callers would all need signature changes. Populating the parallel
slice after the call keeps the shared metric function and all its
Go-native callers byte-for-byte untouched. The join happens in the
same function, immediately after computation, before any
reordering — the parallel-slice invariant is easy to audit.

**Alternatives rejected**:
- *Change `Gaps` to a wrapper type (`[]Gap{Effect, Target}`)*: a
  breaking change to the quality JSON contract, the embedded schema,
  and every consumer of `.Gaps` across both paths — far beyond this
  issue's blast radius.
- *Use `SideEffect.Detail`*: `Detail` is documented as opaque
  analyzer-provided passthrough, "passed through … without
  interpretation". Storing gaze-computed attribution there would
  violate that contract and could collide with analyzer keys.
- *Add a `Function` field to `SideEffect`*: `SideEffect` is shared
  by the Go-native analysis, protocol conversion, and CRAP paths;
  a sometimes-populated field on the core type invites confusion,
  and the Go-native path could not populate it without touching
  forbidden files.

### D3: Renderer fallback rule — per-gap owner when present,
report target otherwise

**Decision**: Every renderer that names a target for a gap uses
`cc.GapTargets[i]` when `i < len(cc.GapTargets)` and
`GapTargets[i].Function != ""`, else the report-level
`TargetFunction`. The `Function != ""` guard covers a hypothetical
zero-valued join miss and keeps the fallback total.

- Markdown (`writeGapRows`): the Target column uses the per-gap
  owner, `escapeCell`d through `tableName` as today.
- Text (`writeGapsSection`): prefix each gap line with the owning
  function when attribution is present —
  `      - [classifyExpectChain] ReturnValue: description (location)`
  — bracketed ASCII prefix, matching the line's existing shape.
- HTML (`buildQualityHTMLEffects` + template): `qualityHTMLEffect`
  gains an `Owner` string; the `<li>` renders
  `<span class="muted">{{.Owner}}:</span>` before the type when
  non-empty.
- Compact AI payload: `compactContractCoverage` gains
  `GapTargets []taxonomy.FunctionTarget` (`gap_targets,omitempty`);
  `projectContractCoverage` copies it. `FunctionTarget` is already
  self-contained in the compact form (`TargetFunction` uses it
  directly), so no further projection is needed.

**Rationale**: Go-native reports render exactly as before (their
`GapTargets` is nil); external-analyzer reports name the true owner.
One rule, applied uniformly — Composability First: consumers degrade
gracefully when the new data is absent. Owner names are
analyzer-controlled untrusted strings: every surface applies the same
escaping it already applies to target-function labels (markdown
`escapeCell`, `html/template` contextual auto-escaping) — a spec-level
MUST carried by the delta spec's escaping scenario — and the
length-mismatch/empty-owner fallback keeps degraded payloads
renderable without panicking.

### D4: Total-order the report-level sorts

**Decision**:
- `reports` sort key becomes `(TestFunction, TestLocation)`.
- `buildQualitySummary`'s `WorstCoverageTests` sort key becomes
  `(Percentage, TestFunction, TestLocation)`.
- `compactQualityField`'s compact-report sort key becomes
  `(Percentage, TestFunction, TestLocation)` (same tie hole, same
  fix; makes the compact path locally deterministic rather than
  relying on its input already being sorted).

**Rationale**: These are the remaining order-affecting sites on the
output path; without them, "byte-identical JSON" holds only
probabilistically for inputs with ties. Unstable `sort.Slice` is
deterministic for a given input, but ties make the input order
map-iteration-dependent upstream — the tie-breaks remove that
dependence at every level. `WorstCoverageTests` membership under
boundary ties also becomes deterministic (it was random); membership
is not a score, and percentages are unchanged.

### D5: Tests — repeated invocation plus canonical expectation

**Decision**:
- Unit regression in `internal/adapter`: a synthetic multi-target
  test (two targets, each with asserted and unasserted contractual
  effects) drives `BuildQualityFromMappings` repeatedly (≥25
  iterations — map-iteration randomization gives each iteration a
  fresh order, so a wrong implementation fails quickly); each
  iteration's marshaled reports JSON MUST be byte-identical to the
  first, gaps MUST be in canonical order (all of the
  alphabetically-first target's effects, then the second's), and
  `GapTargets[i].Function` MUST equal the function owning
  `Gaps[i]`'s effect ID.
- Tie-break tests: same test name in two files; two reports with
  equal percentages — assert stable report and worst-tests order
  across repeated builds.
- Renderer tests: markdown table rows, text gap lines, and HTML gap
  items name owning functions; a no-`GapTargets` fixture asserts the
  fallback preserves current output.
- Resilience and escaping tests: duplicate or missing effect IDs
  resolve first-wins with renderer fallback (no panic);
  length-mismatched `GapTargets` render per-index safely; owner names
  containing markdown/HTML-significant characters are escaped exactly
  like existing target labels.
- Schema: quality JSON containing `gap_targets` validates against
  the updated embedded schema.
- End-to-end: extend the fake analyzer with a flag-gated
  `--multi-target-mapping` mode emitting one test whose mappings
  reference two targets, so the session-level test exercises the
  full protocol path without disturbing the existing four-mapping
  fixtures and their count assertions. The session-level test
  carries the subprocess isolation guards (TC-011): skip via
  `testing.Short()` for the standard suite, skip when
  `GAZE_COVERAGE_RUN` is non-empty (nested-coverage recursion
  guard), and use `t.TempDir()` for any filesystem state.

**Rationale**: `BuildQualityFromMappings` is a pure function, so
determinism is testable without subprocesses (Testability). The
repeated-invocation pattern directly encodes the epic constraint;
the canonical-expectation assertions pin the exact order so a future
regression cannot hide behind "still deterministic, differently".

### D6: Docs and website gate

**Decision**: Update `docs/reference/json-schemas.md`
(`gap_targets` row in the ContractCoverage field table + example),
`docs/reference/cli/quality.md` (gap rows name the owning function
for multi-target tests; output is deterministic across runs), and
`AGENTS.md` Recent Changes. File a documentation issue in
`unbound-force/website` before the implementing PR merges
(user-facing output change — Website Documentation Gate).
Coverage target (Constitution Principle IV, tracked as task 6.5):
the new/changed code — `internal/adapter/quality.go` plus the
renderer helpers in `internal/quality/report.go`,
`internal/quality/html.go`, `internal/aireport/render_markdown.go`,
and `internal/aireport/compact.go` — MUST hold ≥90% line coverage,
evidenced by `go tool cover -func` output recorded in the PR
(precedent: baseline-absolute-path-compat), and CRAPload MUST NOT
regress versus the merge-base summary.

## Risks / Trade-offs

- **Gap order changes for multi-target tests.** Unavoidable — the
  old order was random. The new order is canonical and documented in
  the spec delta. Consumers diffing quality JSON across gaze
  versions see a one-time reordering; scores are unchanged.
- **`gap_targets` grows the quality JSON** by one array entry per
  gap (package, function, signature, location per entry). Bounded by
  the existing gap lists; omitted entirely when no gaps exist. The
  compact payload caps quality reports at 50 (existing bound).
- **Parallel-slice fragility.** A third index-aligned slice
  (`Gaps`, `GapHints`, `GapTargets`) must stay in lockstep. The
  join happens immediately after computation in one function, the
  GoDoc states the invariant, and the regression test asserts
  `len(GapTargets) == len(Gaps)` and per-index ownership — the same
  discipline `GapHints` already carries.
- **Duplicate effect IDs from a malformed analyzer** could make the
  ID→funcKey join ambiguous. First-wins indexing keeps output
  deterministic; the report content is no worse than today (the
  union dedup already drops such duplicates).
- **`WorstCoverageTests` membership under exact ties** becomes
  deterministic instead of random. A test at the top-5 boundary with
  a tied percentage may now consistently appear or not appear where
  it previously flickered. This is the desired behavior for a CI
  gate; percentages themselves are untouched.
