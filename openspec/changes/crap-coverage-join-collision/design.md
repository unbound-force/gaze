## Context

The CRAP pipeline joins per-function line coverage to per-function
complexity inside `crap.Analyze` (`internal/crap/analyze.go`):

1. Step 1 fetches `[]FuncCoverage` from `Options.LineCoverageProvider`
   (Go-native: `ParseCoverProfile`; external:
   `ExternalLineCoverageProvider` → `convertCoverage` in
   `internal/adapter/coverage.go`, which populates `FuncName` from
   `protocol.FunctionCoverageData.Function`).
2. Step 2 fetches `[]FunctionComplexity` from
   `Options.ComplexityProvider` (Go-native: gocyclo wrapper in
   `internal/provider/goprovider/complexity.go`, `stat.FuncName`;
   external: `protocol.ComplexityResult`).
3. Step 3 builds the lookup: `buildCoverMap` writes
   `exact[coverKey{file: fc.File, line: fc.StartLine}] = fc.Percentage`
   and `base[coverKey{file: filepath.Base(fc.File), line: fc.StartLine}]
   = fc.Percentage` — plain map assignment, last write wins.
4. Step 5 joins: `computeScores` calls
   `lookupCoverage(stat, coverMap)` per complexity entry, which tries
   `exact[(file, line)]`, then `basename[(base(file), line)]`, else 0.

Neither side's function name participates. `coverKey` is
`struct{ file string; line int }` (analyze.go:221-225). So when two
functions in one file start on the same line they share one key and
every one of them receives the coverage of whichever entry was written
last (issue #473). The basename index has the same weakness
independently: two files with the same basename collide on any shared
line.

Both join inputs already carry the missing datum:
`FuncCoverage.FuncName` (coverage.go:23, format `Save` or
`(*Store).Save` from `findFunctions`/`recvTypeString`) and
`FunctionComplexity.Function` (provider.go:32, gocyclo's
`stat.FuncName`, same `(*Store).Save` convention). The external
analyzer protocol carries names on both sides as well. Go-native
names should agree (both derive from `ast.FuncDecl` with identical
receiver formatting); the join must nonetheless not *require* them to
agree.

Trigger (issue #473, zero-dot-force/reading-stone lcov support): a
TypeScript analyzer reports each same-line callback as its own
function in both complexity and coverage, same `start_line`, distinct
names, coverage entries sorted by (file, start_line, function) — so
the last-write winner is the alphabetically last name's percentage for
every function on the line. Wrong percentages then propagate to
`Score.LineCoverage`, `Formula`, `ClassifyQuadrant`, `assignFixStrategy`,
`buildSummary` (CRAPload, quadrant counts, worst offenders,
recommended actions), and every `--max-crapload` /
`--max-gaze-crapload` gate, in `gaze crap` and `gaze report`, Go-native
and `--analyzer` modes alike.

Adjacent joins that already include the name and are NOT touched:
`cognitiveKey{file, function}` (analyze.go:248-251), the baseline
`file:function` key (`internal/crap/compare.go`), and the
contract-coverage `(pkg, function)` callback. Everything in this
change is confined to `coverKey`/`coverMaps`/`buildCoverMap`/
`lookupCoverage` and their tests — unexported, single package, no
public API.

## Goals / Non-Goals

### Goals

- Name-first join: `(file, start_line, name)` is attempted before any
  positional key, using exact string equality on names both sides
  already carry
- Positional `(file, start_line)` fallback only when exactly one
  coverage entry maps to the key (issue step 2 — preserves behavior
  for analyzers whose coverage and complexity names don't match)
- The same discipline on the basename index (issue step 3): basename
  keys, named or positional, usable only when exactly one coverage
  entry maps to them
- Order independence: joined coverage must not depend on coverage
  entry order (CCJ-FR-004)
- Zero behavior change whenever every `(file, start_line)` key is
  unambiguous — the Go-native case (CCJ-FR-002, "Single-function keys
  keep pre-change behavior")
- No changes to provider interfaces, the analyzer protocol, JSON
  schema, output formats, formulas, or exit codes
- Regression tests pinning every spec scenario, plus one
  `crap.Analyze`-level end-to-end test through mock providers

### Non-Goals

- Name normalization or fuzzy matching (receiver-format differences,
  anonymous-function naming conventions, camelCase variants) — the
  unambiguous positional fallback exists precisely so name mismatch
  needs no repair; normalization would reintroduce conflation risk
- Diagnostics for refused (ambiguous) keys — see D6
- Changing `cognitiveKey`, baseline, or contract-coverage joins
- Teaching `LineCoverageProvider` implementations to deduplicate or
  sort their output — the join must be robust to any provider order
  or duplication by construction

## Decisions

### D1: Four-tier lookup ladder — named exact, positional exact, named basename, positional basename; every positional or basename tier gated on uniqueness

`lookupCoverage` walks, in order:

1. `exactNamed[(file, line, name)]` — usable when exactly one coverage
   entry maps to the key
2. `exact[(file, line)]` — usable when exactly one coverage entry maps
   to the key
3. `baseNamed[(base(file), line, name)]` — same uniqueness gate
4. `basename[(base(file), line)]` — same uniqueness gate
5. otherwise 0

Rationale: the ladder is ordered from most to least specific evidence
about identity. A same-path match is stronger than a basename match;
within a path tier, a name match is stronger than a position guess.
Named tiers precede positional tiers within each path tier, so the
named hit and the unambiguous positional hit can never disagree (when
`(file, line)` is unambiguous, a name hit is that same entry). Exact
tiers precede basename tiers, preserving today's path-preference. The
basename tiers keep their historical purpose — tolerating path
differences between providers — but stop conflating same-basename
files.

Alternative orderings considered: basename-named before
exact-positional (rejected: a same-path positional match is stronger
evidence than a different-path name match); dropping the basename
index entirely (rejected: breaks path-difference tolerance that real
external setups rely on, and CCJ-FR-003 pins its survival).

### D2: Ambiguity is an entry count — a key is usable iff exactly one coverage entry maps to it; duplicates count

"Exactly one coverage entry has that key" (issue step 2) is
implemented literally: `buildCoverMap` counts entries per key; a key
with `count > 1` is never used. This has two deliberate consequences:

- Two same-line functions with distinct names make the positional key
  ambiguous — correct, that is the bug being fixed.
- A provider that emits the *same* entry twice (same file, line, and
  name, even with identical percentage) makes both its named and
  positional keys ambiguous, and the function joins via a basename
  tier or 0.

The duplicate case is the conservative trade-off. Alternative
considered: treat duplicates with identical percentages as a single
entry (dedup on `(file, line, name, percentage)`). Rejected: it adds
a comparison rule to forgive a provider bug, the stored percentage
would still be arbitrary when duplicates disagree, and no known
analyzer (Go-native, reading-stone, the fake analyzer) emits
duplicates. Deterministic refusal is simpler to specify (CCJ-FR-002,
"Duplicate coverage entries are ambiguous") and to test. If a real
analyzer ever needs duplicate tolerance, that is a follow-up with a
real consumer to validate it.

### D3: `coverMaps` becomes four maps of `*coverEntry{percentage, count}`, built in one pass

```go
// namedKey extends the positional key with the function name.
type namedKey struct {
    file string
    line int
    name string
}

// coverEntry records a key's coverage percentage and how many
// coverage entries mapped to it (see D2).
type coverEntry struct {
    percentage float64
    count      int
}

type coverMaps struct {
    exactNamed map[namedKey]*coverEntry
    exact      map[coverKey]*coverEntry
    baseNamed  map[namedKey]*coverEntry
    basename   map[coverKey]*coverEntry
}
```

`buildCoverMap` keeps its single O(n) pass and signature
`func buildCoverMap(coverages []FuncCoverage) coverMaps`, inserting
each entry into all four maps through one generic helper
(`insertCoverEntry[T comparable](m map[T]*coverEntry, key T, pct
float64)`, first write stores the percentage, later writes only
increment `count` — the stored percentage of an ambiguous key is never
read). `lookupCoverage` keeps its signature
`func lookupCoverage(fc FunctionComplexity, maps coverMaps) float64`;
0 remains the "no usable data" signal, so `computeScores` and
everything downstream are untouched.

Alternatives considered: parallel `map[key]bool` ambiguity sets
(rejected: six-plus maps that can drift out of sync);
`map[key][]float64` (rejected: per-key allocation for data only the
count of which matters); a nested `map[coverKey]map[string]float64`
(rejected: positional lookup then needs a two-step dance and an
explicit emptiness rule).

`coverKey` itself is unchanged (`{file, line}`) — it remains the
positional key type; `namedKey` is added beside it. All types stay
unexported; provider interfaces, `FuncCoverage`,
`FunctionComplexity`, and the JSON schema are untouched (Composability
First / Minimal Assumptions: no consumer of the package observes any
change).

### D4: Test migration — behavior tests through `buildCoverMap` + `lookupCoverage`; `makeCoverMap` becomes a thin adapter; one external-package `Analyze` test via mockprovider

- The five existing tests in `internal/crap/crap_test.go`
  (`TestBuildCoverMap_Basic`, `TestBuildCoverMap_Empty`,
  `TestLookupCoverage_ExactMatch`, `TestLookupCoverage_BasenameFallback`,
  `TestLookupCoverage_NoMatch`) assert map internals
  (`m.exact[coverKey{...}]`). They are rewritten to construct
  `[]FuncCoverage` and assert through `lookupCoverage` — the
  observable contract — so they survive future structural changes,
  and new collision/fallback/basename/order tests are added in the
  same style (each maps to a CCJ spec scenario).
- `makeCoverMap(entries map[coverKey]float64)` in
  `analyze_internal_test.go` (~10 `computeScores` call sites) keeps
  its signature and becomes a thin adapter: each entry is converted
  to a synthetic `FuncCoverage{File, StartLine, FuncName: "",
  Percentage}` fed through the real `buildCoverMap`. Empty names mean
  the named tiers miss and the positional tier serves the lookup —
  exactly what those scoring tests exercise. Call sites stay
  byte-identical unless one relied on basename last-write-wins
  conflation (expected none; any that did is adapted and the
  collision then gets a dedicated join test).
- One `crap.Analyze`-level regression test reproduces the issue #473
  symptom end to end: `MockComplexityProvider` with two same-line
  `FunctionComplexity` (names `f`, `g`) and `MockLineCoverageProvider`
  with two same-line `FuncCoverage` (`f` 80%, `g` 20%), plus the
  reversed provider order, asserting per-function `LineCoverage` and
  derived CRAP. It lives in a new external-package file
  (`package crap_test`) because `mockprovider` imports `internal/crap`
  — an internal test file would create an import cycle. This is
  mockprovider's first in-repo consumer, which is its stated purpose
  (AGENTS.md: "enable unit testing of the universal scoring core with
  synthetic data").
- `BenchmarkBuildCoverMap` (`internal/crap/bench_test.go`) compiles
  unchanged (same signature); its fixture gains `FuncName` values so
  the benchmark exercises the named maps too.
- GoDoc on `coverKey`, `namedKey`, `coverMaps`, `coverEntry`,
  `buildCoverMap`, and `lookupCoverage` is updated to document the
  ladder and the uniqueness gate (CS-004/DR-001).

### D5: No name normalization — Go-native parity is carried by the unambiguous positional fallback, not by format repair

Go-native coverage names (`findFunctions`: `Save`,
`(*Store).Save`, including `recvTypeString`'s generic-receiver form
`Foo[T]`) and gocyclo names (`stat.FuncName`) follow the same
convention and should agree, but the join does not depend on it: where
they diverge, `(file, line)` is unambiguous in gofmt'd Go (at most one
`func` declaration per line), so tier 2 returns exactly what today's
join returns. This keeps the change honest under Minimal Assumptions —
the join exploits names when they agree and degrades to today's
behavior when they don't, without guessing at either side's naming
semantics.

### D6: No new diagnostics — refused keys are silent; 0% is the conservative signal

When a positional key is refused as ambiguous and no name matches,
the function joins 0% line coverage (and its CRAP rises accordingly).
Alternatives considered: a stderr warning per ambiguous key at
`buildCoverMap` time (rejected: it fires on the very case this change
fixes — every shared line with matching names — pure noise for
reading-stone); a per-lookup fall-through warning (rejected: requires
plumbing lookup state through `computeScores`, unbounded warning
count); a `Summary` field counting refused keys (rejected: JSON schema
growth out of proportion to the fix). The 0% result is deterministic,
conservative (it can only inflate CRAP, never hide risk), and the
affected configuration — name-mismatched analyzer *and* shared-line
functions — already received arbitrary numbers today. If users need
visibility into refused keys, that is a follow-up with its own
observability design.

### D7: Scoring, reporting, and gates are untouched; the fix is invisible to every consumer

`Formula`, `ClassifyQuadrant`, `assignFixStrategy`, `buildSummary`,
`WriteJSON`/`WriteText`/HTML, the report pipeline
(`internal/aireport/runner_steps.go` → `crap.Analyze`), external-analyzer
mode (`internal/adapter/coverage.go` — already populates `FuncName`),
and the JSON schema are all unchanged. The only observable differences
are the corrected (and now order-independent) `line_coverage` values
for functions that share a `(file, start_line)` or a basename key with
another function — exactly the outputs the constitution's Accuracy
principle requires to be truthful. Constitution alignment is assessed
in the proposal (all four principles PASS); this design's D3
(Composability First: no interface or schema change), D5 (Minimal
Assumptions: no name semantics assumed), and D6 (Observable Quality:
deterministic, comparable-across-runs output) carry the principle
references for the decisions that touch them.

## Risks / Trade-offs

- **Gate outcomes can flip on ambiguous keys.** A project whose gate
  previously passed *because* an arbitrary last-write percentage
  happened to be high can now fail (a name-miss on a shared line joins
  0%). This is the intended direction — the old number was not a
  measurement — but it is a behavior change on misconfigured or
  name-mismatched analyzer setups. Mitigated by: the reading-stone
  case (names match) is fixed outright; name-mismatched analyzers
  with unambiguous lines see no change at all (CCJ-FR-002 scenario
  "Name-mismatched analyzer keeps working"); and the new 0% is stable
  across runs, so a flipped gate fails deterministically instead of
  randomly.
- **Duplicate-emitting providers get 0%.** Accepted per D2; no known
  provider emits duplicates. Documented in the spec scenario so the
  semantics are pinned if one appears.
- **Memory: four maps instead of two.** Roughly 2× the join index
  (still O(total coverage entries), built in one pass). The existing
  benchmark guards the build cost; the absolute size is trivial
  against the per-function entries themselves.
- **Exotic basename-named stretch match.** With the exact positional
  key ambiguous, a unique same-basename, same-line, same-name entry in
  a *different* file can serve tier 3 (e.g. two `index.ts` files where
  only one has `f` at line 5). This is no looser than the basename
  fallback's historical semantics, still uniqueness-gated, and
  deterministic. Accepted.
- **Test-fixture drift.** Rewriting the five map-internals tests and
  adapting `makeCoverMap` touches working tests. The rewrite is
  behavior-preserving (same inputs, same expected percentages through
  `lookupCoverage`), and any call site that depended on conflation
  surfaces as a test failure during implementation, not as a silent
  behavior change.
