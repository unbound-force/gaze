---
topic: quality-external-analyzer
tier: draft
compiled_at: 2026-12-14T07:36:19Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - quality-external-analyzer-20260831T221230-jay-flowers
  - quality-external-analyzer-20260831T221244-jay-flowers
  - quality-external-analyzer-20260831T221253-jay-flowers
  - quality-external-analyzer-20260831T221259-jay-flowers
---

# quality-external-analyzer

## External analyzer integration tests

Exercise the JSON-RPC happy path through `runQuality` with `format: "json"`, then parse the resulting JSON and check `quality_summary`, not `summary`. [quality-external-analyzer-20260831T221230-jay-flowers] The key is defined by `qualityOutput` in `internal/quality/report.go`. [quality-external-analyzer-20260831T221230-jay-flowers]

The fixture at `internal/protocol/testdata/fake_analyzer/main.go` returns exactly one `test_mapping` record: `test_multiply` maps to `multiply:ReturnValue` with confidence 80 and `target_package` set to `math_utils`. [quality-external-analyzer-20260831T221230-jay-flowers] Expect 100% contract coverage when `multiply` has one contractual `ReturnValue` effect. [quality-external-analyzer-20260831T221230-jay-flowers] The temporary `moduleDir` needs only a `go.mod` file, not Go source files, because the external analyzer supplies the analysis data. [quality-external-analyzer-20260831T221230-jay-flowers]

## Fetching mappings and handling failures

When adding a standalone exported function such as `FetchTestMappings` alongside `ExternalContractCoverageProvider.fetchTestMappings`, cover the new function directly, exercise the happy path in an integration test, and test the CLI's graceful-degradation handlers. [quality-external-analyzer-20260831T221244-jay-flowers]

`FetchTestMappings` returns the error on failure without writing a warning to stderr; the caller is responsible for graceful degradation and decides how to surface the error. [quality-external-analyzer-20260831T221253-jay-flowers] Document that contract in GoDoc rather than promising nil mappings and a nil error: graceful degradation is caller behavior, not the helper's return contract. [quality-external-analyzer-20260831T221253-jay-flowers] Keeping logging at the call site follows the adapter's `callAndUnmarshal` pattern and prevents duplicate warnings. [quality-external-analyzer-20260831T221253-jay-flowers]

Unit-test `handleQualityNoTestMapping` and `handleQualityTestMappingError` directly with a synthetic `qualityParams` struct and `&adapter.Providers{AnalyzerName: "test-analyzer"}`. [quality-external-analyzer-20260831T221244-jay-flowers] `AnalyzerName` is sufficient for the stderr warnings, so these tests need neither a subprocess nor a fake analyzer binary. [quality-external-analyzer-20260831T221244-jay-flowers]

## Side-effect lookup tests

In `internal/adapter/contract.go`, the signature is `findSideEffectID(effects []taxonomy.SideEffect, sideEffectType string) string`. [quality-external-analyzer-20260831T221259-jay-flowers] Use `string` for the effect-type field in table-driven tests in `contract_internal_test.go`, even though `taxonomy.SideEffect.Type` is a `taxonomy.SideEffectType`. [quality-external-analyzer-20260831T221259-jay-flowers] The helper accepts a plain string so callers can pass protocol-layer values without converting them. [quality-external-analyzer-20260831T221259-jay-flowers]
