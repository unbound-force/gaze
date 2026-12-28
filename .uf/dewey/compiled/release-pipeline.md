---
topic: release-pipeline
tier: draft
compiled_at: 2026-12-27T23:16:56Z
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
  - ci-cd-20261123T200826-jay-flowers
  - ci-dogfooding-20261107T171520-jay-flowers
  - ci-reliability-20261112T200529-jay-flowers
  - ci-security-20261101T175306-jay-flowers
  - ci-testing-20261101T175311-jay-flowers
  - dependency-automation-20261125T194137-jay-flowers
  - github-actions-20261123T212318-jay-flowers
  - goreleaser-20261101T171946-jay-flowers
  - goreleaser-20261101T171948-jay-flowers
  - megalinter-20261214T183256-jay-flowers
  - release-authorization-20261101T175307-jay-flowers
  - release-engineering-20261107T173120-jay-flowers
  - release-pipeline-20261123T200822-jay-flowers
  - release-pipeline-20261130T012634-jay-flowers
  - release-pipeline-20261130T022611-jay-flowers
  - release-tooling-20261101T171953-jay-flowers
---

# release-pipeline

## Choose the changelog mode by output format

In `.goreleaser.yaml`, `changelog.use: github` produces a commit-based changelog: GoReleaser enumerates commits and applies `sort`, `groups`, and `filters` to those entries. [release-pipeline-20261101T171942-jay-flowers]

Use `changelog.use: github-native` for GitHub’s PR-based “What’s Changed” notes; this mode delegates to GitHub’s release-notes engine and ignores GoReleaser’s `sort`, `groups`, and `filters`. [release-pipeline-20261101T171944-jay-flowers]

Configure categories and exclusions in each repository’s `.github/release.yml`, including author exclusions for bots such as dependabot and github-actions. [release-pipeline-20261101T171951-jay-flowers] GitHub does not inherit this file from the organization’s `.github` repository. [release-pipeline-20261101T171942-jay-flowers] Categories match PR labels, not commit prefixes, so PRs without a matching label fall into the catch-all category (for example, “Other Changes”) until the label set supports finer grouping. [release-pipeline-20261101T171944-jay-flowers]

In gaze #249, the commit-based mode explained the noisy v1.7.0 changelog: merge commits, review fixups, and chores can appear as top-level entries, whereas GitHub-native notes group changes by PR and include contributor attribution and a “New Contributors” section. [goreleaser-20261101T171946-jay-flowers, goreleaser-20261101T171948-jay-flowers] If the available labels cover only bugs, documentation, and enhancements, PRs for chores, refactors, tests, and CI still fall into the catch-all unless they carry a matching label. [goreleaser-20261101T171946-jay-flowers, goreleaser-20261101T171948-jay-flowers]

When triaging a changelog-format issue, check the configured mode against the desired output before evaluating a fix, and verify any claimed `.github/release.yml` or OpenSpec change in the current working tree rather than relying on a prior triage comment. [release-pipeline-20261101T171942-jay-flowers] Snapshot builds skip release creation, so verify GitHub-native notes on the next real release rather than treating a dry run as proof. [release-pipeline-20261101T171951-jay-flowers] The same commit-based grouping pattern appears in sibling repositories such as replicator, so the diagnosis is not specific to gaze. [release-pipeline-20261101T171951-jay-flowers]

The Features/Bug Fixes/Documentation/Others grouping with a `chore:` exclusion was copied from unbound-force/unbound-force into gaze and replicator’s Homebrew distribution configuration. [release-tooling-20261101T171953-jay-flowers]

## Gate the first release mutation

In gaze, the reusable `complytime/org-infra` preflight workflow, `reusable_release_preflight.yml`, runs with `contents: write` and creates an annotated tag through the GitHub API before GoReleaser, macOS signing, and cask publication. [release-pipeline-20261101T175318-jay-flowers] A gate placed only before release creation, signing, or cask publication is too late: an unauthorized run can already have created a tag. [release-pipeline-20261101T175318-jay-flowers]

For fail-closed authorization, inventory every mutation—tag creation, release creation, asset upload or overwrite, signing, and tap push—and put the gate before the earliest one, which is preflight in gaze. [release-pipeline-20261101T175318-jay-flowers]

Review what each job actually does, not what its name suggests: a gate after preflight can stop publication and still leave an orphaned tag. [release-authorization-20261101T175307-jay-flowers] In the preflight-based gaze workflow, `check-signing-secrets` checked six secrets after tag creation and in parallel with artifact publication; an incomplete set routed to `push-unsigned-cask`, which used `HOMEBREW_TAP_GITHUB_TOKEN` to push an unsigned cask to the official tap. [ci-security-20261101T175306-jay-flowers] The corrective design in gaze #267 puts repository identity and all required-secret checks before any persistent side effect, fails rather than publishing an unsigned fallback, and reports only secret names, never values. [ci-security-20261101T175306-jay-flowers, ci-testing-20261101T175311-jay-flowers]

Test the authorization graph statically rather than publishing real artifacts to check it: parse the workflow YAML, assert that the authorization job probes every required secret by name, and verify that preflight/tag creation, release creation, signing, and cask publication all depend on it, with no path to tag creation that bypasses it. [ci-testing-20261101T175311-jay-flowers] Assert that diagnostics expose names only, and cover the canonical repository with all secrets, the canonical repository with each secret missing in turn, and fork execution. [ci-testing-20261101T175311-jay-flowers] Gaze’s `TestReleaseWorkflow_MacOSSigningIdentity` is an existing workflow-test precedent; `test-validate-workflow-floor.sh` provides a synthetic case-matrix example, and `TestReleaseWorkflow_AuthorizationGraph` was proposed in gaze #267. [ci-security-20261101T175306-jay-flowers, ci-testing-20261101T175311-jay-flowers]

## Verify the published Go install path

Pre-publication checks validate repository and tag state; they do not prove that the Go toolchain can resolve and install what consumers see through the public proxy. [release-pipeline-20261101T185156-jay-flowers] In gaze, earlier v2 tags carried an incompatible module path, so `go install github.com/unbound-force/gaze/v2/cmd/gaze@latest` failed despite the pipeline’s offline tag/module-path checks. [release-pipeline-20261101T185156-jay-flowers, release-pipeline-20261101T185206-jay-flowers]

After publication, install the exact published tag through `proxy.golang.org` using a temporary `GOBIN` and temporary module caches, then run `go version -m` on the installed binary and assert both the expected module path and the exact version. [release-pipeline-20261101T185156-jay-flowers, release-pipeline-20261101T185206-jay-flowers] Use bounded retries for proxy propagation and run the smoke test with read-only permissions in a non-blocking post-release job, keeping public network dependencies out of pre-merge CI. [release-pipeline-20261101T185156-jay-flowers, release-pipeline-20261101T185206-jay-flowers]

## Keep the reusable workflow’s default path covered

Switching a repository’s own reusable-workflow caller to build from source can remove the only first-party CI coverage of the default release-install path. [release-pipeline-20261107T171525-jay-flowers] Changes on that path, such as a post-install `gaze --version` call, may then run for the first time in a downstream pipeline after the next tagged release and a consumer pin bump. [release-pipeline-20261107T171525-jay-flowers]

Accepting that trade-off in the design does not satisfy the smoke-test or post-release verification checklist item for the consumer default path. [release-pipeline-20261107T171525-jay-flowers] Restore proactive coverage by folding a published-tag canary into the post-release smoke test tracked in gaze #297, or by scheduling a caller that invokes the reusable workflow with its default inputs. [release-pipeline-20261107T171525-jay-flowers]

Even before the switch, a dogfood job that installed a pinned tooling tag exercised the install step but did not verify that a newly published tag was consumable. [ci-dogfooding-20261107T171520-jay-flowers] Track the canary in a follow-up issue rather than expanding the dogfood change; under the spec-first mandate, a new or scheduled CI workflow needs its own spec. [ci-dogfooding-20261107T171520-jay-flowers]

A cold-cache scheduled canary with no network retries and only the default scheduled-workflow email can generate more false alarms than the consumer path it mirrors, making real failures easier to miss. [ci-reliability-20261112T200529-jay-flowers] Give network-dependent steps three attempts with short backoff, leave local verification unretried, and preserve the existing `::error::` diagnostic and fatal exit on the final attempt. [ci-reliability-20261112T200529-jay-flowers] Prefer an inline Bash helper to adding another SHA-pinned action. [ci-reliability-20261112T200529-jay-flowers]

## Guard the reusable release caller contract

Static caller guards such as gaze’s `TestReleaseWorkflow_CallsShip` are the automated regression check for the caller contract: yamllint checks syntax only, GitHub validates reusable-workflow inputs and mapped secret names at dispatch, and the release pipeline otherwise runs end to end only at release time. [ci-cd-20261123T200826-jay-flowers] Assert every repository-specific input and every secret mapping, including renames: checking that `HOMEBREW_TAP_TOKEN` is mapped from `HOMEBREW_TAP_GITHUB_TOKEN` does not protect the destination unless the test also checks `tap: unbound-force/homebrew-tap`. [ci-cd-20261123T200826-jay-flowers] Also assert the full-SHA pin with its version comment, the `needs` ordering of local gates, and cross-workflow name dependencies such as `post-release-install-check.yml` triggering on `Release`. [ci-cd-20261123T200826-jay-flowers]

If Dependabot is expected to land `github-actions` pin bumps automatically, assert the expected action or reusable-workflow path and full 40-hex SHA format, plus the semver comment for the reusable workflow, rather than a literal SHA. [dependency-automation-20261125T194137-jay-flowers] On gaze PR 389, Dependabot could update the guarded `uses:` pins but not the Go test constants, so literal SHA assertions turned `CI OK` red and prevented auto-merge, including for grouped `jflowers/ship*` updates that touch the release pin. [dependency-automation-20261125T194137-jay-flowers] If an exact literal pin is intentional, document that the workflow and test must be updated in lockstep. [dependency-automation-20261125T194137-jay-flowers]

## Verify the pinned callee before migrating the caller

Diff every explicit input and secret mapping when changing reusable workflows, especially gate inputs such as `allow_prerelease` and `ci_checks`; caller-side assertions do not establish the pinned callee’s defaults or behavior. [ci-cd-20261123T200826-jay-flowers, github-actions-20261123T212318-jay-flowers, release-pipeline-20261123T200822-jay-flowers] In gaze PR 362, the move from org-infra preflight to ship’s `go-release.yml` dropped `allow_prerelease: true`, and the consuming repository could not establish ship’s default. [github-actions-20261123T212318-jay-flowers, release-pipeline-20261123T200822-jay-flowers] Require a dry run or canary, or explicit confirmation of the pinned callee’s defaults, before approving the migration. [release-pipeline-20261123T200822-jay-flowers]

Do not restore a dropped input until its exact name and schema are confirmed in the pinned callee’s `on.workflow_call.inputs`; GitHub rejects undeclared inputs. [github-actions-20261123T212318-jay-flowers] Record the intended behavior in a comment by `with:` and in the PR description, and verify prerelease policy per repository rather than assuming it from another pipeline’s tag regex. [github-actions-20261123T212318-jay-flowers]

When shrinking a secret set, inspect the pinned callee’s readiness gate as well as the caller mapping: ship’s `settings` job required all six signing secrets, so a five-secret caller would fail unless the pin moved to a version that derives the signing identity from the `.p12`. [release-pipeline-20261130T012634-jay-flowers] Synchronize the caller change with any required callee pin bump, use a canary or record explicit confirmation of the pinned contract, and update repository and organization documentation that still states the old secret count. [release-pipeline-20261130T012634-jay-flowers]

When renaming a source secret, check which job first consumes it: a missing signing secret fails in ship’s `settings` before tagging, but a missing tap secret can surface only at the cask push, after tag creation, release publication, and macOS signing. [release-pipeline-20261130T022611-jay-flowers] Before retiring the old repository secret, confirm the organization secret exists under the exact new name and document that order in the repository; recovery from a late cask failure depends on the callee’s preflight re-run detection. [release-pipeline-20261130T022611-jay-flowers]

## Stamp complete build identity in CI

When building from source outside GoReleaser, match all of its linker symbols: gaze stamps `-X main.version={{.Tag}}`, `-X main.commit={{.Commit}}`, and `-X main.date={{.CommitDate}}`. [release-engineering-20261107T173120-jay-flowers] In gaze PR #317, stamping only `main.commit` left the binary reporting `dev`, so the published report header did not identify the producing commit. [release-engineering-20261107T173120-jay-flowers]

## Let MegaLinter use the module’s Go toolchain

The MegaLinter Go-flavor image `ghcr.io/oxsecurity/megalinter-go:v10.2.0` ships Alpine Go 1.26.10 with `GOTOOLCHAIN=local` compiled in, so golangci-lint cannot load a module that requires Go 1.27.5 by default. [megalinter-20261214T183256-jay-flowers] Set `GOTOOLCHAIN: auto` in the MegaLinter step environment: GitHub forwards it into the container, overriding the compiled default and letting Go select the toolchain required by `go.mod`. [megalinter-20261214T183256-jay-flowers] In the pinned image, golangci-lint exited with status 3 without the override and 0 with it; `TestCIWorkflow_MegaLinterGoToolchainForwarding` guards the step environment against drift. [megalinter-20261214T183256-jay-flowers]

MegaLinter v10 removed `REPOSITORY_GITLEAKS`; use `REPOSITORY_BETTERLEAKS`, which reads the existing `.gitleaks.toml` and `.gitleaksignore` files unchanged. [megalinter-20261214T183256-jay-flowers]
