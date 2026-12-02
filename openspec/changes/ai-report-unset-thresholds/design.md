# Design: Report-only when the reusable AI-report workflow's thresholds are unset

## Context

GitHub Actions evaluates `${{ inputs.<name> }}` for an unset `workflow_call` input of `type: number`, with no `default`, to `0`. The step's env therefore always holds a number. The shell guards `[ -n "$X" ]` can't tell "unset" from "0", but the workflow's own comment and the docs promise that `0` is live and unset is report-only.

## Decisions

### Sentinel default `-1`, keep `type: number`

Every threshold Gaze accepts is zero or more, so no valid threshold is negative. `default: -1` makes "unset" a value that can't collide with a real one. Keeping `type: number` means callers' existing numeric values, and the input type that `ci_workflow_test.go` pins, don't change.

Rejected: switching to `type: string` with `default: ""`. It would also work, but it changes the published input type, and it accepts non-numeric strings that only fail later inside `gaze`.

### Guard: any negative value means unset

The guard is a `case` on the value: `-*` or empty is skipped, anything else becomes the flag. This treats every negative value as unset rather than only `-1`, so a caller who writes `-1` explicitly to switch one threshold off gets what they meant. `case` avoids `[ "$X" -ge 0 ]`, which prints an error for a non-integer. The empty-string branch keeps a direct `bash` run (or a future runner that passes empty) report-only too.

### Test executes the real script

The existing tests pin substrings of the step's `run:` text, and that's how the wrong comment survived. The new test extracts the `Run gaze AI report` step's script and runs it with `bash`, with a stub `gaze` first on `PATH` that records its arguments. It checks the recorded flags for these cases:
- the defaults (`-1`): no threshold flags;
- `0`: a flag with value 0;
- positive values: those values;
- an empty string: no flags.

This follows the `TestCIWorkflow_CIOKTruthTable` precedent, which runs `ci-ok`'s script.

## Risks

- A caller relying on the accidental `0` thresholds to fail CI loses that. Such a run fails on nearly every project, so no working caller depends on it.
