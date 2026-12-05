# Why

`gaze init --ci` writes one Node test step, `npm test -- --coverage`
(`internal/scaffold/assets/ci/gaze-ai-report-node.yml`).
That works only for vitest or jest. Most TypeScript repos Gaze
reports on use `bun:test` or `node:test`, and neither writes
coverage from `npm test -- --coverage`.

The jflowers/opencode-* plugins show the spread: 5 of 7 use
`bun:test`, one uses `node:test`, and one uses vitest.

The scaffolded workflow is the first CI file many adopters see.
When its test step produces no coverage, the downstream
`gaze report` job finds an empty report, and the adopter must
debug a silent mismatch between their runner and the scaffold.

# What Changes

- Teach `gaze init --ci` to pick the Node test and coverage step
  by detected test runner when the project is a Node project
  (`package.json` present, `go.mod` absent).
- Runner detection by filesystem and `package.json` signals:
  `bun.lockb` / `bun.lock` / `bunfig.toml` or `bun test` in
  `scripts.test` selects Bun; `node --test` in `scripts.test`
  selects node:test; everything else keeps the current
  vitest/jest step unchanged.
- New runner-specific CI workflow templates that write
  `coverage/lcov.info` at the path the report job already
  uploads. Bun's output has root-relative `SF` paths and `DA`
  line hits without `FN`/`FNDA` records; node:test's has both.
- Analyzer input is out of scope here: reading-stone reads only
  Istanbul `coverage/coverage-final.json` today. lcov support
  is being specified in zero-dot-force/reading-stone. Until it
  ships, Bun and node:test variants produce the same file the
  future analyzer will consume, and the change documents that
  dependency so adopters are not surprised by an empty report.

# Capabilities

## New Capabilities

None. Both requirements ship as a delta to the existing
`ci-scaffolding` capability — the house convention for
CI-scaffold requirements (see init-ci-scaffold,
ci-external-analyzer-support, and
gaze-init-ci-node-scaffolded-workflow-up).

## Modified Capabilities

- `ci-scaffolding`: Extended with runner detection
  (`SC-FR-001`) and runner-specific CI workflow templates
  (`SC-FR-002`) for the Node variant — Bun and node:test
  templates that write `coverage/lcov.info`, selected by the
  detected runner instead of emitting a single Node template.
  The Go and Python paths are unchanged.

## Removed Capabilities

None.

# Impact

- `internal/scaffold/`: runner detection helper, `ciContext`
  extension, template selection, new embedded CI workflow
  templates, and updated install/test rendering.
- `internal/scaffold/assets/ci/`: two new templates and the
  preserved default template.
- `docs/guides/ci-integration.md` and `docs/reference/cli/init.md`:
  Node CI scaffold documentation.
- Tests: detection matrix, golden-file, and e2e scaffold coverage
  for the new runners.

# Constitution Alignment

Assessed against the Unbound Force org constitution.

## I. Autonomous Collaboration

**Assessment**: PASS

The change preserves artifact-based collaboration. The scaffold
writes a self-contained caller workflow that other heroes
consume through the checked-in file, not runtime coupling. No
new inter-hero protocol is introduced.

## II. Composability First

**Assessment**: PASS

The Node scaffold path remains independently usable. Go and
Python scaffolding are untouched, and the new templates do not
introduce mandatory dependencies on Bun or node:test. Existing
Node projects that use vitest/jest see byte-identical output
unless they opt into the new runners.

## III. Observable Quality

**Assessment**: PASS

Generated workflows remain machine-parseable GitHub Actions
YAML with deterministic output. The report job still uploads
from the conventional `coverage/` path, so provenance of the
coverage artifact is preserved across runner variants.

## IV. Testability

**Assessment**: PASS

Runner detection will be a pure function of directory contents
and `package.json` scripts, exercised by table-driven unit
tests. Template rendering will be golden-file tested per
runner, and scaffold integration will be covered by existing
and new e2e cases. No external service is required.

Coverage evidence (Constitution Principle IV): enumerated from the
diff hunks, the functions added or extended by this change are
`detectNodeRunner`, `readPackageJSONTestScript`,
`ciTemplatePathForNodeRunner`, and `completeCIContext` — each
measured at 100.0% line coverage by `go tool cover -func`
(reproducible via `go test -race -count=1 -short -coverprofile` on
`./internal/scaffold/`) — plus `writeCIWorkflow`, extended with
the runner-selection lines (`ciTemplatePathForNodeRunner` dispatch
under `ciVariantNode`), which are exercised by the e2e
variant-scaffolding subtests; the function as a whole measures
86.7% because its two uncovered lines are pre-existing defensive
error branches (a stat failure other than not-exist, and an
embedded-template read failure) that predate this change and are
unreachable without corrupting the embedded FS.
`renderCIWorkflowTemplateForVariant` is untouched by this diff and
makes no coverage claim here. This is recorded evidence of the
shipped test depth, not an enforced gate: no CI step parses
per-function line coverage, and the repository's enforced ratchets
are the module-level Gaze gates (CRAPload, GazeCRAPload, average
contract coverage). The regression protection for these functions
is behavioral: `TestDetectNodeRunner` (the SC-FR-001 scenario
matrix — lockfiles, script substrings with each disjunct isolated,
non-string `scripts.test`, literal-data metacharacters,
precedence, malformed JSON), the per-variant golden-file
byte-identity tests, the `VariantYAMLStructure` table (YAML
validity, pinned action SHAs, report-only with-block shape, shared
fields — one row per Node runner variant and Python), the executed
staging contract (run verbatim for every Node runner variant), and
the e2e variant-scaffolding subtests (including malformed
`package.json` scaffolding successfully).

Contract coverage (checklist item 4): the change's observable side
effect is the CI workflow file write. The tests above assert on
the generated workflow's content — runner-specific install/test
commands, pinned action SHAs, `coverage/lcov.info` versus Istanbul
artifact paths, comment-only threshold inputs, and the shared
workflow sections — which is the contract coverage for this
change; the `VariantPinParity` test additionally ties the
templates' action pins to the reusable workflow they call, a
contract golden files cannot express.
