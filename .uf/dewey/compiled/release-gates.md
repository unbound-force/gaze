---
topic: release-gates
tier: draft
compiled_at: 2026-12-14T07:36:36Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - release-gates-20261101T155926-jay-flowers
  - release-gates-20261101T155929-jay-flowers
  - release-gates-20261101T164347-jay-flowers
  - release-gates-20261101T164350-jay-flowers
---

# release-gates

## Bound version components before comparing tags

Bash `(( ))` arithmetic uses signed 64-bit precision, but a grammar such as `^v[0-9]+\.[0-9]+\.[0-9]+$` admits components at or above 2^63 that can wrap or trigger an expression error under `set -e` [release-gates-20261101T155926-jay-flowers]. Bound each component in the grammar itself, for example with `(0|[1-9][0-9]{0,8})`, so every accepted tag can be compared safely, or document what prevents out-of-range inputs from passing downstream [release-gates-20261101T155926-jay-flowers].

In gaze's `validate-workflow-floor.sh`, the observed overflow cases exited nonzero, but that behavior was incidental: the at-floor and above-floor branches could still accept a wrapped tag if the floor-tag checks succeeded [release-gates-20261101T155926-jay-flowers].

## Test that the gate cannot silently skip the current repository

A silent success exit can be legitimate for legacy trees without a governance constant such as gaze's `minWorkflowTag`, but a moved or renamed declaration or a stale extraction regex can make a gate exit green indefinitely without enforcing anything [release-gates-20261101T155929-jay-flowers]. Before running the synthetic-repository exit-status matrix, assert that exactly one declaration matches the gate's extraction grammar, that its value parses canonically, and that the companion files exist [release-gates-20261101T155929-jay-flowers]. An independent Go test in `ci_test.go` can also pin the floor value [release-gates-20261101T155929-jay-flowers].

Repository invariant checks alone do not prove the gate is active: if the test's copy of the extraction grammar is updated but the validator's copy is not, CI can stay green while the validator silently skips [release-gates-20261101T164347-jay-flowers]. Add a canary that invokes the actual gate against the real repository with an input guaranteed to take a non-skip branch, and assert that branch's exit status [release-gates-20261101T164347-jay-flowers]. For gaze's `validate-workflow-floor.sh`, invoke it with `-- v0.0.1 <repo-root>` and assert exit `1`: the input is below any floor the repository can carry, so it fails before any tag-dependent branch, whereas a stale extraction regex would take the legacy skip and exit `0` [release-gates-20261101T164347-jay-flowers].

## Document the Bash version required for local CI parity

Scripts that use `mapfile` can pass on GitHub's Ubuntu runners with Bash 5.x but fail on macOS under `/bin/bash` 3.2 with exit `127` and `command not found` [release-gates-20261101T164350-jay-flowers]. When contributors are expected to run the same scripts locally as CI, state the minimum Bash version in the script header or contributing docs [release-gates-20261101T164350-jay-flowers]. In gaze, `validate-workflow-floor.sh`, `test-validate-workflow-floor.sh`, and `validate-module-major.sh` all require Bash 4 or newer; a one-line header note in each script can make that requirement explicit and direct macOS contributors to Homebrew Bash [release-gates-20261101T164350-jay-flowers].
