# Crap Coverage Join Requirements

<!--
Requirement numbering allocation:
- Allocated to this change: CCJ-FR-001 .. CCJ-FR-004
- Reserved for future crap-coverage-join changes: CCJ-FR-005
  and above
- Sibling capabilities' requirements live in their own delta
  directories (openspec/changes/<change>/specs/<capability>/) and,
  once synced, under openspec/specs/<capability>/spec.md.
- Related but separate capabilities (baseline comparison,
  ci-gate-integrity, quality-external-analyzer) carry their own
  requirement sets and are not modified by this change.
-->

## ADDED Requirements

### Requirement: Name-First Coverage Lookup

When the CRAP pipeline joins per-function line coverage to a
per-function complexity entry — in `crap.Analyze` via `buildCoverMap`
and `lookupCoverage`, reached by `gaze crap`, `gaze report`, and
external-analyzer mode — the lookup MUST first attempt an exact match
on `(file, start_line, function name)`, using the function name both
sides of the join already carry (`FuncCoverage.FuncName` and
`FunctionComplexity.Function`). Name matching MUST be exact string
equality; no normalization, prefix, or fuzzy matching is performed.
Exact-path keys MUST be attempted before basename keys, and within
each path tier the name-keyed lookup MUST be attempted before the
positional lookup. When no usable key matches at any tier, the joined
line coverage MUST be 0.

#### Scenario: Same-line functions receive their own coverage

- **GIVEN** coverage entries for functions `f` (80.0%) and `g` (20.0%)
  in the same file at the same start line, and complexity entries for
  `f` and `g` in that file at that line
- **WHEN** the coverage join runs (`lookupCoverage` per complexity
  entry, or `crap.Analyze` end to end)
- **THEN** the complexity entry for `f` MUST join 80.0% and the entry
  for `g` MUST join 20.0%
- **AND** the CRAP scores, quadrant classifications, and fix
  strategies derived from those entries MUST use those percentages

#### Scenario: Exact path wins over basename

- **GIVEN** a complexity entry for file `/a/foo.go`, line 10, function
  `f`, and coverage entries for `/a/foo.go` line 10 function `f`
  (80.0%) and `/b/foo.go` line 10 function `f` (20.0%)
- **WHEN** the coverage join runs
- **THEN** the complexity entry MUST join 80.0% — the exact-path
  name-keyed match, not the basename match

#### Scenario: No usable match yields zero coverage

- **GIVEN** a complexity entry whose file, line, and name match no
  coverage entry at any tier, and whose positional keys are either
  absent or ambiguous
- **WHEN** the coverage join runs
- **THEN** the joined line coverage MUST be 0

### Requirement: Unambiguous Positional Fallback

A positional `(file, start_line)` key MUST be used only when exactly
one coverage entry maps to it. When two or more coverage entries map
to the same positional key — distinct function names, or duplicate
entries — the positional key MUST NOT be used, and the lookup MUST
fall through to the basename tiers or 0. This preserves pre-change
behavior for analyzers whose coverage and complexity function names do
not match exactly while ending last-write-wins conflation on shared
lines.

#### Scenario: Name-mismatched analyzer keeps working

- **GIVEN** exactly one coverage entry for a `(file, start_line)` key,
  whose function name differs from the complexity entry's function
  name, and no basename-tier match
- **WHEN** the coverage join runs
- **THEN** the single entry's percentage MUST be joined — identical to
  the behavior before this change

#### Scenario: Ambiguous key with a name miss yields zero

- **GIVEN** coverage entries for `f` (80.0%) and `g` (20.0%) at the
  same `(file, start_line)`, and a complexity entry at that key named
  `h` (matching neither)
- **WHEN** the coverage join runs
- **THEN** the complexity entry for `h` MUST join 0 — not `f`'s or
  `g`'s percentage
- **AND** the result MUST NOT depend on which coverage entry the
  provider happened to emit last

#### Scenario: Duplicate coverage entries are ambiguous

- **GIVEN** the same coverage entry (same file, start line, and
  function name) reported twice by the provider
- **WHEN** the coverage join runs
- **THEN** both the name-keyed and positional keys for that function
  MUST be treated as mapping to two entries and MUST NOT be used, and
  the joined coverage MUST fall through per the ladder (to a basename
  tier if unambiguous there, otherwise 0)

#### Scenario: Single-function keys keep pre-change behavior

- **GIVEN** a Go-native run where every `(file, start_line)` key has
  exactly one coverage entry — the gofmt'd Go case
- **WHEN** the coverage join runs before and after this change
- **THEN** every function's joined line coverage MUST be identical to
  the pre-change result, whether the coverage and complexity names
  match (name-keyed tier) or not (unambiguous positional fallback)

### Requirement: Basename Index Ambiguity

Basename keys — named `(basename, start_line, name)` and positional
`(basename, start_line)` — MUST be attempted only after the exact-path
tiers, and a basename key MUST be used only when exactly one coverage
entry maps to it. Entries from different files sharing a basename MUST
NOT be conflated through an ambiguous basename key.

#### Scenario: Named basename match when paths differ

- **GIVEN** a coverage entry for `/other/path/foo.go`, line 10,
  function `f` (60.0%), and a complexity entry for
  `/different/path/foo.go`, line 10, function `f`
- **WHEN** the coverage join runs
- **THEN** the complexity entry MUST join 60.0% via the name-keyed
  basename match

#### Scenario: Unambiguous positional basename keeps pre-change behavior

- **GIVEN** exactly one coverage entry for basename `foo.go` at line
  10, whose function name differs from the complexity entry's name,
  and no exact-path match
- **WHEN** the coverage join runs
- **THEN** that entry's percentage MUST be joined — identical to the
  behavior before this change

#### Scenario: Same-basename files do not conflate positionally

- **GIVEN** coverage entries for `src/a/index.ts` line 5 function `f`
  (90.0%) and `src/b/index.ts` line 5 function `g` (10.0%), and
  complexity entries for both functions whose file paths do not match
  the coverage paths exactly
- **WHEN** the coverage join runs
- **THEN** the positional basename key (`index.ts`, 5) MUST NOT be
  used (two entries map to it)
- **AND** each function MUST join its own coverage via the name-keyed
  basename tier, or 0 when its name matches no coverage entry

#### Scenario: Same-basename files with the same function name do not conflate

- **GIVEN** coverage entries for `src/a/index.ts` line 5 function `f`
  (90.0%) and `src/b/index.ts` line 5 function `f` (10.0%)
- **WHEN** the coverage join runs for a complexity entry named `f` at
  basename `index.ts`, line 5
- **THEN** the name-keyed basename key MUST NOT be used (two entries
  map to it), the positional basename key MUST NOT be used, and the
  joined coverage MUST be 0 unless an exact-path tier matches

### Requirement: Join Order Independence

The coverage joined to any function MUST NOT depend on the order in
which the LineCoverageProvider emits coverage entries. Two providers
(or two runs of one provider) emitting the same set of coverage
entries in different orders MUST produce identical joined coverage for
every complexity entry.

#### Scenario: Reversed entry order produces identical joins

- **GIVEN** the same set of coverage entries, containing at least one
  shared-line group with distinct names and differing percentages,
  presented in two orders (original and fully reversed)
- **WHEN** the coverage join runs for each order
- **THEN** every complexity entry MUST join the same percentage under
  both orders

#### Scenario: Sorted emission no longer assigns the alphabetically last coverage

- **GIVEN** a provider that emits coverage entries sorted by (file,
  start_line, function) — the reading-stone emission order — with two
  functions `filterCallback` (100.0%) and `mapCallback` (0.0%)
  sharing a start line
- **WHEN** the coverage join runs
- **THEN** `filterCallback` MUST join 100.0% and `mapCallback` MUST
  join 0.0%
- **AND** neither function MUST receive the other's percentage, as the
  pre-change last-write-wins join would have assigned both functions
  the alphabetically last entry's percentage
