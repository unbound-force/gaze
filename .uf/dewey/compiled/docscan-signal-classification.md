---
topic: docscan-signal-classification
tier: draft
compiled_at: 2026-12-27T23:12:29Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - docscan-signal-classification-20260929T131920-jay-flowers
  - docscan-signal-classification-20260929T131920-jay-flowers-2
  - docscan-signal-classification-20260929T131926-jay-flowers
  - ci-toolchain-20261211T141913-jay-flowers
  - markdownlint-20261116T035629-jay-flowers
  - megalinter-20261116T035625-jay-flowers
  - quality-classify-signals-20260901T213127-jay-flowers
---

# docscan-signal-classification

## Carrying the classification key

`taxonomy.Signal` has only `Source`, `Weight`, `SourceFile`, `Excerpt`, and `Reasoning` fields, so it cannot carry the `(package, function, side_effect_type)` key that the merge step needs to group documentation-derived signals. [docscan-signal-classification-20260929T131920-jay-flowers]

Define a carrier in the deriving package, such as `docsignal.DerivedSignal`, with `Package`, `Function`, and `SideEffectType` fields and an embedded `taxonomy.Signal`. [docscan-signal-classification-20260929T131920-jay-flowers] This gives the merge step its grouping key without changing `taxonomy.Signal` or reusing `protocol.ClassifySignalData`. [docscan-signal-classification-20260929T131920-jay-flowers] This was a critical spec-review finding that blocked implementation of #285 until the key had a dedicated carrier. [docscan-signal-classification-20260929T131920-jay-flowers]

## Assigning source weights

Classify documentation by filename, not by proximity tier: files named `README*` map to `readme` (±15) regardless of priority, and all other docs map to `architecture_doc` (±25). [docscan-signal-classification-20260929T131926-jay-flowers] Sidecar overrides use ±30. [docscan-signal-classification-20260929T131926-jay-flowers]

The original priority-based rule grouped `PrioritySamePackage` and `PriorityModuleRoot` separately from `PriorityOther`, assigning two different weights to the same document class in contradictory acceptance scenarios. [docscan-signal-classification-20260929T131926-jay-flowers] The filename-based rule makes the weighting deterministic and brings every acceptance scenario into agreement with the weight table. [docscan-signal-classification-20260929T131926-jay-flowers]

## Integrating and reviewing classification

The `quality-classify-signals` OpenSpec change added an external protocol method incrementally: it inserted `classify_signals` into the existing `loadBatch` and `loadStreaming` flows without changing their signatures or the existing API surface. [quality-classify-signals-20260901T213127-jay-flowers] It followed established adapter patterns: one file per concern, graceful degradation, and passing configuration through dependency injection. [quality-classify-signals-20260901T213127-jay-flowers]

All 9 review council agents returned APPROVE on the first `/uf.unleash` iteration, with only 4 LOW informational findings. [quality-classify-signals-20260901T213127-jay-flowers] The review was supported by a proposal that documented constitution alignment, a design with 7 decisions and 5 risks, and 12 acceptance scenarios. [quality-classify-signals-20260901T213127-jay-flowers] The change added 20 tests across 3 packages at the unit, integration, and CLI levels. [quality-classify-signals-20260901T213127-jay-flowers] Pre-flight checks passed: the build succeeded, tests passed across 18 packages, and lint reported 0 issues. [quality-classify-signals-20260901T213127-jay-flowers]

## Linting in Gaze

When the local Go toolchain is newer than the `golangci-lint` binary's build version, the full-repository lint run can panic with `file requires newer Go version go1.26 (application built with go1.25)`. [docscan-signal-classification-20260929T131920-jay-flowers-2] Treat this as a pre-existing toolchain mismatch, not a branch regression. [docscan-signal-classification-20260929T131920-jay-flowers-2] Scope linting to specific packages instead of `./...`; for example, `golangci-lint run ./internal/adapter/... ./internal/protocol/...` reported zero issues. [docscan-signal-classification-20260929T131920-jay-flowers-2]

The same mismatch can fail CI before linting starts: Gaze PR #492 raised the `go` directive from 1.25.0 to 1.26.0 while the pinned `oxsecurity/megalinter` Go flavor v9.3.0 bundled a `golangci-lint` binary built with Go 1.25. [ci-toolchain-20261211T141913-jay-flowers] MegaLinter failed with `can't load config: the Go language version (go1.25) used to build golangci-lint is lower than the targeted Go version (1.26.0)` and reported zero lint findings; this was a toolchain capability failure, not a style regression. [ci-toolchain-20261211T141913-jay-flowers] The `CI OK` aggregate stayed green because MegaLinter was outside its `needs`, even though the advisory MegaLinter check could block merging. [ci-toolchain-20261211T141913-jay-flowers] When raising the module's Go floor, update the MegaLinter flavor SHA pin in the same PR to a release whose bundled `golangci-lint` was built with Go at or above the new floor. [ci-toolchain-20261211T141913-jay-flowers]

## Enforcing Markdown lint in MegaLinter

MegaLinter v9.3.0 registers markdownlint as a formatter, so Markdown violations default to non-blocking warnings; a green check alone does not prove they can block a merge. [megalinter-20261116T035625-jay-flowers] Set `MARKDOWN_MARKDOWNLINT_DISABLE_ERRORS: false` in `.mega-linter.yml`; the generic `DISABLE_ERRORS` and `DISABLE_ERRORS_IF_LESS_THAN` settings do not enforce this gate. [megalinter-20261116T035625-jay-flowers] This behavior surfaced while implementing Gaze issue #295, which reduced markdownlint noise from generated files. [megalinter-20261116T035625-jay-flowers]

To verify enforcement without leaving an intentional violation in the working tree, copy the repository, including `.git` and uncommitted changes, to a temporary directory. [megalinter-20261116T035625-jay-flowers] Run `npx mega-linter-runner@9.3.0 --flavor go -e ENABLE_LINTERS=MARKDOWN_MARKDOWNLINT` against the clean copy, then run it again after appending a bare triple-backtick fence to a linted file. [megalinter-20261116T035625-jay-flowers] The fence triggers one `MD040` finding that `APPLY_FIXES` cannot mask; the run with zero findings must be green and the run with one finding must be red. [megalinter-20261116T035625-jay-flowers] Keeping the probe scoped to markdownlint also avoids unrelated local gitleaks failures on secret-redaction test fixtures in fork-only Git history that is absent from CI. [megalinter-20261116T035625-jay-flowers]

## Reviewing Markdown auto-fixes

A scoped, 23-finding `markdownlint --fix` pass with markdownlint-cli2 v0.24.1 made documentation lint-clean while changing its meaning and rendering. [markdownlint-20261116T035629-jay-flowers] In `docs/concepts/scoring.md`, the pass escaped bare multiplication asterisks or reinterpreted them as emphasis markers on adjacent words, corrupting dimension notation such as `a*b`. [markdownlint-20261116T035629-jay-flowers] In `docs/guides/doc-annotations.md`, it altered the inner spacing of double-backtick code spans and broke their intended rendering. [markdownlint-20261116T035629-jay-flowers]

After any bulk Markdown auto-fix, review the full diff by hand, paying particular attention to math operators, words adjacent to emphasis markers, and code spans; green lint does not prove that meaning was preserved. [markdownlint-20261116T035629-jay-flowers] Scope auto-fixes to user-owned files: a repository-wide `--fix` can change byte-identical mirrors such as `internal/scaffold/assets/`, which mirrors `.opencode/`, and break `TestEmbeddedAssetsMatchSource`. [markdownlint-20261116T035629-jay-flowers]
