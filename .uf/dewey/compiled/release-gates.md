---
topic: release-gates
tier: draft
compiled_at: 2026-12-27T23:16:29Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - release-gates-20261101T155926-jay-flowers
  - release-gates-20261101T155929-jay-flowers
  - release-gates-20261101T164347-jay-flowers
  - release-gates-20261101T164350-jay-flowers
  - ci-cd-20261115T013658-jay-flowers
  - ci-documentation-20261113T182105-jay-flowers
  - ci-workflow-20261125T011123-jay-flowers
  - ci-workflows-20261124T211804-jay-flowers
  - gatekeeping-20261102T194029-jay-flowers
  - release-gates-20261113T182103-jay-flowers
---

# release-gates

## Bound version components before comparing tags

Bash `(( ))` arithmetic uses signed 64-bit precision, but a grammar such as `^v[0-9]+\.[0-9]+\.[0-9]+$` admits components at or above 2^63 that can wrap or trigger an expression error under `set -e` [release-gates-20261101T155926-jay-flowers]. Bound each component in the grammar itself, for example with `(0|[1-9][0-9]{0,8})`, so every accepted tag can be compared safely, or document what prevents out-of-range inputs from passing downstream [release-gates-20261101T155926-jay-flowers].

In gaze's `validate-workflow-floor.sh`, the observed overflow cases exited nonzero, but that behavior was incidental: the at-floor and above-floor branches could still accept a wrapped tag if the floor-tag checks succeeded [release-gates-20261101T155926-jay-flowers].

## Test that the gate cannot silently skip the current repository

A silent success exit can be legitimate for legacy trees without a governance constant such as gaze's `minWorkflowTag`, but a moved or renamed declaration or a stale extraction regex can make a gate exit green indefinitely without enforcing anything [release-gates-20261101T155929-jay-flowers]. Before running the synthetic-repository exit-status matrix, assert that exactly one declaration matches the gate's extraction grammar, that its value parses canonically, and that the companion files exist [release-gates-20261101T155929-jay-flowers]. An independent Go test in `ci_test.go` can also pin the floor value [release-gates-20261101T155929-jay-flowers].

Repository invariant checks alone do not prove the gate is active: if the test's copy of the extraction grammar is updated but the validator's copy is not, CI can stay green while the validator silently skips [release-gates-20261101T164347-jay-flowers]. Add a canary that invokes the actual gate against the real repository with an input guaranteed to take a non-skip branch, and assert that branch's exit status [release-gates-20261101T164347-jay-flowers]. For gaze's `validate-workflow-floor.sh`, invoke it with `-- v0.0.1 <repo-root>` and assert exit `1`: the input is below any floor the repository can carry, so it fails before any tag-dependent branch, whereas a stale extraction regex would take the legacy skip and exit `0` [release-gates-20261101T164347-jay-flowers].

When a reusable workflow's input default must exactly equal the release tag, validate the tag against its grammar first: a noncanonical default cannot equal a valid tag, so the gate fails closed with exit `2` for an unparsable or zero default and exit `1` for a mismatch [release-gates-20261113T182103-jay-flowers]. The repository-invariant test only needs to prove that the default is parsable: invoke the gate with a valid tag that cannot match and assert exit `1`, rather than duplicating the tag grammar in the test [release-gates-20261113T182103-jay-flowers]. Gaze PR #335 uses this pattern in `validate-ai-report-default.sh` and `test-validate-ai-report-default.sh`; the test comment's phrase “in canonical tag form” overstates what the probe proves, but does not weaken the gate [release-gates-20261113T182103-jay-flowers].

## Document the Bash version required for local CI parity

Scripts that use `mapfile` can pass on GitHub's Ubuntu runners with Bash 5.x but fail on macOS under `/bin/bash` 3.2 with exit `127` and `command not found` [release-gates-20261101T164350-jay-flowers]. When contributors are expected to run the same scripts locally as CI, state the minimum Bash version in the script header or contributing docs [release-gates-20261101T164350-jay-flowers]. In gaze, `validate-workflow-floor.sh`, `test-validate-workflow-floor.sh`, and `validate-module-major.sh` all require Bash 4 or newer; a one-line header note in each script can make that requirement explicit and direct macOS contributors to Homebrew Bash [release-gates-20261101T164350-jay-flowers].

## Guard post-release verification against stale release selection

A `workflow_run` completion trigger cannot read the triggering run's `workflow_dispatch` inputs, so resolving the target as the latest GitHub release at execution time can verify the wrong tag [ci-cd-20261115T013658-jay-flowers]. With a queued concurrency group (`cancel-in-progress: false`) or a rerun of an older Release run, the verifier can silently recheck the newest release and report a false pass for the intended tag [ci-cd-20261115T013658-jay-flowers]. As a freshness guard, require the resolved release's publication or creation timestamp to be newer than `github.event.workflow_run.created_at`, and fail with a diagnostic if it is not [ci-cd-20261115T013658-jay-flowers].

## Test transitive skips and require an aggregate CI check

When job B inherits its skip by declaring `needs` on gated job A, assert that dependency edge as well as A's `if:` condition [ci-workflow-20261125T011123-jay-flowers]. If an advisory-job allowlist exempts B from direct gate assertions without pinning `needs: A`, removing the edge can make B run on gated PRs, consume secrets, and fail because the skipped producer never created its artifacts [ci-workflow-20261125T011123-jay-flowers].

Skipped matrix legs never report their individual check names, so requiring those names in branch protection hard-blocks intentionally skipped PRs, such as learnings-only changes [ci-workflows-20261124T211804-jay-flowers]. Require a single aggregate job instead: for example, `CI OK` depends on the gated jobs, runs with `if: ${{ !cancelled() }}`, and uses a jq predicate that fails on any failure or cancellation and accepts success or skipped results [ci-workflows-20261124T211804-jay-flowers]. Make the out-of-repo branch-protection switch before enabling the skips, save the prior required-checks JSON, provide a rollback command, and record the prerequisite in durable in-repo docs rather than only in an archived design runbook [ci-workflows-20261124T211804-jay-flowers]. Skipping or reverting that switch hard-blocks intentionally skipped PRs [ci-workflows-20261124T211804-jay-flowers].

## Document gate changes and verify their authorization

Adding a release gate requires a documentation sweep, not just a workflow edit: for CI/CD-only changes in gaze, update both the `AGENTS.md` CI/CD section that lists release gates and preflight dependencies and its Recent Changes entry [ci-documentation-20261113T182105-jay-flowers]. Updating only Recent Changes leaves the runbook wrong about which gates are unskippable; in gaze PR #335, the `release.yml` header said “Three local gates” while `AGENTS.md` still said “Two local gates,” giving operators contradictory information when diagnosing a blocked release [ci-documentation-20261113T182105-jay-flowers].

Before flagging a gate change as tampering, verify three markers: the authorizing functional requirement names the exact gate, the change log records the change, and the remaining gates are explicitly affirmed unchanged [gatekeeping-20261102T194029-jay-flowers]. In PR 314, spec 040 FR-024 named the File Sync Invariants row and `TestEmbeddedPromptMatchesScaffold` for removal, while FR-029/T049 scoped the zero-result gate to CRAP-selected runs [gatekeeping-20261102T194029-jay-flowers]. `AGENTS.md` Recent Changes named every removal; SC-011 affirmed that no gate value changed, the dogfood thresholds of 38/6/8 were restated, and no `.github/workflows` files appeared in the diff [gatekeeping-20261102T194029-jay-flowers]. The removal of a CI-enforced invariant test was itself a specified deliverable backed by a human-answered clarification, and every untouched gate stayed byte-identical [gatekeeping-20261102T194029-jay-flowers].
