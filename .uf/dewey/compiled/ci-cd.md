---
topic: ci-cd
tier: draft
compiled_at: 2026-12-27T23:09:09Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - ci-cd-20261107T170650-jay-flowers
  - ci-cd-20261107T170652-jay-flowers
  - ci-cd-20261107T170654-jay-flowers
  - build-identity-20261107T170657-jay-flowers
  - ci-20261214T183258-jay-flowers
  - ci-cd-20261107T173118-jay-flowers
  - ci-cd-20261125T201442-jay-flowers
  - ci-cd-20261125T233001-jay-flowers
  - ci-cd-20261214T071307-jay-flowers
  - ci-cd-20261214T093346-jay-flowers
  - ci-cd-20261214T183254-jay-flowers
  - ci-cd-20261215T174505-jay-flowers
  - ci-cd-20261217T153849-jay-flowers
  - ci-provenance-20261107T163418-jay-flowers
  - ci-workflow-20261107T163434-jay-flowers
  - ci-workflows-20261107T173124-jay-flowers
  - go-build-20261107T173118-jay-flowers
---

# ci-cd

## Preserve build identity in CI source builds

When CI builds a Go CLI from source to test the commit under review, mirror the release pipeline’s full set of build-identity linker flags rather than stamping only the commit [ci-cd-20261107T170650-jay-flowers, ci-cd-20261107T170652-jay-flowers]. Inventory the symbols read by version templates, report metadata, and JSON contracts, then verify the published output as well as the version line in the job log: each artifact field can silently retain its compile-time default if the exact symbol it reads is left unstamped [ci-cd-20261107T170652-jay-flowers, ci-cd-20261107T170654-jay-flowers].

A successful build does not prove that stamping worked: Go’s linker silently ignores `-X` when the target variable does not exist, so verify that the symbol is declared and that the stamped value is rendered [ci-provenance-20261107T163418-jay-flowers]. Use the release pipeline’s flags as the completeness baseline, and include scaffold and version-resolution gates in the consumer inventory [build-identity-20261107T170657-jay-flowers, ci-workflow-20261107T163434-jay-flowers]. For the date stamp, use `git show -s --format=%cI HEAD` rather than raw commit metadata or environment strings: the strict ISO 8601 output is a single token without spaces or control characters and cannot inject additional linker flags when interpolated into the quoted `-ldflags` string [go-build-20261107T173118-jay-flowers].

## Example: Gaze’s dogfood build

On Gaze PR 317 (`dogfood-ai-report-from-source`), the CI source-install step ran `go install -ldflags "-X main.commit=${GITHUB_SHA}" ./cmd/gaze` [ci-cd-20261107T170650-jay-flowers, ci-cd-20261107T170654-jay-flowers]. In `cmd/gaze/main.go`, `version`, `commit`, and `date` default to `dev`, `none`, and `unknown`, respectively; the release pipeline in `.goreleaser.yaml` stamps all three with `-X main.version`, `-X main.commit`, and `-X main.date` [ci-cd-20261107T170652-jay-flowers]. Without a `--gaze-version` override, `buildReportMetadata` falls back to `main.version`, and `ReportMetadata` has no commit field [ci-cd-20261107T170650-jay-flowers]. As a result, `gaze --version` showed the commit in the job log, but the published step summary still read `Gaze Version: dev` [ci-cd-20261107T170652-jay-flowers].

The commit-only build also printed `built unknown` in its version line [ci-workflow-20261107T163434-jay-flowers]. The fix stamped `-X main.version` alongside `-X main.commit`, so the report could identify the source commit [build-identity-20261107T170657-jay-flowers]. A hex SHA is safe to render on this report path: `sanitizeHeaderValue` passes it through unchanged, and no report-path consumer parses it as semver [build-identity-20261107T170657-jay-flowers].

## Dogfood the code under review

A dogfood job that calls a reusable workflow which installs a pinned release tests that release, not the checked-out code; Gaze’s dogfood job kept reporting with v2.2.0 while spec 040 remained unreleased [ci-cd-20261107T173118-jay-flowers]. Gaze PR #317 added an opt-in boolean `build-from-source` input, defaulting to `false`, so dogfood callers could build from the checked-out tree without changing the default install path [ci-cd-20261107T173118-jay-flowers].

A module tag is an install input, not a linker stamp: `go install module@version` does not apply release linker flags, so `go install github.com/unbound-force/gaze/v2/cmd/gaze@v2.2.0` still reports `gaze version dev (commit none, built unknown)` [ci-workflows-20261107T173124-jay-flowers]. Do not treat a `--version` echo from such an install as proof of which release ran [ci-workflows-20261107T173124-jay-flowers].

## Keep Go toolchain coverage and defaults honest

With `GOTOOLCHAIN=auto`, `actions/setup-go` can install the requested matrix version while `go build` and `go test` switch to the newer toolchain required by `go.mod`; a check labeled “Go 1.24” can therefore be running Go 1.27.5 [ci-cd-20261214T071307-jay-flowers, ci-20261214T183258-jay-flowers]. If every leg forwards to the same toolchain, the matrix duplicates work and its check names do not establish compatibility with older Go versions [ci-cd-20261214T071307-jay-flowers]. Keep only legs that genuinely exercise their named versions and update release-preflight `ci_checks` and branch-protection check names in the same change, or assert the effective `go version` per leg and document any intentional forwarding [ci-20261214T183258-jay-flowers, ci-cd-20261214T071307-jay-flowers]. Gaze spec 041 collapsed the matrix to `["1.27"]` with an inline rationale and used the workflow-parsing test `TestReleaseWorkflow_CallsShip` to guard the release wiring; this corrected the coverage claim rather than reducing actual coverage [ci-20261214T183258-jay-flowers].

When raising the `go` directive, audit the reusable workflow’s `go-version` default, the install-canary pin, and any other consumer-facing toolchain defaults separately from the build matrix [ci-cd-20261214T183254-jay-flowers]. Align those defaults with the new requirement, or document the deliberate compatibility rationale in the workflow file itself: stale pins trigger hidden downloads under `GOTOOLCHAIN=auto` and fail for consumers using `GOTOOLCHAIN=local` [ci-cd-20261214T183254-jay-flowers].

A green `go install module@tag` does not prove runtime alignment: automatic forwarding can build the CLI with the required toolchain while leaving the older `go` binary on `PATH` [ci-cd-20261215T174505-jay-flowers]. When `go/packages` probes that binary’s `ReleaseTags` with `GO111MODULE=off`, it bypasses module-based forwarding, so analysis of the caller’s project can use the older standard library and degrade, as it did in Gaze’s downstream CI run 49132160834 [ci-cd-20261215T174505-jay-flowers]. When a default install moves across a Go directive boundary, explicitly compare the installed module’s requirement with the workflow’s `setup-go` pin; Gaze documents this contract in `ci-integration.md` and mirrors the workflow default in `install-canary.yml` to exercise the install path daily [ci-cd-20261215T174505-jay-flowers].

## Check the linter container’s toolchain separately

MegaLinter’s `ghcr.io/oxsecurity/megalinter-go:v10.2.0` image ships Alpine Go 1.26.10 with `GOTOOLCHAIN=local` compiled into the binary, not set in the image environment or a Go env file; as a result, the `go/packages` used by golangci-lint 2.15.0 failed to load Gaze’s module requiring Go 1.27.5 [ci-cd-20261214T093346-jay-flowers]. Set `GOTOOLCHAIN: auto` in the MegaLinter step’s `env` block: GitHub Actions passes it to the container as a Docker `-e` flag, and the environment variable overrides both the Go env file and the compiled default [ci-cd-20261214T093346-jay-flowers]. In the pinned image, this changed the result from golangci-lint exit 3 to exit 0 with “0 issues”; `TestCIWorkflow_MegaLinterGoToolchainForwarding` guards the workflow setting [ci-cd-20261214T093346-jay-flowers]. For local verification with rootless Podman on an SELinux-enforcing host, use `--security-opt label=disable` to let the container read a bind-mounted workspace, and use a read-only `git archive` export as the mount source [ci-cd-20261214T093346-jay-flowers].

## Keep dependency updates compatible with exact pin guards

Exact SHA assertions in `release_workflow_test.go` and `ci_workflow_test.go` can deadlock Dependabot auto-merge if its groups include the guarded pins: bump PRs fail the required `CI OK` suite that `deps-automerge.yml` waits for [ci-cd-20261125T201442-jay-flowers]. Prefer excluding protected release-pipeline delegation pins from Dependabot groups over relaxing the assertions to format-only checks [ci-cd-20261125T201442-jay-flowers]. Format-only checks still satisfy CI-001 but lose exact drift detection for signing, SBOM, and cask paths; changing the protected `pinned action SHAs` gate requires owner authorization and compensating tag-resolution verification under `AGENTS.md` Gatekeeping [ci-cd-20261125T201442-jay-flowers].

For Gaze’s simple checkout patterns on GitHub-hosted runners, the `actions/checkout` v4-to-v7 upgrade needed no workflow-side migration: v5 requires Node 24 runner support, and v6.0.0 changes where credentials are persisted without breaking `persist-credentials: false` or later-step `git push` [ci-cd-20261125T233001-jay-flowers]. v7.0.0 switches to ESM internally and newly blocks fork-PR checkout under `pull_request_target` and `workflow_run`; plain `pull_request`, `workflow_dispatch`, and `workflow_call` are unaffected [ci-cd-20261125T233001-jay-flowers]. For the bump, check that affected workflows do not check out under the restricted triggers, confirm the runners are GitHub-hosted, and verify any push-back job on the next lint-fix PR [ci-cd-20261125T233001-jay-flowers]. The organization’s recorded pin is v7.0.1 at SHA `3d3c42e5aac5ba805825da76410c181273ba90b1` [ci-cd-20261125T233001-jay-flowers].

## Make preventive checks enforceable on automated merge lanes

An advisory check outside both `CI OK` and branch protection can fail without stopping a chore PR that automation approves and merges; this was the risk for Gaze’s name-guard in PR #543, where generated learnings could reintroduce a forbidden name without a human reviewing the failure [ci-cd-20261217T153849-jay-flowers]. If a guard must prevent reintroduction, wire it into the required path through the organization’s safe-settings ruleset, or explicitly assign someone to review failures on automated merge lanes [ci-cd-20261217T153849-jay-flowers]. Require workflows that report on every PR without scope gating; requiring a matrix leg that can be skipped can leave chore PRs waiting indefinitely [ci-cd-20261217T153849-jay-flowers].
