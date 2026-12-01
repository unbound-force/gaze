<!--
  [P] marks tasks eligible for parallel execution.
  Add [P] when a task: (a) touches different files from
  other [P] tasks in the same group, (b) has no dependency
  on prior tasks in the group, (c) can safely execute
  without ordering constraints.
  Do NOT add [P] when tasks modify the same file —
  parallel workers will cause merge conflicts.
  Tasks without [P] run sequentially first, then [P]
  tasks run in parallel.
-->

## 1. Deterministic Effect Assembly in BuildQualityFromMappings

- [x] 1.1 In `internal/adapter/quality.go` `BuildQualityFromMappings`: replace the `for fk := range targetSet` union loop with a sorted iteration — collect the `targetSet` keys into a slice, sort by (package, function), then union each target's `effectsByFunc` effects in that order (keep the existing ID deduplication and within-target analysis-result order). Do not alter which effects are collected, only the order (design D1).
- [x] 1.2 In the same function: extend the final `reports` sort to a total order on (TestFunction, TestLocation) (design D4).
- [x] 1.3 In the same function's `buildQualitySummary`: extend the `WorstCoverageTests` sort to (Percentage, TestFunction, TestLocation) (design D4).

## 2. Per-Gap Function Attribution

- [x] 2.1 In `internal/taxonomy/types.go`: add `GapTargets []FunctionTarget` to `ContractCoverage` with `json:"gap_targets,omitempty"`. GoDoc-comment it as parallel to `Gaps` (`len(GapTargets) == len(Gaps)` when populated), populated only by the external-analyzer quality path, omitted when there are no gaps or on the Go-native path.
- [x] 2.2 In `internal/adapter/quality.go`: generalize `locationByFunc` to `targetByFunc map[funcKey]taxonomy.FunctionTarget` (capturing each result's full `FunctionTarget`, first-seen wins, replacing the location-only projection; update the `primaryTarget` location lookup accordingly). While assembling the unioned effects, build an effect-ID → `funcKey` index from `effectsByFunc`. After `quality.ComputeContractCoverage` returns, populate `cc.GapTargets` in gap order by joining each `cc.Gaps[i].ID` through the index to `targetByFunc` (design D2). Add a GoDoc note on the parallel-slice invariant.
- [x] 2.3 In `internal/report/schema.go`: add a `gap_targets` property to the `ContractCoverage` definition — optional array of `#/$defs/FunctionTarget`, nullable like `gaps`, described as index-parallel to `gaps` and populated only by the external-analyzer path (design D2).

## 3. Renderer Updates

- [x] 3.1 In `internal/aireport/render_markdown.go` `writeGapRows`: use the per-gap owner for the Target column when `i < len(t.ContractCoverage.GapTargets)` and `GapTargets[i].Function != ""`, else the report-level `TargetFunction.QualifiedName()` (design D3).
- [x] 3.2 In `internal/quality/report.go` `writeGapsSection`: when per-gap attribution is present, prefix each gap line with the owning function in the form `      - [classifyExpectChain] ReturnValue: description (location)`; unchanged output when `GapTargets` is absent (design D3).
- [x] 3.3 In `internal/quality/html.go` and `internal/quality/quality.html.tmpl`: add an `Owner` string to `qualityHTMLEffect`, thread the gap's `GapTargets[i]` owner through `buildQualityHTMLEffects` (signature change to accept `GapTargets`), and render `<span class="muted">{{.Owner}}:</span>` before the effect type in the gaps list item when non-empty (design D3).
- [x] 3.4 In `internal/aireport/compact.go`: add `GapTargets []taxonomy.FunctionTarget` (`json:"gap_targets,omitempty"`) to `compactContractCoverage` and copy it in `projectContractCoverage`; extend the `compactQualityField` report sort to (Percentage, TestFunction, TestLocation) (design D3/D4).

## 4. Tests

- [x] 4.1 Add a regression test in `internal/adapter` (extend `quality_internal_test.go` or add `quality_determinism_test.go`): a synthetic test function whose mappings reference two targets, each with asserted and unasserted contractual effects. Invoke `BuildQualityFromMappings` ≥25 times; assert (a) every iteration's marshaled reports JSON is byte-identical to the first, (b) gaps are ordered canonically — all of the alphabetically-first target's gaps, then the second target's, in analysis-result order within each group, (c) `len(GapTargets) == len(Gaps)` and `GapTargets[i].Function` equals the function that owns `Gaps[i]`'s effect ID, (d) `GapHints` remains index-parallel, (e) contract coverage percentages, covered/total counts, and over-specification values are unchanged versus a pre-change expectation fixture (scores untouched — design D5; QEX-FR-001, QEX-FR-002).
- [x] 4.2 Add tie-break tests in `internal/adapter`: (a) two test functions with the same name in different files produce reports in stable (name, location) order across repeated builds; (b) two non-sentinel reports with equal coverage percentages produce a stable `WorstCoverageTests` order across repeated builds (design D4; QEX-FR-001).
- [x] 4.3 Add renderer tests: (a) `internal/aireport` markdown gaps-table rows name each gap's owning function for a multi-target fixture and fall back to the report target when `GapTargets` is absent; (b) `internal/quality` text `writeGapsSection` renders the `[owner]` prefix when attribution is present and the current format when absent; (c) HTML gap items render the owner when present; (d) the compact payload carries `gap_targets` (design D5; QEX-FR-002).
- [x] 4.4 Add a schema validation test: quality JSON containing `gap_targets` validates against the embedded quality JSON schema; quality JSON without it (Go-native shape) also still validates (QEX-FR-002).
- [x] 4.5 Extend `internal/protocol/testdata/fake_analyzer/main.go` with a flag-gated `--multi-target-mapping` option whose `test_mapping` response emits one test whose mappings reference two targets (each with unasserted effects in `analyze`), and add a session-level test in `internal/adapter` that runs the full protocol path with that flag and asserts deterministic gap order and correct per-gap labels across repeated sessions. Must not alter the default four-mapping fixtures (existing count assertions stay green). The session-level test MUST carry the subprocess isolation guards (TC-011): skip via `testing.Short()` for the standard suite, skip when `GAZE_COVERAGE_RUN` is non-empty (nested-coverage recursion guard), and use `t.TempDir()` for any filesystem state (QEX-FR-001, QEX-FR-002).
- [x] 4.6 Add resilience and escaping tests for the amended spec scenarios: (a) a fixture with duplicate effect IDs across two functions and a gap whose effect ID has no index entry asserts the first-wins join stays deterministic and renderers fall back to the report target without panicking; (b) a report with `len(gap_targets) != len(gaps)` renders per-gap owners only at valid indices and report-target labels elsewhere, without panicking; (c) a gap owner containing markdown/HTML-significant characters (`|`, newlines, `<`) is escaped on every surface exactly like existing target labels (QEX-FR-002).

## 5. Documentation

- [x] 5.1 Update `docs/reference/json-schemas.md`: add the `gap_targets` row to the quality `ContractCoverage` field table (optional, parallel to `gaps`, external-analyzer path only) and extend the example JSON snippet.
- [x] 5.2 Update `docs/reference/cli/quality.md`: document that gap rows name the owning function for multi-target tests in external-analyzer mode, and that output is deterministic across runs on identical input.
- [x] 5.3 Update `AGENTS.md` Recent Changes with a summary of this change.
- [x] 5.4 File a documentation issue in `unbound-force/website` describing the deterministic external-analyzer quality output and per-gap function attribution (Website Documentation Gate — user-facing output change). Record the issue number in the PR description.

## 6. Verification

- [x] 6.1 CI parity (derive from `.github/workflows/test.yml`): `go build ./cmd/gaze`, `go test -race -count=1 -short ./...`, and `golangci-lint run` all pass.
- [x] 6.2 Verify the Go-native path is functionally untouched: `git diff` shows no changes to `internal/quality/quality.go` and `internal/quality/coverage.go` (metric computation). Shared renderer files (`internal/quality/report.go`, `html.go`, `quality.html.tmpl`) may change in their fallback-preserving form — the verification is functional equivalence, not zero file changes: Go-native golden/text tests pass unmodified because `GapTargets` stays nil on that path and every renderer falls back.
- [x] 6.3 Constitution alignment (Gaze project constitution `.specify/memory/constitution.md` v1.4.0): Accuracy (byte-identical JSON across runs — verified by 4.1/4.5), Minimal Assumptions (additive optional `gap_targets` field, protocol shape unchanged, Go-native output untouched — verified by 4.4/6.2), Actionable Output (each gap row names its owning function, metrics comparable across runs — verified by 4.1–4.3), Testability (pure-function determinism tests, no external services — verified by 4.1–4.4).
- [x] 6.4 Check new/modified functions in `internal/adapter/quality.go` and renderer helpers stay within CRAP thresholds (if gaze is available: `gaze crap -- ./internal/adapter/ ./internal/aireport/ ./internal/quality/`).
- [x] 6.5 Coverage ratchet (Constitution Principle IV): assert ≥90% line coverage on the new/changed code (`internal/adapter/quality.go` plus the renderer helpers in `internal/quality/report.go`, `internal/quality/html.go`, `internal/aireport/render_markdown.go`, `internal/aireport/compact.go`), evidenced by `go tool cover -func` output recorded in the PR (precedent: baseline-absolute-path-compat); CRAPload MUST NOT regress versus the merge-base summary — regression is test failure. Tests are sequenced after implementation here because phases 1–3 pre-date this ratchet on this branch; the ratchet plus the Step 6 code review are the enforceable gates.
