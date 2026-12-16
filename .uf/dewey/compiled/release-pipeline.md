---
topic: release-pipeline
tier: draft
compiled_at: 2026-12-14T07:36:53Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - release-pipeline-20261101T171942-jay-flowers
  - release-pipeline-20261101T171944-jay-flowers
  - release-pipeline-20261101T171951-jay-flowers
  - release-pipeline-20261101T175318-jay-flowers
  - release-pipeline-20261101T185156-jay-flowers
  - release-pipeline-20261101T185206-jay-flowers
  - release-pipeline-20261107T171525-jay-flowers
---

# release-pipeline

## Choose the changelog mode by output format

In `.goreleaser.yaml`, `changelog.use: github` produces a commit-based changelog: GoReleaser enumerates commits and applies `sort`, `groups`, and `filters` to those entries. [release-pipeline-20261101T171942-jay-flowers]

Use `changelog.use: github-native` for GitHub’s PR-based “What’s Changed” notes; this mode delegates to GitHub’s release-notes engine and ignores GoReleaser’s `sort`, `groups`, and `filters`. [release-pipeline-20261101T171944-jay-flowers]

Configure categories and exclusions in each repository’s `.github/release.yml`, including author exclusions for bots such as dependabot and github-actions. [release-pipeline-20261101T171951-jay-flowers] GitHub does not inherit this file from the organization’s `.github` repository. [release-pipeline-20261101T171942-jay-flowers] Categories match PR labels, not commit prefixes, so PRs without a matching label fall into the catch-all category (for example, “Other Changes”) until the label set supports finer grouping. [release-pipeline-20261101T171944-jay-flowers]

When triaging a changelog-format issue, check the configured mode against the desired output before evaluating a fix, and verify any claimed `.github/release.yml` or OpenSpec change in the current working tree rather than relying on a prior triage comment. [release-pipeline-20261101T171942-jay-flowers] Snapshot builds skip release creation, so verify GitHub-native notes on the next real release rather than treating a dry run as proof. [release-pipeline-20261101T171951-jay-flowers] The same commit-based grouping pattern appears in sibling repositories such as replicator, so the diagnosis is not specific to gaze. [release-pipeline-20261101T171951-jay-flowers]

## Gate the first release mutation

In gaze, the reusable `complytime/org-infra` preflight workflow, `reusable_release_preflight.yml`, runs with `contents: write` and creates an annotated tag through the GitHub API before GoReleaser, macOS signing, and cask publication. [release-pipeline-20261101T175318-jay-flowers] A gate placed only before release creation, signing, or cask publication is too late: an unauthorized run can already have created a tag. [release-pipeline-20261101T175318-jay-flowers]

For fail-closed authorization, inventory every mutation—tag creation, release creation, asset upload or overwrite, signing, and tap push—and put the gate before the earliest one, which is preflight in gaze. [release-pipeline-20261101T175318-jay-flowers]

## Verify the published Go install path

Pre-publication checks validate repository and tag state; they do not prove that the Go toolchain can resolve and install what consumers see through the public proxy. [release-pipeline-20261101T185156-jay-flowers] In gaze, earlier v2 tags carried an incompatible module path, so `go install github.com/unbound-force/gaze/v2/cmd/gaze@latest` failed despite the pipeline’s offline tag/module-path checks. [release-pipeline-20261101T185156-jay-flowers, release-pipeline-20261101T185206-jay-flowers]

After publication, install the exact published tag through `proxy.golang.org` using a temporary `GOBIN` and temporary module caches, then run `go version -m` on the installed binary and assert both the expected module path and the exact version. [release-pipeline-20261101T185156-jay-flowers, release-pipeline-20261101T185206-jay-flowers] Use bounded retries for proxy propagation and run the smoke test with read-only permissions in a non-blocking post-release job, keeping public network dependencies out of pre-merge CI. [release-pipeline-20261101T185156-jay-flowers, release-pipeline-20261101T185206-jay-flowers]

## Keep the reusable workflow’s default path covered

Switching a repository’s own reusable-workflow caller to build from source can remove the only first-party CI coverage of the default release-install path. [release-pipeline-20261107T171525-jay-flowers] Changes on that path, such as a post-install `gaze --version` call, may then run for the first time in a downstream pipeline after the next tagged release and a consumer pin bump. [release-pipeline-20261107T171525-jay-flowers]

Accepting that trade-off in the design does not satisfy the smoke-test or post-release verification checklist item for the consumer default path. [release-pipeline-20261107T171525-jay-flowers] Restore proactive coverage by folding a published-tag canary into the post-release smoke test tracked in gaze #297, or by scheduling a caller that invokes the reusable workflow with its default inputs. [release-pipeline-20261107T171525-jay-flowers]
