# gaze init

Scaffold OpenCode agent and command files into the current directory. After running this command, you can use the `/gaze` command in OpenCode to generate AI-powered quality reports.

## Synopsis

```bash
gaze init [flags]
```

## Arguments

This command takes no positional arguments. It always operates on the current working directory.

## Flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--force` | `bool` | `false` | Overwrite all scaffolded files — the nine `.opencode/` assets even when their content is identical, and the CI workflow when run with `--ci`. Without this flag, `.opencode/` files update automatically when their content differs; only the user-owned CI workflow needs `--force` to be regenerated. |
| `--ci` | `bool` | `false` | Also scaffold `.github/workflows/gaze-ai-report.yml`, a starter caller for gaze's reusable AI-report workflow, and `.github/workflows/gaze-gate.yml`, a caller for the reusable PR gate (pins `>= v2.11.0`). Scaffolds a Go caller when `go.mod` is present, a Node caller (TypeScript analyzer) when `package.json` is present, or a Python caller when `pyproject.toml` is present; skipped with a warning when none are found. |
| `--gaze-version` | `string` | `""` | Gaze release tag pinning the scaffolded CI workflow's `uses:` reference. Validated as `>= v2.3.0` for Go and `>= v2.7.0` for Node/Python (the first release whose reusable workflow defines the analyzer inputs their templates pass). Requires `--ci`. |

## Scaffolded Files

The `init` command creates 9 files with the following directory structure:

```text
.opencode/
├── agents/
│   ├── gaze-reporter.md          # AI agent prompt for quality reporting (tool-owned)
│   ├── gaze-test-generator.md    # Test generation agent
│   └── divisor-gaze-testing.md   # Test-quality reviewer persona for review councils
├── commands/
│   ├── gaze.md                   # /gaze command definition (tool-owned)
│   ├── gaze-fix.md               # /gaze fix command definition
│   └── speckit.testreview.md     # /speckit.testreview command definition
├── dcp.jsonc                     # DCP context-preservation configuration
└── references/
    ├── example-report.md         # Canonical example output for the reporter
    └── doc-scoring-model.md      # Document-enhanced classification scoring model
```

### File Ownership Model

All nine `.opencode/` files scaffolded by `init` are tool-owned. The only user-owned scaffold output is the CI workflow that `--ci` writes (see [CI Workflow Scaffolding](#ci-workflow-scaffolding)):

- **Tool-owned files** (everything under `references/`, plus `agents/gaze-reporter.md`, `agents/gaze-test-generator.md`, `agents/divisor-gaze-testing.md`, `commands/gaze.md`, `commands/gaze-fix.md`, `commands/speckit.testreview.md`, and `dcp.jsonc`): Updated automatically on `gaze init` if the content has changed, and reported as `updated`. These files are maintained by Gaze and should not be manually edited — local customizations to any of them, including `commands/gaze.md`, are overwritten.
- **Escape hatch for customized commands:** gaze only ever writes the nine embedded `.opencode/` paths, so any other path under `.opencode/` is yours. To keep a customized `/gaze` command, name it `commands/gaze-local.md`: OpenCode maps it to `/gaze-local`, and gaze never writes that path, even under `--force`. When `commands/gaze.md` is updated, the init summary ends with a tip naming this escape hatch.

### Divisor Review-Config Registration

When run in a project that already uses unbound-force tooling (a `.uf/` directory exists), `gaze init` also registers the `divisor-gaze-testing` persona in the existing review configuration: it appends the reviewer entry to `.uf/reviewer-capabilities.yaml` and swaps the generic `divisor-testing` advisor for `divisor-gaze-testing` in the `code`, `spec`, `triage`, and `feedback` advisor lists of `.uf/review-matrix.yaml` (a matrix missing any of the four lists is skipped with a warning). The merge is idempotent, comment-preserving, and never creates `.uf` files — projects without a `.uf/` directory get a notice instead.

`gaze init` also removes a legacy `.opencode/agents/reviewer-testing.md` when its content carries the gaze version marker (`<!-- scaffolded by gaze ... -->`) — the file was superseded by `agents/divisor-gaze-testing.md`. Marker-less (user-customized) copies are left untouched.

## CI Workflow Scaffolding

The `--ci` flag additionally scaffolds `.github/workflows/gaze-ai-report.yml`: a self-contained starter workflow for gaze's [reusable AI-report workflow](https://github.com/unbound-force/gaze/blob/main/.github/workflows/reusable_gaze_ai_report.yml). Plain `gaze init` is unchanged — the flag is purely additive.

The generated workflow owns both halves of the pipeline. The exact toolchain depends on the detected project marker:

- **Go** (`go.mod`): `test` job checks out, `setup-go` (from `go` directive), `go test -race -count=1 -short -coverprofile=coverage.out ./...`, upload `coverage.out`
- **Node** (`package.json`, no `go.mod`): `setup-node` (24) and `npm ci`
  by default (`npm test -- --coverage` for vitest/jest), with runner-aware
  variants — Bun (`bun.lockb` / `bun.lock` / `bunfig.toml` or `bun test` /
  `bun --bun` in `scripts.test`): `setup-bun` → `bun install --frozen-lockfile` →
  `bun test --coverage --coverage-reporter=lcov`; `node:test`
  (`node --test` in `scripts.test`): `mkdir -p coverage && node --test
  --experimental-test-coverage --test-reporter=lcov
  --test-reporter-destination=coverage/lcov.info` (the mkdir is required:
  Node's test runner does not create parent directories for the reporter
  destination) — staged `coverage/` upload under `$RUNNER_TEMP` and caller
  passes `analyzer: gaze-analyzer-typescript`, `packages: ./src/...`,
  `node-version: "24"`, `setup: npm ci && npm run build && npm link` (Bun:
  `setup: npm install && npm run build && npm link`, since `npm ci`
  requires a `package-lock.json` a Bun-first project does not carry); Bun
  and node:test write `coverage/lcov.info` (Bun without `FN`/`FNDA`
  records) where the report job stages it, and the report is empty until
  the analyzer supports lcov
- **Python** (`pyproject.toml`, no `go.mod`/`package.json`): `setup-python` (3.12), `pip install -e . && pip install pytest pytest-cov`, `pytest --cov`, upload `coverage.xml`; caller passes `analyzer: gaze-analyzer-python`, `packages: ./src/...`, `python-version: "3.12"`, `setup: pip install -e .` (installs the analyzer in the report job)

A `gaze-ai-report` job then calls `unbound-force/gaze/.github/workflows/reusable_gaze_ai_report.yml@<version>` with the coverage artifact and the `OPENCODE_CONFIG_CONTENT` secret.

Behavior details:

- **Report-only by default.** The threshold inputs (`max-crapload`, `max-gaze-crapload`, `min-contract-coverage`) are emitted commented out; the workflow exits 0 until a human chooses values and uncomments them. Governance gates belong to the repository owner, not the scaffolder.
- **User-owned.** The workflow is never overwritten by later `gaze init --ci` runs (skip-if-present); only `--force` regenerates it, so threshold edits survive re-scaffolding.
- **Version pinning.** The `uses:` reference is pinned to the gaze release tag resolved from the running binary's build-time version and validated against the detected caller's floor: `>= v2.3.0` for Go (the first release containing the reusable workflow) and `>= v2.7.0` for Node/Python (the first release whose reusable workflow defines the analyzer inputs their templates pass). Dev builds (and any version below that floor) fail closed with an error instead of writing an unusable pin. `--gaze-version` overrides the pin with the same validation; it is rejected without `--ci`, since it affects only the CI scaffolding.
- **Go version from `go.mod`.** For Go callers, the workflow's `setup-go` version is read from the module's `go` directive and validated before substitution — never passed through verbatim. When the directive is absent, unreadable, or malformed, the workflow falls back to the reusable workflow's default (`1.27`) with a warning. Node/Python callers use fixed toolchain versions (`24` / `3.12`).
- **Project marker required.** The caller workflow analyzes from the repository root. When no recognized marker (`go.mod`, `package.json`, `pyproject.toml`) exists at the root, CI scaffolding is skipped with a distinct, non-fatal warning and the `.opencode/` scaffolding proceeds unchanged.

After a successful `--ci` run, the console prints a **CI next steps** section: the `gh secret set OPENCODE_CONFIG_CONTENT` one-liner (with a `jq -c .` minify tip — GitHub's multiline secret masking is unreliable), the second-secret pointer for masking API-key fragments echoed into logs, and a paste-able prompt for choosing initial threshold values from a baseline report. When the gate was scaffolded, a second section points to making its `Gaze Gate / Gaze Gate` check required.

### PR gate workflow

Next to the AI report, `--ci` also writes `.github/workflows/gaze-gate.yml`, a caller for gaze's [reusable PR gate](../../guides/ci-integration.md#pr-gate-reusable-workflow). The gate needs no secrets and judges only what each pull request changed, against its base commit. Its `test` job is a matrix over `side: [pr, base]` that runs the variant's test command, the same one the AI report's `test` job runs, at the pull request and at its base commit. It uploads `coverage-pr` and `coverage-base`. The `gaze-gate` job then calls `unbound-force/gaze/.github/workflows/reusable_gaze_gate.yml@<version>` with both artifacts (and, for Node and Python, the same analyzer inputs as the AI report).

- **Runs on `pull_request` only**, since the gate needs a base commit to compare against.
- **Cannot be silently skipped.** The `gaze-gate` job runs with `if: ${{ !cancelled() }}`, so a failed test job fails the gate on the missing coverage instead of skipping it. A skipped required check counts as passing.
- **Whole-repository limits stay opt-in.** `max-crapload`, `max-gaze-crapload`, and `min-contract-coverage` are emitted commented out.
- **User-owned**, like the AI report: skipped when present and regenerated only with `--force`.
- **Version floor `v2.11.0`**, the first release that ships the reusable gate. A pin below it still scaffolds the AI report, prints a note naming the floor, and skips only the gate.

## Configuration Interaction

This command does not read `.gaze.yaml`.

## Examples

### Initialize OpenCode integration

```bash
cd /path/to/your/go/project
gaze init
```

```text
Notice: no .uf directory found; skipping Divisor review-config registration.
Gaze never creates .uf files; unbound-force projects register the persona automatically.

Gaze OpenCode integration initialized:
  created: .opencode/agents/divisor-gaze-testing.md
  created: .opencode/agents/gaze-reporter.md
  created: .opencode/agents/gaze-test-generator.md
  created: .opencode/commands/gaze-fix.md
  created: .opencode/commands/gaze.md
  created: .opencode/commands/speckit.testreview.md
  created: .opencode/dcp.jsonc
  created: .opencode/references/doc-scoring-model.md
  created: .opencode/references/example-report.md

Run /gaze for quality reports and /speckit.testreview for testability analysis.
```

### Re-initialize (update tool-owned files)

```bash
gaze init
```

On subsequent runs, all nine `.opencode/` files are updated when their content has changed and skipped when identical — `--force` is never needed to receive updates. When `commands/gaze.md` is updated, the summary ends with a tip naming the `commands/gaze-local.md` escape hatch:

```text
Gaze OpenCode integration initialized:
  skipped: .opencode/agents/divisor-gaze-testing.md (already exists)
  ...
  updated: .opencode/commands/gaze.md (content changed)

Run /gaze for quality reports and /speckit.testreview for testability analysis.
Tip: commands/gaze.md is tool-owned; to keep a customized /gaze command, name it commands/gaze-local.md (gaze never writes that path).
```

The CI workflow is the one scaffold output that does not update automatically: an existing workflow is skipped on `gaze init --ci` runs, and `--force` regenerates it. In projects with a `.uf/` directory, the persona registration is idempotent (already-registered files are not rewritten), and a gaze-marked legacy `.opencode/agents/reviewer-testing.md` orphan is removed with a `removed:` summary line.

### Force overwrite all files

```bash
gaze init --force
```

Overwrites all nine `.opencode/` assets even when their content is identical, and regenerates an existing CI workflow when run with `--ci`. Non-embedded paths such as `commands/gaze-local.md` are never written, even under `--force`.

### Scaffold the CI workflow

```bash
cd /path/to/your/go/project
gaze init --ci
```

In addition to the nine `.opencode/` files, this writes `.github/workflows/gaze-ai-report.yml` and `.github/workflows/gaze-gate.yml`, then prints the CI next-steps guidance:

```text
Gaze OpenCode integration initialized:
  created: .opencode/agents/divisor-gaze-testing.md
  ...
  created: .github/workflows/gaze-ai-report.yml
  created: .github/workflows/gaze-gate.yml

Run /gaze for quality reports and /speckit.testreview for testability analysis.

CI next steps for .github/workflows/gaze-ai-report.yml:

1. Store your opencode configuration as the OPENCODE_CONFIG_CONTENT secret:

     gh secret set OPENCODE_CONFIG_CONTENT < opencode-config.json
...
```

A dev build (or any version below `v2.3.0`) fails closed instead of writing an unusable pin:

```text
Error: gaze version "dev" cannot pin the CI workflow: the reusable AI-report workflow first ships in v2.3.0; install gaze from a release tag (>= v2.3.0) or pass --gaze-version
```

In a Node or Python project, the floor is higher — the analyzer inputs the caller template passes first ship in `v2.7.0` — so a pin below that release fails closed the same way:

```text
Error: gaze version "v2.6.0" cannot pin the Node CI workflow: its analyzer inputs first ship in v2.7.0; install gaze from a release tag (>= v2.7.0) or pass --gaze-version
```

Pass `--gaze-version v2.10.0` to pin an explicit release tag.

## See Also

- [OpenCode Integration](../../guides/opencode-integration.md) — how to use `/gaze` after initialization
- [CI Integration](../../guides/ci-integration.md) — the reusable AI-report workflow the scaffolded caller invokes
- [`gaze report`](report.md) — the CLI equivalent of the `/gaze` OpenCode command
