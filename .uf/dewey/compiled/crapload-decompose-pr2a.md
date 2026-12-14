---
topic: crapload-decompose-pr2a
tier: draft
compiled_at: 2026-12-14T07:33:09Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - crapload-decompose-pr2a-20260708T161910-yvonne-devlin
  - crapload-decompose-pr2a-20260708T161917-yvonne-devlin
  - crapload-decompose-pr2a-20260708T161923-yvonne-devlin
---

# crapload-decompose-pr2a

## Decompose by concern, not by loop

`BuildContractCoverageFunc` had a CRAP score of 506 and complexity of 22, with three independent concerns interleaved in one loop: effects discovery, coverage map construction, and reason computation [crapload-decompose-pr2a-20260708T161910-yvonne-devlin]. Extracting each concern into its own helper with an explicit dependency reduced the function’s complexity to 7 in one PR [crapload-decompose-pr2a-20260708T161910-yvonne-devlin].

Use a function parameter such as `loadAndAnalyzeFn` or the existing `contractCoverageDeps` struct so tests can inject synthetic data instead of loading real Go packages [crapload-decompose-pr2a-20260708T161910-yvonne-devlin]. Because those tests do not call `packages.Load`, they do not need a `testing.Short()` guard and can contribute coverage to CRAPload even under `-short` [crapload-decompose-pr2a-20260708T161910-yvonne-devlin].

## Compare implementations before deduplicating

Compare duplicate implementations line by line before choosing which one to keep [crapload-decompose-pr2a-20260708T161917-yvonne-devlin]. The `goprovider` implementation of `loadTestPackage` checked `pkg.Errors`, while `aireport`’s `loadTestPackageForQuality` could silently return packages with compilation errors and produce incorrect quality data [crapload-decompose-pr2a-20260708T161917-yvonne-devlin]. Consolidating on the more robust implementation and exporting it as `goprovider.LoadTestPackage` fixed that latent bug [crapload-decompose-pr2a-20260708T161917-yvonne-devlin].

Choose a package that owns the concern and can support the shared code without introducing an import cycle [crapload-decompose-pr2a-20260708T161917-yvonne-devlin]. For test-package loading, `goprovider` already imported `quality` for `HasTestSyntax`, whereas `loader` could not import `quality` without creating a cycle [crapload-decompose-pr2a-20260708T161917-yvonne-devlin]. For configuration loading, the two copies of `loadGazeConfigBestEffort` were consolidated into `config.LoadFromDir` [crapload-decompose-pr2a-20260708T161917-yvonne-devlin].

## Make test cleanup instructions explicit

Four of five spec reviewers flagged task 3.2’s instruction to update `TestLoadGazeConfigBestEffort` to use `config.LoadFromDir` “or delete” it if it only tested the local copy [crapload-decompose-pr2a-20260708T161923-yvonne-devlin]. The revised task explicitly said to delete `TestLoadGazeConfigBestEffort_AlwaysNonNil` because the function it tested was being removed [crapload-decompose-pr2a-20260708T161923-yvonne-devlin].

When deleting a function, specify which tests to delete and which to update: delete tests specific to the removed function, and keep tests that verify behavior preserved by its replacement [crapload-decompose-pr2a-20260708T161923-yvonne-devlin].
