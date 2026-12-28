---
topic: github-actions
tier: draft
compiled_at: 2026-12-27T23:14:36Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - github-actions-20261101T155927-jay-flowers
  - github-actions-20261112T205557-jay-flowers
  - github-actions-20261202T205614-jay-flowers
---

# github-actions

## Workflow annotations

GitHub Actions parses workflow commands such as `::error::`, `::notice::`, and `::warning::` from a step's stdout only; redirecting them to stderr with `>&2` leaves the messages in the raw logs but drops the annotations from the PR and check-run UI. [github-actions-20261101T155927-jay-flowers]

In CI validation scripts, use plain `printf` to emit workflow commands to stdout and reserve stderr for ordinary usage messages and terminal diagnostics. [github-actions-20261101T155927-jay-flowers] The `gaze validate-workflow-floor` gate was corrected to send `::error::` and `::notice::` lines to stdout while keeping malformed-tag and usage errors on stderr. [github-actions-20261101T155927-jay-flowers]

## Concurrency and cancellation

At the workflow level, `github.event_name` is available in the `concurrency` block, and `cancel-in-progress` is evaluated for the incoming run. [github-actions-20261112T205557-jay-flowers] Within the same concurrency group, `cancel-in-progress: ${{ github.event_name == 'workflow_dispatch' }}` lets a manually dispatched run cancel an in-flight scheduled run, while an incoming scheduled run queues behind an in-flight dispatch without cancelling it. [github-actions-20261112T205557-jay-flowers]

Only one run can be pending per group, so a newer pending run replaces the older one. [github-actions-20261112T205557-jay-flowers] A pending run starts when the in-flight run completes without re-evaluating whether it is still fresh. [github-actions-20261112T205557-jay-flowers]

## Optional numeric inputs in reusable workflows

An omitted `workflow_call` input declared as `type: number` without an explicit `default` evaluates to `0`, not an empty string. [github-actions-20261202T205614-jay-flowers] A shell guard such as `[ -n "$X" ]` therefore cannot distinguish omission from an explicit `0` and can silently activate a zero threshold for callers that intended report-only behavior. [github-actions-20261202T205614-jay-flowers]

Set `default: -1` and use a shell `case` guard to treat negative or empty values as unset while preserving an explicit `0`. [github-actions-20261202T205614-jay-flowers] Keep `type: number` so non-numeric values are rejected at the input boundary. [github-actions-20261202T205614-jay-flowers] Test the guard by executing the real step script against a stub binary; a substring check on the `run:` text can pass by matching a comment rather than verifying behavior. [github-actions-20261202T205614-jay-flowers]
