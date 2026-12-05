<!--
  [P] marks tasks eligible for parallel execution.
  Add [P] when a task: (a) touches different files from
  other [P] tasks in the group, (b) has no dependency
  on prior tasks in the group, (c) can safely execute
  without ordering constraints.
  Do NOT add [P] when tasks modify the same file —
  parallel workers will cause merge conflicts.
  Tasks without [P] run sequentially first, then [P]
  tasks run in parallel.
-->

## 1. Runner detection

- [x] 1.1 Add `nodeRunner` enum, `detectNodeRunner` helper, and `nodeRunner` field on `ciContext` in `internal/scaffold/` — pure function of target directory contents and `package.json` `scripts.test`, precedence: Bun (lockfiles `bun.lockb`/`bun.lock`/`bunfig.toml` or `bun test` in scripts) then node:test (`node --test`), else default; malformed JSON falls through to default. (SC-FR-001)
- [x] 1.2 Unit tests for `detectNodeRunner` in `internal/scaffold/` (lockfile matrix, script substrings, both-signal precedence, missing/malformed `package.json`, non-Node directory fallthrough). (SC-FR-001)

## 2. CI workflow templates

- [x] 2.1 Add embedded templates `internal/scaffold/assets/ci/gaze-ai-report-node-bun.yml` and `gaze-ai-report-node-test.yml` with runner-specific setup/install/test steps writing `coverage/lcov.info`; preserve shared sections (triggers, permissions, concurrency, stage/upload, `gaze-ai-report` job). (SC-FR-002)
- [x] 2.2 Wire template selection by `ciContext.nodeRunner` (extend `ciTemplatePathForVariant` or add `ciTemplatePathForNodeRunner`, thread runner through `Run` and `completeCIContext`); default runner keeps byte-identical `gaze-ai-report-node.yml` output. (SC-FR-002)
- [x] 2.3 Golden-file tests for the two new templates (render inputs `v2.7.1`/`24`, YAML structure, shared-field parity, runner-specific steps) and regression that default template is unchanged. (SC-FR-002)

## 3. Integration and documentation

- [x] 3.1 E2E scaffold tests for Node runner variants: temp dir with `package.json` + marker per runner (Bun lock, node:test script, vitest default) asserting the generated workflow contains the expected install/test strings; skip-if-present and `--force` overwrite still honored. (SC-FR-001, SC-FR-002)
- [x] 3.2 Update `docs/guides/ci-integration.md` and `docs/reference/cli/init.md` with runner variants, detection signals, and the `coverage/lcov.info` / analyzer lcov note; add `originating_issue: 466` to `.openspec.yaml`. (SC-FR-003)
- [x] 3.3 Constitution alignment verification: confirm Autonomous Collaboration, Composability First, Observable Quality, and Testability remain PASS with the new runners. (proposal Constitution Alignment)

