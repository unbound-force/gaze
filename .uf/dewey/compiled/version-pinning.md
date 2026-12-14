---
topic: version-pinning
tier: draft
compiled_at: 2026-12-14T07:41:03Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - version-pinning-20261031T151058-jay-flowers
  - version-pinning-20261031T233453-jay-flowers
  - version-pinning-20261101T001208-jay-flowers
---

# version-pinning

## Keep workflow and tool versions aligned

When a scaffold validates and pins a reusable workflow release, pass the same resolved version to any tool-version inputs the workflow accepts [version-pinning-20261031T151058-jay-flowers]. Read the called workflow’s full `workflow_call` block before generating the caller so that inputs omitted from the source issue are still accounted for [version-pinning-20261031T151058-jay-flowers].

The gaze AI-report workflow defaults `gaze-version` to v2.2.0, below the v2.3.0 release floor for the workflow itself [version-pinning-20261031T151058-jay-flowers]. A caller that pins `uses:` at v2.4.0 but omits `gaze-version` therefore runs CI reports with a v2.2.0 binary, so locally calibrated thresholds can diverge from CI enforcement when metric definitions change between releases [version-pinning-20261031T151058-jay-flowers].

## Validate the exact release-tag format

Semantic version validity and ordering do not guarantee that a string names a published tag: `golang.org/x/mod/semver.IsValid` accepts `v2.3`, and `semver.Compare` treats it as equal to `v2.3.0` because omitted components default to zero [version-pinning-20261031T233453-jay-flowers]. If releases use full-triple tags, the partial version can pass a validity-and-floor check but leave CI with an opaque “workflow not found” error [version-pinning-20261031T233453-jay-flowers].

For canonical `vMAJOR.MINOR.PATCH` tags, add a strict format check such as `^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$` alongside `IsValid` and `Compare` [version-pinning-20261031T233453-jay-flowers]. Keep `IsValid` in the chain because the regex alone admits malformed prereleases such as `v2.3.0-.` [version-pinning-20261031T233453-jay-flowers]. The regression test for `resolveGazeVersion` in gaze’s `internal/scaffold/scaffold.go` verifies that a partial version passes bare semver validation but fails the strict form check [version-pinning-20261031T233453-jay-flowers]. Apply the same layering to grammar-validated values inserted into generated YAML: a restricted character set keeps quotes, colons, and carriage returns out of the double-quoted `go-version` scalar [version-pinning-20261031T233453-jay-flowers].

## Pin reusable workflow code to a commit SHA

GitHub resolves a reusable workflow’s `uses:` release tag to its current target at run time, so a force-moved tag can silently change the code that executes and receives any secrets the caller forwards [version-pinning-20261101T001208-jay-flowers]. A tool installed through `go install module@<tag>` is comparatively immutable because the Go module proxy caches the version’s content once fetched and will not serve different content for the same semver [version-pinning-20261101T001208-jay-flowers].

Prioritize replacing the `uses:` tag with that release’s 40-character commit SHA; the tool-version input can remain on the release tag [version-pinning-20261101T001208-jay-flowers]. If an offline scaffolder cannot resolve the tag to a SHA, put the hardening note in the generated workflow itself, as the `gaze init --ci` template does [version-pinning-20261101T001208-jay-flowers].
