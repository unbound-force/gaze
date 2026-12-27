---
topic: release-verification
tier: draft
compiled_at: 2026-12-27T23:17:40Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - release-verification-20261101T185158-jay-flowers
  - release-verification-20261101T185204-jay-flowers
  - release-verification-20261101T185210-jay-flowers
  - ci-verification-20261115T013656-jay-flowers
  - ci-workflow-20261107T171518-jay-flowers
  - cross-repo-workflow-20260802T164545-jay-flowers
  - github-actions-20261112T204615-jay-flowers
  - release-engineering-20261101T185200-jay-flowers
  - release-engineering-20261101T185202-jay-flowers
  - release-pipeline-20261210T171510-jay-flowers
  - release-pipeline-20261215T174504-jay-flowers
  - release-verification-20261113T171501-jay-flowers
  - review-council-20261224T213358-jay-flowers
  - review-methodology-20261107T184424-jay-flowers
  - ssa-go127-degradation-20261214T074634-jay-flowers
  - ssa-go127-degradation-20261214T085632-jay-flowers
---

# release-verification

## Verify preconditions and published outcomes separately

Gaze’s pre-publication gates check tag format, tag major against the `go.mod` module path with `validate-module-major`, and tag consistency with the workflow floor using `validate-workflow-floor` [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers]. These gates validate repository state, and static workflow-configuration tests can check how the gates are wired, but neither verifies that users can install the published release through the public Go module proxy [release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers]. Gaze’s README documents the failure: early v2 tags passed the preflight gates but carried an incompatible module path, causing `go install github.com/unbound-force/gaze/v2/cmd/gaze@latest` to fail [release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers].

Once the Go module proxy has served a version, it will not serve different content for that version; if the published module path does not match the tag’s major version, correcting `go.mod` requires cutting a new tag rather than reusing the old one [release-engineering-20261101T185202-jay-flowers]. For Gaze’s verification work, CI/CD-only changes are exempt from the website documentation gate under `AGENTS.md`, but still require the spec-first workflow [release-engineering-20261101T185200-jay-flowers].

## Smoke-test the exact published tag

Install the exact published tag—not `@latest`—from `proxy.golang.org` using a temporary `GOBIN` and module cache to isolate the check [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185210-jay-flowers]. Run `go version -m` on the installed binary and assert that its embedded module path matches the expected path and its version matches the exact requested tag [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers]. Retry within a bounded window to allow for normal proxy propagation [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers].

Pin `GOPROXY=https://proxy.golang.org` and keep `GOSUMDB=sum.golang.org` when the check claims to verify public proxy availability [ci-verification-20261115T013656-jay-flowers]. The default `GOPROXY` setting, `https://proxy.golang.org,direct`, falls back to a direct VCS fetch on a proxy 404 or 410, so an install can succeed before the tag is available from the proxy [ci-verification-20261115T013656-jay-flowers]. If the fallback is intentional, describe the check in the spec and docs as verifying default-source installability, not proxy availability [ci-verification-20261115T013656-jay-flowers].

Keep the check read-only and run it only after publication or by manual dispatch, outside pre-merge CI and without changing the existing release gates [release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers]. Use static configuration tests for pre-publication gates that cannot run end to end, and a real install for post-publication availability [release-verification-20261101T185210-jay-flowers].

Put the PATH check and its actionable `::error::` annotation before the first invocation of the installed binary, and document why later lookups are safe [github-actions-20261112T204615-jay-flowers]. In `install-canary.yml`, a guard in `Verify installed module version` could not diagnose a missing binary because the earlier `Install gaze (release)` step already ran a bare `gaze --version` on the same PATH and stopped the job with exit 127 [github-actions-20261112T204615-jay-flowers].

## Review release-verification coverage

Before dismissing a proposed smoke test as redundant with preflight gates, ask the SRE review rubric’s question: “Is there a smoke test or post-release verification step?” [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers]. During triage of `unbound-force/gaze#297`, there were no `proxy.golang.org` references under `.github`, and the only `go install` of a released tag was a pinned tooling install in `reusable_gaze_ai_report.yml`, not a check of the newly published tag [release-verification-20261101T185210-jay-flowers]. Incidental use of an older release does not verify that the release just published is consumable [release-verification-20261101T185210-jay-flowers].

When Gaze’s `test.yml` switched its reusable AI-report call to always build from source, it stopped exercising the consumer-facing `Install gaze (release)` step and its `gaze --version` check [ci-workflow-20261107T171518-jay-flowers]. Without a compensating check, the release-install branch is tested only when consumers run it, and a future `gaze-version` default bump can ship unverified [ci-workflow-20261107T171518-jay-flowers]. Pair any such specialization with a scheduled or post-release canary that calls the workflow with default inputs and runs `gaze --version`, or add a post-publication proxy-install smoke test to cover installability [ci-workflow-20261107T171518-jay-flowers]. If coverage is deferred, record the accepted gap in the Risks section and link a follow-up issue [ci-workflow-20261107T171518-jay-flowers].

## Gate release-coupled defaults and review their documentation

If a workflow default must equal the release tag, enforce exact equality in an offline release-time gate rather than relying on a YAML comment: editing the default and dispatching the release are separate steps, and a stale binary can still produce passing output [release-verification-20261113T171501-jay-flowers]. Gaze’s `validate-workflow-floor.sh` provides the pattern by extracting the floor from `scaffold.go` and comparing it with the dispatch tag in an unskippable offline check [release-verification-20261113T171501-jay-flowers]. If automation is deferred, link an open tracking issue so the obligation survives the merge [release-verification-20261113T171501-jay-flowers].

The `gaze-version` input default in `.github/workflows/reusable_gaze_ai_report.yml` is managed by the release gate, not pinned in CI: `validate-ai-report-default.sh` enforces equality with the release dispatch tag, `test-validate-ai-report-default.sh` uses a sentinel tag to check that the default is parsable, and `cmd/gaze/ci_workflow_test.go` deliberately does not pin the value [release-pipeline-20261210T171510-jay-flowers]. Verify that the commit being tagged contains the intended default and that the default exactly matches the tag; dispatching a different patch or release-candidate tag fails the gate [release-pipeline-20261210T171510-jay-flowers].

The gate parses only the workflow default, so stale documentation can pass CI [release-pipeline-20261215T174504-jay-flowers]. For a default bump, update the workflow `default:` value, the default claim and inputs-table `gaze-version` row in `ci-integration.md`, the `uses:` pin and `gaze-version:` value in both consumer examples, the `--gaze-version` example in `docs/reference/cli/init.md`, and the `AGENTS.md` Recent Changes entry [release-pipeline-20261215T174504-jay-flowers]. Search `docs/` and `.github/workflows/` for the old tag to catch missed current-state references; preserve historical behavior-change notes and prior Recent Changes entries, and distinguish history and synthetic test fixtures from current defaults [release-pipeline-20261210T171510-jay-flowers, release-pipeline-20261215T174504-jay-flowers].

## Verify the source of truth and the review evidence

For cross-repo scaffold fixes, verify that the PR changes the canonical asset, not a separate copy: the compile-verification fix for `gaze#204` was initially applied in `unbound-force/unbound-force#404`, while the canonical gaze-test-generator prompt lives in the Gaze repo at `internal/scaffold/assets/agents/gaze-test-generator.md` [cross-repo-workflow-20260802T164545-jay-flowers]. A cross-repo `Fixes:` link can close the issue without updating the source of truth [cross-repo-workflow-20260802T164545-jay-flowers].

Before flagging a shell comparison based on recollection of a tool’s output, search for the same idiom in scripts CI already runs [review-methodology-20261107T184424-jay-flowers]. In Gaze PR 317, the strict comparison of bare `go list -m` output with the module path had a precedent in `.github/scripts/test-validate-module-major.sh:10-16` [review-methodology-20261107T184424-jay-flowers].

Before review council dispatch, a fresh soft-gate run of the release guard scripts, `go build`, short race-enabled unit tests, the end-to-end self-check, `golangci-lint`, and Gaze dogfood thresholds took about 20 minutes and produced a verifiable PASS table [review-council-20261224T213358-jay-flowers]. Label pre-existing hotspots outside the diff so reviewers do not mistake them for regressions; in that run, the examples were `walkExpr` at CRAP 120.7 and `LoadModule` at 25% line coverage [review-council-20261224T213358-jay-flowers]. All 6 reviewers approved, with no findings or fix-loop iterations [review-council-20261224T213358-jay-flowers].

## Match the CI toolchain for local verification

Green builds and tests do not establish parity for `gaze report` or `gaze crap`: `GOTOOLCHAIN=auto` can make `go version` report the module’s requested version while the `go/packages` probe for `ReleaseTags` runs the `go` binary on PATH with `GO111MODULE=off`, bypassing toolchain forwarding [ssa-go127-degradation-20261214T074634-jay-flowers, ssa-go127-degradation-20261214T085632-jay-flowers]. An older toolchain on PATH or a stale exported `GOROOT` can degrade SSA across every package, producing per-package warnings, an unavailable `GazeCRAPload`, and zero contract coverage even when ordinary builds and tests pass [ssa-go127-degradation-20261214T074634-jay-flowers, ssa-go127-degradation-20261214T085632-jay-flowers].

For local parity, unset `GOROOT` and put the toolchain matching the module’s `go` directive first on PATH, or run in a clean environment with only the needed variables such as `HOME` and a pinned PATH [ssa-go127-degradation-20261214T074634-jay-flowers, ssa-go127-degradation-20261214T085632-jay-flowers]. In the observed Gaze case, the module required Go 1.27.5 while mise pinned Go 1.26.5 locally; the sanitized environment reproduced the clean CI toolchain setup [ssa-go127-degradation-20261214T074634-jay-flowers, ssa-go127-degradation-20261214T085632-jay-flowers]. If a threshold check fails in the inherited shell but passes in the sanitized environment, record it as an environment discrepancy rather than starting a branch fix loop [ssa-go127-degradation-20261214T074634-jay-flowers].
