---
topic: crapload-di-coverage
tier: draft
compiled_at: 2026-12-14T07:33:25Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - crapload-di-coverage-20260702T081517-yvonne-devlin
  - crapload-di-coverage-20260702T081523-yvonne-devlin
  - crapload-di-coverage-20260703T151625-yvonne-devlin
  - crapload-di-coverage-20260703T151632-yvonne-devlin
---

# crapload-di-coverage

## Why short-mode coverage matters

`gaze crap` generates the coverage data for CRAPload by running `go test -short -coverprofile=<tmpfile>`. [crapload-di-coverage-20260702T081523-yvonne-devlin] Tests that skip when `testing.Short()` is true contribute no coverage to that calculation, so adding those tests will not reduce CRAPload. [crapload-di-coverage-20260702T081523-yvonne-devlin]

For orchestration functions that call heavy I/O operations such as `packages.Load` or `analysis.LoadAndAnalyze`, inject those dependencies so tests can use synthetic data and run in short mode. [crapload-di-coverage-20260702T081523-yvonne-devlin] The `pipelineStepFuncs` pattern in `internal/aireport/runner.go` demonstrates this approach. [crapload-di-coverage-20260702T081523-yvonne-devlin] Adding dependency injection to four orchestration functions and direct fixture tests for two leaf functions reduced CRAPload from 38 to 32, meeting the six-function reduction target. [crapload-di-coverage-20260702T081523-yvonne-devlin]

## Dependency injection and signature changes

Go permits only one variadic parameter, so when adding variadic dependencies to a function that already has one, move the existing variadic input into the dependency struct. [crapload-di-coverage-20260702T081517-yvonne-devlin] In `crapload-di-coverage-pr1a`, `analyzePackageCoverage` already accepted `aiMapperFn ...quality.AIMapperFunc`, so the change moved `aiMapperFn` to a regular field on `contractCoverageDeps` and updated `BuildContractCoverageFunc` to pass it through the struct. [crapload-di-coverage-20260702T081517-yvonne-devlin]

When step functions gain variadic dependencies, update the function types stored in `pipelineStepFuncs` and the signatures of test fake closures to match. [crapload-di-coverage-20260702T081517-yvonne-devlin] Five spec reviewers independently flagged this signature cascade as ambiguous, so spell out all affected signatures in the change spec. [crapload-di-coverage-20260702T081517-yvonne-devlin]

## Recognize structural coverage limits in SSA analysis

Phase 1b of issue #166 found that `isPointerArgStore` in `internal/analysis/mutation.go` checks six patterns: direct tracing to the parameter, an `UnOp` dereference, direct `FieldAddr`, `FieldAddr` with `UnOp`, direct `IndexAddr`, and `IndexAddr` with `UnOp`. [crapload-di-coverage-20260703T151625-yvonne-devlin] The first check, `tracesToParam(addr, param)`, already follows `FieldAddr`, `IndexAddr`, and `UnOp` chains, so it catches the real SSA patterns emitted by the Go compiler before the later defensive branches can run. [crapload-di-coverage-20260703T151625-yvonne-devlin]

Line coverage for `isPointerArgStore` therefore caps at 50% with real Go source fixtures; adding more fixtures cannot exercise those branches. [crapload-di-coverage-20260703T151625-yvonne-devlin] Improving coverage requires a Phase 2 structural change: remove the unreachable branches or separate value-chain traversal from type checking. [crapload-di-coverage-20260703T151625-yvonne-devlin]

## Test Bubble Tea updates directly

Treat a Bubble Tea model’s `Update` method as a pure function: construct the model, send a message, and assert on the returned model’s observable state. [crapload-di-coverage-20260703T151632-yvonne-devlin] Go functions are not comparable, so to test a returned `tea.Cmd`, execute `cmd()` and check the resulting message type, such as `tea.QuitMsg`. [crapload-di-coverage-20260703T151632-yvonne-devlin]

Five subtests gave `analyzeModel.Update` 100% line coverage: initialization and resize via `WindowSizeMsg`, quit and help via `KeyMsg`, and passthrough of an unhandled message. [crapload-di-coverage-20260703T151632-yvonne-devlin] To satisfy `errcheck`, use the two-value assertion `model, ok := result.(analyzeModel)` and an explicit `if !ok` check. [crapload-di-coverage-20260703T151632-yvonne-devlin] The test file’s `TestMain` already calls `lipgloss.DefaultRenderer().SetColorProfile(termenv.Ascii)` to keep rendering deterministic across environments. [crapload-di-coverage-20260703T151632-yvonne-devlin]
