---
topic: version-pinning
tier: draft
compiled_at: 2026-12-27T23:24:54Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - version-pinning-20261031T151058-jay-flowers
  - version-pinning-20261031T233453-jay-flowers
  - version-pinning-20261101T001208-jay-flowers
  - ci-cd-20261113T171459-jay-flowers
  - ci-cd-20261125T232827-jay-flowers
  - ci-cd-20261128T004211-jay-flowers
  - ci-cd-20261129T000244-jay-flowers
  - ci-cd-20261130T140136-jay-flowers
  - ci-cd-20261215T195626-jay-flowers
  - ci-cd-20261217T153852-jay-flowers
  - ci-scaffolding-20261031T151109-jay-flowers
  - ci-scaffolding-20261126T221409-jay-flowers
  - ci-toolchain-20261214T160013-jay-flowers
  - ci-workflow-20261107T163432-jay-flowers
  - ci-workflow-20261125T011122-jay-flowers
  - ci-workflow-pinning-20261128T190920-jay-flowers
  - ci-workflows-20261107T163431-jay-flowers
  - dependency-automation-20261125T233003-jay-flowers
  - documentation-20261113T182106-jay-flowers
  - test-quality-20261201T130316-jay-flowers
  - test-quality-20261215T195628-jay-flowers
  - version-pinning-20261211T141915-jay-flowers
---

# version-pinning

## Keep workflow and tool versions aligned

When a scaffold validates and pins a reusable workflow release, pass the same resolved version to any tool-version inputs the workflow accepts [version-pinning-20261031T151058-jay-flowers]. Read the called workflow’s full `workflow_call` block before generating the caller so that inputs omitted from the source issue are still accounted for [version-pinning-20261031T151058-jay-flowers].

The gaze AI-report workflow originally defaulted `gaze-version` to v2.2.0, below the v2.3.0 release floor for the workflow itself; a later update raised the default from v2.6.0 to v2.7.0 [ci-scaffolding-20261031T151109-jay-flowers, ci-cd-20261130T140136-jay-flowers]. A caller that pins `uses:` at v2.4.0 but omits `gaze-version` therefore runs CI reports with a v2.2.0 binary, so locally calibrated thresholds can diverge from CI enforcement when metric definitions change between releases [version-pinning-20261031T151058-jay-flowers].

Scaffold specs should record a decision for both pins: `uses:` selects the workflow file, while `gaze-version` selects the binary installed through `go install` [ci-scaffolding-20261031T151109-jay-flowers]. The workflow resolves an omitted input from the file at the caller’s pinned ref, not from main [ci-cd-20261113T171459-jay-flowers]. Gaze’s CI integration guide pinned `@v2.3.0` without passing `gaze-version`, so copying its canonical example installed the v2.2.0 adapter and reproduced the unvalidated narration path the guide warned against [ci-cd-20261113T171459-jay-flowers, documentation-20261113T182106-jay-flowers].

When a default or minimum-version claim changes, sweep the guide for every pinned `uses:` example and every version-qualified availability claim; fix copy-paste examples first by updating the ref or passing the tool version explicitly, and check availability against the actual release contents [ci-cd-20261113T171459-jay-flowers, ci-cd-20261130T140136-jay-flowers, documentation-20261113T182106-jay-flowers]. In gaze PR #443, the analyzer-inputs claim changed from v2.6.0 and later to v2.7.0 and later because #422 merged after the v2.6.0 tag [ci-cd-20261130T140136-jay-flowers].

## Validate the exact release-tag format

Semantic version validity and ordering do not guarantee that a string names a published tag: `golang.org/x/mod/semver.IsValid` accepts `v2.3`, and `semver.Compare` treats it as equal to `v2.3.0` because omitted components default to zero [version-pinning-20261031T233453-jay-flowers]. If releases use full-triple tags, the partial version can pass a validity-and-floor check but leave CI with an opaque “workflow not found” error [version-pinning-20261031T233453-jay-flowers].

For canonical `vMAJOR.MINOR.PATCH` tags, add a strict format check such as `^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$` alongside `IsValid` and `Compare` [version-pinning-20261031T233453-jay-flowers]. Keep `IsValid` in the chain because the regex alone admits malformed prereleases such as `v2.3.0-.` [version-pinning-20261031T233453-jay-flowers]. The regression test for `resolveGazeVersion` in gaze’s `internal/scaffold/scaffold.go` verifies that a partial version passes bare semver validation but fails the strict form check [version-pinning-20261031T233453-jay-flowers]. Apply the same layering to grammar-validated values inserted into generated YAML: a restricted character set keeps quotes, colons, and carriage returns out of the double-quoted `go-version` scalar [version-pinning-20261031T233453-jay-flowers].

Set a minimum pin per scaffold variant based on the first release that declares every input the variant passes, not merely the first release containing the workflow file [ci-scaffolding-20261126T221409-jay-flowers]. Reject older pins at scaffold time and report the exact required floor; otherwise GitHub rejects the generated caller at load time for undefined inputs [ci-scaffolding-20261126T221409-jay-flowers]. Test acceptance at and above each floor and rejection below it, and keep an exact error-message assertion with literal floors: deriving the expected guidance from the same selector under test can let an incorrect selector pass [test-quality-20261201T130316-jay-flowers].

## Pin reusable workflow code to a commit SHA

GitHub resolves a reusable workflow’s `uses:` release tag to its current target at run time, so a force-moved tag can silently change the code that executes and receives any secrets the caller forwards [version-pinning-20261101T001208-jay-flowers]. A tool installed through `go install module@<tag>` is comparatively immutable because the Go module proxy caches the version’s content once fetched and will not serve different content for the same semver [version-pinning-20261101T001208-jay-flowers].

Prioritize replacing the `uses:` tag with that release’s 40-character commit SHA; the tool-version input can remain on the release tag [version-pinning-20261101T001208-jay-flowers]. If an offline scaffolder cannot resolve the tag to a SHA, put the hardening note in the generated workflow itself, as the `gaze init --ci` template does [version-pinning-20261101T001208-jay-flowers].

For shared CI gating, prefer a pin tied to an auditable release over an unreleased main-tip SHA; if a main-tip pin is necessary, treat it as temporary and plan the move to a release [ci-cd-20261128T004211-jay-flowers]. An own-org Dependabot auto-merge group can silently change which jobs run for every PR, and Dependabot’s ability to track a tagless SHA is uncertain [ci-cd-20261128T004211-jay-flowers]. Verify push-to-main behavior separately from PR CI, especially when release preflight requires checks on main HEAD that the PR path does not exercise [ci-cd-20261128T004211-jay-flowers].

A guard such as `TestCIWorkflow_ScopeJobWiring` can enforce the SHA’s shape without checking the trailing version comment; editing only that comment does not change the runnable ref or break the guard [ci-workflow-pinning-20261128T190920-jay-flowers]. Verify that the annotated tag actually resolves to the pinned commit out of band with `git ls-remote` or `gh api` [ci-workflow-pinning-20261128T190920-jay-flowers].

For Dependabot bumps to a dispatch-only release workflow, review the callee at the new pin even when the caller’s `with:` and `secrets` mappings are unchanged [ci-cd-20261129T000244-jay-flowers]. Compare those mappings against the callee’s declarations and review changed defaults or behavior, including `allow_prerelease`, install checks, and cask or tap handling, or explicitly record acceptance of the risk [ci-cd-20261129T000244-jay-flowers]. A caller-side check for a full SHA, a semver comment, and exact passed keys cannot establish that the new callee still accepts those keys or preserves its defaults; ordinary CI does not exercise the dispatch-only release path [ci-cd-20261129T000244-jay-flowers].

## Keep embedded pins in sync with live workflows

A Dependabot GitHub Actions bump in `.github/workflows/` does not update gaze’s embedded scaffold assets, which also sit outside the mirror-sync invariant [dependency-automation-20261125T233003-jay-flowers]. When bumping `actions/upload-artifact` in `.github/workflows/test.yml`, update `internal/scaffold/assets/ci/gaze-ai-report.yml`, `internal/scaffold/testdata/golden-gaze-ai-report.yml`, and the literal SHA assertion in `internal/scaffold/ci_test.go` in the same PR [ci-cd-20261125T232827-jay-flowers, dependency-automation-20261125T233003-jay-flowers]. The existing assertions catch inconsistent edits within the scaffold copies but not drift when the template, fixture, and assertion all retain the old pin; add a direct parity assertion against the live workflow [ci-cd-20261125T232827-jay-flowers, dependency-automation-20261125T233003-jay-flowers].

## Sweep toolchain-floor changes across CI and local development

Before raising a toolchain floor, search the base ref repository-wide for the old version and classify each hit as a live pin or claim to update, or an inert fixture or example to leave alone [version-pinning-20261211T141915-jay-flowers]. Check workflow matrices and gates, release checks, reusable inputs, scaffold constants, documentation, test pins, and root toolchain files such as `.go-version`, `.tool-versions`, and `mise.toml` [version-pinning-20261211T141915-jay-flowers, ci-cd-20261215T195626-jay-flowers]. On gaze PR #541, the tracked `.go-version` still selected 1.25.7 below the module’s `go 1.27.5` directive, so `GOTOOLCHAIN=auto` hid the stale pin by forwarding to a newer toolchain while `GOTOOLCHAIN=local` failed [ci-cd-20261215T195626-jay-flowers].

Keep an independent literal assertion for the value of a default: using `defaultGoVersion` as the expected value in a scaffold test checks that the value is wired through, not that it is correct [test-quality-20261215T195628-jay-flowers]. Test parity by rendering the scaffold fallback and comparing it with the parsed reusable-workflow default, and check the install-canary pin against the same intended version; isolated assertions can miss a one-sided bump that `GOTOOLCHAIN=auto` masks [test-quality-20261215T195628-jay-flowers, version-pinning-20261211T141915-jay-flowers].

For containerized linting, check both the container’s Go version and its `GOTOOLCHAIN` mode, not just the version used to build the linter [ci-toolchain-20261214T160013-jay-flowers]. MegaLinter v9.4.0’s bundled golangci-lint 2.10.1 passed the config check but could not load packages for a module requiring Go 1.26.0 because the image ran Go 1.25.7 with `GOTOOLCHAIN=local` compiled in [ci-toolchain-20261214T160013-jay-flowers]. Use an image whose Go toolchain meets the floor, or set `GOTOOLCHAIN: auto` on the MegaLinter step so the runner forwards it into the container and overrides the compiled default; test that the workflow keeps the override wired in [ci-toolchain-20261214T160013-jay-flowers].

## Exercise the code and workflow contracts the pins are meant to protect

A dogfood job that omits the tool-version input exercises the pinned default release, not the commit under test, so an unreleased fix can go untested even while the job passes [ci-workflows-20261107T163431-jay-flowers]. Give the repository’s own CI an opt-in boolean to build from the checked-out tree, and require `go list -m` to match the tool’s module path; on mismatch, fail with an error pointing callers to the release-version input [ci-workflow-20261107T163432-jay-flowers]. Avoid `go install <module>@${{ github.sha }}` for dogfooding: ephemeral PR merge SHAs resolve unreliably through the module proxy, and push builds through the proxy would publish pseudo-versions to the public module proxy and checksum database [ci-workflow-20261107T163432-jay-flowers].

Add a contract test in the same PR as any new standalone CI guard workflow; tests that parse existing workflow files do not cover the new one [ci-cd-20261217T153852-jay-flowers]. Assert the new guard’s triggers, permissions, and checkout SHA, and make an explicit decision about whether it blocks the aggregate required check or is advisory; an advisory failure cannot block a merge when only the aggregate check is required [ci-cd-20261217T153852-jay-flowers]. For a guard that assembles a search pattern to avoid matching itself, verify the assembled pattern against hyphenated, underscored, spaced, unseparated, and mixed-case forms, and assert that it does not match the workflow’s own bytes [ci-cd-20261217T153852-jay-flowers].

When pinning the behavior of shell embedded in a workflow, parse the YAML, extract the script, substitute GitHub expression placeholders, redirect `GITHUB_OUTPUT` to a temporary file, and run the script against real temporary Git repositories [ci-workflow-20261125T011122-jay-flowers]. Reserve text-only assertions for structural requirements or cases real tooling cannot produce, such as Git emitting a `..` path segment in the classification test, and document the limitation beside the assertion [ci-workflow-20261125T011122-jay-flowers].
