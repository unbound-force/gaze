---
topic: test-conventions
tier: draft
compiled_at: 2026-12-14T07:39:54Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - test-conventions-20261110T020111-jay-flowers
  - test-conventions-20261110T020114-jay-flowers
  - test-conventions-20261110T020116-jay-flowers
  - test-conventions-20261110T020118-jay-flowers
---

# test-conventions

## Pin documented environment-variable names in behavior tests

When an environment-variable name is a documented external contract, use the literal name in tests that verify guard behavior rather than reading it from the production constant [test-conventions-20261110T020111-jay-flowers, test-conventions-20261110T020118-jay-flowers]. The literal makes an accidental rename fail the test; a test that uses the constant follows the rename and can pass even though documented workflows and existing caller guards break [test-conventions-20261110T020111-jay-flowers, test-conventions-20261110T020118-jay-flowers].

In Gaze, `GAZE_COVERAGE_RUN` is documented in `AGENTS.md`, `README.md`, and the `crap`, `report`, and `self-check` CLI reference pages [test-conventions-20261110T020118-jay-flowers]. Keep that name literal in `os.Getenv` and `t.Setenv` calls that verify the contract, even in package `goprovider`, where the unexported `coverageRunEnv` constant is in scope [test-conventions-20261110T020118-jay-flowers]. This follows Constitution IV: test observable behavior rather than implementation details [test-conventions-20261110T020116-jay-flowers, test-conventions-20261110T020118-jay-flowers]. External Go test packages cannot access the unexported constant, and exporting it just for tests would expand the public API beyond the change record’s declared capabilities [test-conventions-20261110T020114-jay-flowers].

## Extract repeated skip guards at the recorded threshold

Gaze’s `AGENTS.md` prescribes the literal skip idiom used across tests in `cmd/gaze`, `internal/aireport`, and `internal/provider/goprovider` [test-conventions-20261110T020111-jay-flowers, test-conventions-20261110T020116-jay-flowers]. Below the recorded threshold, treat this short guard like an inline `testing.Short()` check: the DRY rule in `default.md` (`CS-004`) does not by itself require extraction [test-conventions-20261110T020116-jay-flowers]. The PR #326 review accepted deferring extraction until a sixth skip-guard site [test-conventions-20261110T020114-jay-flowers, test-conventions-20261110T020116-jay-flowers].

At the sixth skip-guard site, centralize the repeated guards by exporting `goprovider.CoverageRunEnv` or extracting a shared skip helper, and update the idiom in `AGENTS.md` and `docs/architecture/contributing.md` in the same change [test-conventions-20261110T020116-jay-flowers]. Keep the literal in the behavior tests that independently verify the documented name [test-conventions-20261110T020111-jay-flowers].

## Enforce the invariant in production

Gaze’s `generateCoverProfile` rejects nested coverage generation with `ErrNestedCoverageRun`, so a missing or mistyped test skip causes a bounded, visible failure at the first nested attempt rather than unbounded recursion [test-conventions-20261110T020114-jay-flowers].
