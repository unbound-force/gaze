---
topic: quality-external-analyzer
tier: draft
compiled_at: 2026-12-27T23:15:53Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - quality-external-analyzer-20260831T221230-jay-flowers
  - quality-external-analyzer-20260831T221244-jay-flowers
  - quality-external-analyzer-20260831T221253-jay-flowers
  - quality-external-analyzer-20260831T221259-jay-flowers
  - coupling-20261201T042733-jay-flowers
  - external-analyzer-20261101T183823-jay-flowers
  - external-analyzer-20261125T051600-jay-flowers
  - external-analyzer-filtering-20260928T223215-jay-flowers
  - external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers
  - external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers-2
  - external-analyzer-quality-gap-order-is-n-20261201T152526-jay-flowers
  - fix-assertion-detection-confidence-20260902T191421-jay-flowers
  - fix-assertion-detection-confidence-20260902T191429-jay-flowers
  - go-testing-20261207T061509-jay-flowers
---

# quality-external-analyzer

## External analyzer integration tests

Exercise the JSON-RPC happy path through `runQuality` with `format: "json"`, then parse the resulting JSON and check `quality_summary`, not `summary`. [quality-external-analyzer-20260831T221230-jay-flowers] The key is defined by `qualityOutput` in `internal/quality/report.go`. [quality-external-analyzer-20260831T221230-jay-flowers]

The fixture at `internal/protocol/testdata/fake_analyzer/main.go` now returns three `test_mapping` records instead of one. [fix-assertion-detection-confidence-20260902T191429-jay-flowers] Expect 100% contract coverage when `multiply` has one contractual `ReturnValue` effect. [quality-external-analyzer-20260831T221230-jay-flowers] The temporary `moduleDir` needs only a `go.mod` file, not Go source files, because the external analyzer supplies the analysis data. [quality-external-analyzer-20260831T221230-jay-flowers]

Before extending the fake analyzer, search both the protocol and adapter test packages for assertions that depend on its responses. [fix-assertion-detection-confidence-20260902T191429-jay-flowers] The move from one to three mappings changed the expected count in `TestDiscoverAndTestMapping` in `client_test.go` and raised `divide` contract coverage from 0% to 100% in `TestContractCoverageProvider_WithTestMapping` in `adapter_test.go`, because the new mappings cover both `ReturnValue` and `ErrorReturn`. [fix-assertion-detection-confidence-20260902T191429-jay-flowers]

## Fetching mappings and handling failures

When adding a standalone exported function such as `FetchTestMappings` alongside `ExternalContractCoverageProvider.fetchTestMappings`, cover the new function directly, exercise the happy path in an integration test, and test the CLI's graceful-degradation handlers. [quality-external-analyzer-20260831T221244-jay-flowers]

`FetchTestMappings` returns the error on failure without writing a warning to stderr; the caller is responsible for graceful degradation and decides how to surface the error. [quality-external-analyzer-20260831T221253-jay-flowers] Document that contract in GoDoc rather than promising nil mappings and a nil error: graceful degradation is caller behavior, not the helper's return contract. [quality-external-analyzer-20260831T221253-jay-flowers] Keeping logging at the call site follows the adapter's `callAndUnmarshal` pattern and prevents duplicate warnings. [quality-external-analyzer-20260831T221253-jay-flowers]

Unit-test `handleQualityNoTestMapping` and `handleQualityTestMappingError` directly with a synthetic `qualityParams` struct and `&adapter.Providers{AnalyzerName: "test-analyzer"}`. [quality-external-analyzer-20260831T221244-jay-flowers] `AnalyzerName` is sufficient for the stderr warnings, so these tests need neither a subprocess nor a fake analyzer binary. [quality-external-analyzer-20260831T221244-jay-flowers]

## Side-effect lookup tests

In `internal/adapter/contract.go`, the signature is `findSideEffectID(effects []taxonomy.SideEffect, sideEffectType string) string`. [quality-external-analyzer-20260831T221259-jay-flowers] Use `string` for the effect-type field in table-driven tests in `contract_internal_test.go`, even though `taxonomy.SideEffect.Type` is a `taxonomy.SideEffectType`. [quality-external-analyzer-20260831T221259-jay-flowers] The helper accepts a plain string so callers can pass protocol-layer values without converting them. [quality-external-analyzer-20260831T221259-jay-flowers]

## CLI dispatch and pipeline boundaries

For a command that appears to ignore a flag, compare the dispatch gates in the sibling runners in `cmd/gaze/main.go` before changing shared plumbing, and use function names rather than issue line numbers to locate the gates. [external-analyzer-20261101T183823-jay-flowers] PR #281 (decision D7 in `openspec/changes/quality-classification-counts/design.md`) made `runCrap` and `runQuality` use `analyzerFlag != "" || languageFlag != ""`, matching `runDocscan`, but left `runReport` checking only `analyzerFlag` at both the module-root resolution and external dispatch gates, making `--language` alone inert there (issue #282). [external-analyzer-20261101T183823-jay-flowers] Language-only discovery already works through `initExternalSession` and `adapter.Discover`, so parity requires widening both gates rather than adding discovery wiring. [external-analyzer-20261101T183823-jay-flowers]

Use one hermetic sentinel test per command: run from `t.TempDir()` with `languageFlag` set to `"zz-nodiscover-test-language"`, and assert that the error contains `"no analyzer found for language"` but not `"finding module root"`. [external-analyzer-20261125T051600-jay-flowers] The negative check catches a regression in `resolveReportModuleDir`; the positive check catches missing external wiring in `applyReportAnalyzeFunc`, which would otherwise fall back to the Go-native default. [external-analyzer-20261125T051600-jay-flowers] For report-family commands, use format `"json"`: `buildReportAdapter` returns nil for non-text formats, so the AI adapter cannot fail before analyzer discovery. [external-analyzer-20261125T051600-jay-flowers] Before widening a gate that precedes an injected test seam, search for tests that set the newly honored flag; no report test with an injected `analyzeFunc` sets `languageFlag`, so the external gate can remain ahead of the seam in `applyReportAnalyzeFunc`. [external-analyzer-20261125T051600-jay-flowers] The same sentinel pattern remains to be applied to `gaze analyze` and its `--language` dispatch, deferred under quality-classification-counts D12. [external-analyzer-20261125T051600-jay-flowers]

For external `AssertionDetectionConfidence` changes (issue #251), use `buildExternalQualityReports` in `cmd/gaze/main.go`, not `runQualityStep` in `internal/aireport/runner_steps.go`: `gaze quality --analyzer` bypasses `quality.Assess` and constructs `QualityReport` entries directly. [fix-assertion-detection-confidence-20260902T191421-jay-flowers] The standard `runProductionPipeline` uses `goprovider`; `runReport` takes the external path through the `opts.AnalyzeFunc` override, bypassing the standard CRAP, quality, classify, and docscan steps. [fix-assertion-detection-confidence-20260902T191421-jay-flowers, external-analyzer-20261101T183823-jay-flowers]

## Deterministic quality gaps and ownership

In `internal/adapter/quality.go`, sort distinct target keys by package and function before assembling the unioned effect list, then preserve analysis-result order within each target. [external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers] Iterating `targetSet` directly gives nondeterministic gap order; sorting makes the gaps from `ComputeContractCoverage`, `GapHints`, and `AmbiguousEffects` byte-identical on identical input without changing effect membership or scores. [external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers]

While assembling the union, record the owning `funcKey` for each effect ID; if an ID occurs more than once, keep the first owner, which is the lexicographically first target in sorted traversal. [external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers-2] After `ComputeContractCoverage` returns, look up each `Gaps[i].ID` in that index and then in `targetByFunc` to populate `taxonomy.ContractCoverage.GapTargets`, so renderers can name the owner of each gap rather than use the report's first mapped target. [external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers-2]

Design D2 keeps the metadata join in the adapter rather than widening the return type of `quality.ComputeContractCoverage`, which is shared by `internal/adapter` and the Go-native quality path. [coupling-20261201T042733-jay-flowers] This preserves existing signatures and import edges, with predicted changes of zero in Ca, Ce, and instability. [coupling-20261201T042733-jay-flowers] The trade-off is a third lockstep slice: tests must pin the index alignment of `Gaps`, `GapHints`, and `GapTargets`. [coupling-20261201T042733-jay-flowers]

Review found the same bounds and nonempty-function guard, `i < len(GapTargets) && GapTargets[i].Function != ""`, in `internal/quality/report.go`, `internal/aireport/render_markdown.go`, and `internal/quality/html.go`. [external-analyzer-quality-gap-order-is-n-20261201T152526-jay-flowers] For the next renderer cleanup, centralize the guard and fallback on `taxonomy.ContractCoverage`, for example in a `GapOwner` method, rather than copying the check again. [external-analyzer-quality-gap-order-is-n-20261201T152526-jay-flowers]

## Filtering test files from external CRAP scoring

When an external analyzer instruments only source files, as with Python `--cov=src`, test functions have no coverage entries and default to 0% coverage, inflating CRAP scores, CRAPload, quadrant counts, and `add_tests` findings. [external-analyzer-filtering-20260928T223215-jay-flowers] In issue #284, tests accounted for 724 of 993 functions and 172 of 188 Q4 entries, and the run produced 174 phantom `add_tests` flags. [external-analyzer-filtering-20260928T223215-jay-flowers]

Filter test files at the adapter/provider layer using the analyzer's `discover` response and its `source_files` and `test_files` split, not in the language-neutral `crap.computeScores` engine. [external-analyzer-filtering-20260928T223215-jay-flowers] If `discover` is absent or fails, log a warning and leave the filter set nil so prior behavior is preserved. [external-analyzer-filtering-20260928T223215-jay-flowers] Go mode is unaffected because `-coverprofile` instruments `_test.go` files. [external-analyzer-filtering-20260928T223215-jay-flowers]

## End-to-end tests with mock providers

When `internal/provider/mockprovider` imports `internal/crap`, an internal-package test that imports the mocks creates an import cycle; use an external `crap_test` file instead, as in `internal/crap/join_collision_test.go` from PR #474. [go-testing-20261207T061509-jay-flowers] Call the public `crap.Analyze` entry point with `DefaultOptions` and injected mocks to test the full path and validate the mocks through a real consumer. [go-testing-20261207T061509-jay-flowers] External-package helpers such as `floatClose` cannot collide with internal-package test helpers, but they cannot be shared with those tests either. [go-testing-20261207T061509-jay-flowers]
