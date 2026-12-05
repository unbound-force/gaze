## Context

The Node CI scaffold (`internal/scaffold/assets/ci/gaze-ai-report-node.yml`)
currently assumes `npm ci` + `npm test -- --coverage`. That matches vitest
and jest, which understand `--coverage` and emit Istanbul
`coverage/coverage-final.json`. Bun and `node:test` emit coverage
differently: Bun via `bun test --coverage --coverage-reporter=lcov` and
`node:test` via `node --test --experimental-test-coverage --test-reporter=lcov
--test-reporter-destination=coverage/lcov.info`. Both write
`coverage/lcov.info` at the path the report job already stages and uploads.

Detection must be filesystem-only (no shell, no install), and must not change
the Go or Python scaffold paths. Issue #425 proposes lockfile-aware install
detection; this change owns runner-aware coverage-step selection and may also
cover the Bun install step that the runner implies, so the two changes do not
need to ship in lockstep.

## Goals / Non-Goals

### Goals

- Pick the Node CI test step by detected runner with no user flags.
- Preserve byte-identical output for existing vitest/jest projects.
- Keep detection pure and table-testable; keep templates golden-file tested.
- Document the analyzer dependency: until reading-stone consumes lcov, Bun
  and node:test produce the right file but the report will be empty.

### Non-Goals

- Teaching the analyzer to read lcov (tracked in reading-stone).
- Supporting pnpm/yarn install variants beyond what runner detection implies.
- Runtime coverage-format conversion in the scaffold.

## Decisions

### D1: Runner is a sub-variant of the Node CI variant

`detectCIWorkflowVariant` continues to return `ciVariantNode` for any
`package.json` project. A second detection, `detectNodeRunner`, runs only
inside that branch and returns `nodeRunnerBun`, `nodeRunnerNodeTest`, or
`nodeRunnerDefault` (vitest/jest). The top-level variant enum stays three
values; the runner enum lives beside it. This keeps the existing variant
floor logic (`minAnalyzerWorkflowTag`) and Go/Python paths untouched, and
keeps the runner concern isolated to where it matters.

### D2: Detection precedence favours filesystem locks, then scripts

1. Bun if `bun.lockb`, `bun.lock`, or `bunfig.toml` exists at the target root,
   or if `package.json` `scripts.test` contains `bun test` or `bun --bun`.
2. Else node:test if `scripts.test` contains `node --test`.
3. Else default (vitest/jest).

Filesystem locks are authoritative because they are hard to fake; scripts
cover projects that invoke Bun without committing a lock. The script check is
a substring containment on the raw `scripts.test` string, case-sensitive, and
limited to the `test` script only (not all scripts). A project that matches
both is classified as Bun — Bun projects that wrap `node --test` are rare,
and Bun's coverage tooling is the more specific signal.

`package.json` absence or an unreadable `scripts.test` falls through to
default; a malformed JSON falls through with no error — scaffold must not
fail on a broken manifest, it just loses the runner hint.

### D3: Three embedded templates

Add `gaze-ai-report-node-bun.yml` and `gaze-ai-report-node-test.yml`
alongside the existing `gaze-ai-report-node.yml`. `ciTemplatePathForVariant`
becomes `ciTemplatePathForNodeRunner` when the variant is Node, or a single
helper that takes `(variant, runner)` and returns the right path. Each
template is complete and self-contained, not fragments, so golden-file tests
and the YAML parser exercise the whole workflow. This mirrors the existing
`ciWorkflowTemplatePath` / `ciWorkflowNodeTemplatePath` /
`ciWorkflowPythonTemplatePath` triad.

Bun template: `oven-sh/setup-bun` + `bun install --frozen-lockfile` +
`bun test --coverage --coverage-reporter=lcov`. node:test template:
`node --test --experimental-test-coverage --test-reporter=lcov
--test-reporter-destination=coverage/lcov.info`. Both write
`coverage/lcov.info`; the existing staging (`mkdir -p $RUNNER_TEMP/gaze-artifact
&& cp -r coverage ...`) and upload steps are reused verbatim.

### D4: ciContext carries the runner, not a new top-level variant

`ciContext` gains a `nodeRunner` field (typed `nodeRunner`). `completeCIContext`
sets it only when `variant == ciVariantNode`; `renderCIWorkflowTemplateForVariant`
remains pure and takes `ci ciContext` as before. The variant floor
(`minAnalyzerWorkflowTag`) is selected by `ciVariantNode` alone, so runner
does not affect version validation. This keeps the release gate
(`validate-workflow-floor.sh`) unchanged — it greps `minWorkflowTag` and
`minAnalyzerWorkflowTag` only.

### D5: No install-step lockfile expansion beyond Bun

This change handles `bun install --frozen-lockfile` for the Bun runner
because it is implied by the runner and has no other home. Generic
package-manager detection (`package-lock.json` vs `pnpm-lock.yaml` vs
`yarn.lock`) stays with issue #425. If #425 lands first, this change
rebases onto it; if it lands second, it is a no-op for non-Bun projects.

## Risks / Trade-offs

- **Analyzer gap**: Bun and node:test workflows produce `coverage/lcov.info`
  correctly, but reading-stone ignores it until lcov support ships. The scaffold
  docs and the workflow header comment must state that the report will be
  empty until the analyzer update, so adopters are not misled. This is an
  accepted trade-off: shipping the workflow now unblocks adopters who pin
  reading-stone once it lands.

- **False Bun detection**: `bun test` substring could match a comment in a
  non-Bun `scripts.test` value. Mitigated by the narrow precedence — only Bun
  triggers this — and by the escape hatch: the workflow is user-owned and
  `--force` rewrites it after adoption.

- **Template drift**: Three templates must stay in sync for shared sections
  (triggers, permissions, concurrency, report job). Mitigated by golden-file
  tests that parse YAML structure and assert shared fields across all Node
  templates.
