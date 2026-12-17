---
topic: release-verification
tier: draft
compiled_at: 2026-12-14T07:37:15Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - release-verification-20261101T185158-jay-flowers
  - release-verification-20261101T185204-jay-flowers
  - release-verification-20261101T185210-jay-flowers
---

# release-verification

## Verify preconditions and published outcomes separately

Gaze’s pre-publication gates check tag format, tag major against the `go.mod` module path with `validate-module-major`, and tag consistency with the workflow floor using `validate-workflow-floor` [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers]. These gates validate repository state, and static workflow-configuration tests can check how the gates are wired, but neither verifies that users can install the published release through the public Go module proxy [release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers]. Gaze’s README documents the failure: early v2 tags passed the preflight gates but carried an incompatible module path, causing `go install github.com/unbound-force/gaze/v2/cmd/gaze@latest` to fail [release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers].

## Smoke-test the exact published tag

Install the exact published tag—not `@latest`—from `proxy.golang.org` using a temporary `GOBIN` and module cache to isolate the check [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185210-jay-flowers]. Run `go version -m` on the installed binary and assert that its embedded module path matches the expected path and its version matches the exact requested tag [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers]. Retry within a bounded window to allow for normal proxy propagation [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers].

Keep the check read-only and run it only after publication or by manual dispatch, outside pre-merge CI and without changing the existing release gates [release-verification-20261101T185204-jay-flowers, release-verification-20261101T185210-jay-flowers]. Use static configuration tests for pre-publication gates that cannot run end to end, and a real install for post-publication availability [release-verification-20261101T185210-jay-flowers].

## Review release-verification coverage

Before dismissing a proposed smoke test as redundant with preflight gates, ask the SRE review rubric’s question: “Is there a smoke test or post-release verification step?” [release-verification-20261101T185158-jay-flowers, release-verification-20261101T185204-jay-flowers]. During triage of `unbound-force/gaze#297`, there were no `proxy.golang.org` references under `.github`, and the only `go install` of a released tag was a pinned tooling install in `reusable_gaze_ai_report.yml`, not a check of the newly published tag [release-verification-20261101T185210-jay-flowers]. Incidental use of an older release does not verify that the release just published is consumable [release-verification-20261101T185210-jay-flowers].
