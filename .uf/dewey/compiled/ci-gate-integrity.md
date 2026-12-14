---
topic: ci-gate-integrity
tier: draft
compiled_at: 2026-12-14T07:32:19Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - ci-gate-integrity-20260616T220941-jay-flowers
  - ci-gate-integrity-20260616T220946-jay-flowers
  - ci-gate-integrity-20260616T220950-jay-flowers
  - ci-gate-integrity-20261101T174906-jay-flowers
---

# ci-gate-integrity

## Fail closed when analysis produces no data

In `gaze`, an explicitly set threshold (`cmd.Flags().Changed() == true`) must exit non-zero if the metric is unavailable or if zero functions or branches were analyzed [ci-gate-integrity-20261101T174906-jay-flowers]. A computed zero is a value to evaluate; an unavailable metric or an empty analysis must never be treated as a pass [ci-gate-integrity-20260616T220950-jay-flowers, ci-gate-integrity-20261101T174906-jay-flowers].

Make both failure cases explicit acceptance criteria for new gates, including the proposed `--min-branch-coverage` flag in issue #271 [ci-gate-integrity-20261101T174906-jay-flowers]. Follow `EvaluateThresholds` for the nil-actual failure and `runCrap` and `aireport.Run` for zero-result failures [ci-gate-integrity-20261101T174906-jay-flowers].

## Preserve the difference between unavailable and zero

The `gaze crap` command already exposed `crap.Summary.GazeCRAPload` as `*int`, but the report pipeline converted it to `int` at the boundary, discarding the distinction between nil (unavailable) and zero (computed) [ci-gate-integrity-20260616T220950-jay-flowers]. Preserve `*int` end to end through `crapStepResult`, `ReportSummary`, `compactSummary`, and `ThresholdResult.Actual`; a conversion to `int` at any intermediate boundary loses the nil signal [ci-gate-integrity-20260616T220950-jay-flowers].

## Audit type changes and review the representation

Before changing a field type, search the entire codebase for struct literals containing the field name, not just its definition, and check compact serialization structs and test fixtures [ci-gate-integrity-20260616T220941-jay-flowers]. The `GazeCRAPload` change affected `threshold_test.go`, `pipeline_internal_test.go`, `payload_test.go`, `compact_test.go`, and `main_test.go`, and spec review caught the omission in `compact.go` before implementation [ci-gate-integrity-20260616T220941-jay-flowers].

Specify how a failure is represented, not just what it reports: the spec called for a FAIL result named `GazeCRAPload unavailable` without explaining how `ThresholdResult.Actual` could hold an unavailable value [ci-gate-integrity-20260616T220946-jay-flowers]. Four of five reviewers independently identified the need for `ThresholdResult.Actual` to become `*int`, a strong signal that the spec had a design gap [ci-gate-integrity-20260616T220946-jay-flowers]. The review added about two minutes and resolved the gap before implementers had to make an ad hoc design decision [ci-gate-integrity-20260616T220946-jay-flowers].
