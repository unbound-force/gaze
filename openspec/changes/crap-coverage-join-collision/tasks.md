<!---
  [P] marks tasks eligible for parallel execution.
  Add [P] when a task: (a) touches different files from
  other [P] tasks in the same group, (b) has no dependency
  on prior tasks in the group, (c) can safely execute
  without ordering constraints.
  Do NOT add [P] when tasks modify the same file — parallel workers will cause merge conflicts.
  Tasks without [P] run sequentially first, then [P] tasks run in parallel.
-->

## 1. Core join fix — name-aware coverage lookup

- [x] 1.1 Add `namedKey {file, line, name}` and `coverEntry {percentage float64, count int}` types and update `coverKey`/`coverMaps` doc comments in `internal/crap/analyze.go` per design D3 (coverMaps becomes `exactNamed`, `exact`, `baseNamed`, `basename` of `map[K]*coverEntry`; coverKey unchanged)
- [x] 1.2 Implement `insertCoverEntry` generic helper and rewrite `buildCoverMap` to populate all four maps in one O(n) pass with per-key entry counting in `internal/crap/analyze.go` (D2: duplicates increment `count`; stored percentage of an ambiguous key is never read)
- [x] 1.3 Rewrite `lookupCoverage` as the four-tier ladder `exactNamed → exact (unique) → baseNamed (unique) → basename (unique) → 0` with GoDoc documenting precedence and uniqueness gate in `internal/crap/analyze.go` (D1)
- [x] 1.4 Run `go vet ./internal/crap/...` and `go test -run TestBuildCoverMap -count=1 ./internal/crap/...` to confirm the new join compiles and is exercised (expect existing map-assertion tests to fail — fixed in Phase 2)

## 2. Test migration and regression coverage

- [x] 2.1 Migrate the five existing map-internals tests in `internal/crap/crap_test.go` (`TestBuildCoverMap_Basic`, `TestBuildCoverMap_Empty`, `TestLookupCoverage_ExactMatch`, `TestLookupCoverage_BasenameFallback`, `TestLookupCoverage_NoMatch`) to assert through `buildCoverMap` + `lookupCoverage` (observable contract) instead of raw map keys, preserving their current expected percentages
- [x] 2.2 Add regression table in `internal/crap/crap_test.go` for CCJ-FR-001: "Same-line functions receive their own coverage" (f=80%/g=20% same file:line), "Exact path wins over basename" (/a/foo.go vs /b/foo.go), and "No usable match yields zero"
- [x] 2.3 Add regression table in `internal/crap/crap_test.go` for CCJ-FR-002: "Name-mismatched analyzer keeps working" (single entry, mismatched name → positional fallback), "Ambiguous key with a name miss yields zero" (f/g at line, h → 0), "Duplicate entries are ambiguous", and "Single-function keys keep pre-change behavior" (Go-native parity)
- [x] 2.4 Add regression table in `internal/crap/crap_test.go` for CCJ-FR-003: "Named basename match when paths differ", "Unambiguous positional basename keeps pre-change behavior", "Same-basename files do not conflate positionally" (a/index.ts vs b/index.ts), and "Same-basename + same name do not conflate"
- [x] 2.5 Add order-independence tests in `internal/crap/crap_test.go` for CCJ-FR-004: "Reversed entry order produces identical joins" (f=80%/g=20% shared line, original vs reversed input) and "Sorted emission no longer assigns alphabetically-last coverage" (`filterCallback` 100% / `mapCallback` 0% reading-stone order, neither gets the other's percentage)
- [x] 2.6 Adapt `makeCoverMap` helper in `internal/crap/analyze_internal_test.go` to the new `coverMaps` shape (thin adapter through real `buildCoverMap` with empty `FuncName` so named tiers miss and existing `computeScores` call sites stay byte-identical; fix any site that relied on basename conflation and move its coverage to a join test in 2.4)
- [x] 2.7 Create new external-package file `internal/crap/join_collision_test.go` (`package crap_test`) with one `Analyze`-level end-to-end test via `internal/provider/mockprovider` — two same-line `FunctionComplexity` (f/g) + two same-line `FuncCoverage` (f 80%/g 20%) asserting per-function `LineCoverage` and derived CRAP, plus the reversed provider-order variant (first real consumer of the mock providers; see design D4)
- [x] 2.8 Give `BenchmarkBuildCoverMap` fixtures in `internal/crap/bench_test.go` distinct `FuncName` values so the benchmark exercises the named maps (signature unchanged)
- [x] 2.9 Run `go test -race -count=1 -short ./internal/crap/...` and fix failures until green; verify `go test -cover -run TestLookupCoverage ./internal/crap/...` shows ≥90% line coverage on the changed `buildCoverMap`/`lookupCoverage` functions

## 3. Documentation and verification

- [x] 3.1 Add a short "Coverage matching" subsection to `docs/reference/cli/crap.md` documenting lookup precedence (name first exact → positional exact → name basename → positional basename, each gated on exactly-one-entry) and the 0% fallthrough, without adding new flags or fields
- [x] 3.2 Verify constitution alignment: confirm Accuracy (arbitrary last-write-wins removed; scenarios pinned), Minimal Assumptions (exact name equality only; mismatched names fall back), Actionable Output (truthful per-function CRAP/quadrants), and Testability (pure functions + mock-provider e2e test); record PASS on all four in the PR description
- [x] 3.3 Run `go test -race -count=1 -short ./...` at repo root and confirm no regressions; spot-check that dogfood CRAPload does not move on a Go-native run (`gaze crap ./...` before vs after yields identical scores — every positional key is still unambiguous)
- [x] 3.4 Append an entry to `AGENTS.md` Recent Changes summarizing the fix (accuracy: coverage join now name-aware; order-independent; closes #473)

<!-- scaffolded by uf vdev -->
