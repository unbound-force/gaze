# CI Integration

Integrate Gaze into your CI pipeline to enforce code quality thresholds on every push and pull request. This guide covers GitHub Actions — the same patterns apply to any CI system that runs shell commands.

For a check you can make required, use the [PR gate](#pr-gate-reusable-workflow). It needs no AI and no secrets, and it fails only on what the pull request changed: a new function over the threshold, or a function made worse past it.

## How It Works

Gaze's CI integration follows a three-step pattern:

1. **Run tests** with `-coverprofile` to generate a coverage profile
2. **Run [`gaze report`](../reference/cli/report.md)** with `--coverprofile` to reuse that profile (avoiding a second test run)
3. **Enforce thresholds** with `--max-crapload`, `--max-gaze-crapload`, and `--min-contract-coverage`

When any threshold is exceeded, Gaze exits non-zero and prints a one-line summary to stderr:

```text
CRAPload: 12/10 (FAIL) | GazeCRAPload: 3/5 (PASS) | ContractCoverage: 45.2%/60.0% (FAIL)
```

Without threshold flags, Gaze always exits 0 (report-only mode).

## Minimal Example

This workflow runs tests, generates a coverage profile, and enforces quality thresholds — no AI adapter required:

```yaml
name: Quality Gate

on:
  push:
    branches: [main]
  pull_request:
    branches: [main]

jobs:
  quality:
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v7
        with:
          go-version: "1.27"
          # setup-go v7 sets GOTOOLCHAIN=local: fetch the newest 1.27.x,
          # since building gaze needs Go 1.27.5 or newer.
          check-latest: true

      - name: Build Gaze
        run: go build -o gaze ./cmd/gaze

      - name: Test with coverage
        run: go test -race -count=1 -short -coverprofile=coverage.out ./...

      - name: Gaze threshold check
        run: |
          ./gaze report ./... \
            --format=json \
            --coverprofile=coverage.out \
            --max-crapload=10 \
            --max-gaze-crapload=5 \
            --min-contract-coverage=60
```

Key points:

- **`--format=json`** skips the AI formatting step entirely — no API keys needed
- **`--coverprofile=coverage.out`** reuses the profile from the test step, so tests run only once
- **Threshold flags** cause a non-zero exit when limits are exceeded, failing the CI step

## Full Example with AI Reports

This workflow adds an AI-powered quality report that appears in the GitHub Actions Step Summary. This is the manual path; for less maintenance, prefer the [Reusable Workflow](#reusable-workflow) below, which centralizes the opencode installation and provider configuration:

```yaml
name: Test & Quality

on:
  push:
    branches: [main]
  pull_request:
    branches: [main]

jobs:
  test:
    runs-on: ubuntu-latest
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v7
        with:
          go-version: "1.27"
          # setup-go v7 sets GOTOOLCHAIN=local: fetch the newest 1.27.x,
          # since building gaze needs Go 1.27.5 or newer.
          check-latest: true

      - name: Build
        run: go build -o gaze ./cmd/gaze

      - name: Test
        run: go test -race -count=1 -short -timeout 15m -coverprofile=coverage.out ./...

      # PR-safe threshold check (no secrets required)
      - name: Gaze threshold check
        run: |
          ./gaze report ./... \
            --format=json \
            --coverprofile=coverage.out \
            --max-crapload=38 \
            --max-gaze-crapload=6 \
            --min-contract-coverage=8 \
            > /dev/null

      # AI report — push-only in this example; the reusable workflow
      # also runs it on same-repo PRs
      - name: Install OpenCode
        if: github.event_name == 'push'
        run: npm install -g opencode-ai@1.19.0

      - name: Gaze quality report
        if: github.event_name == 'push'
        env:
          OPENCODE_API_KEY: ${{ secrets.OPENCODE_API_KEY }}
        run: |
          ./gaze report ./... \
            --ai=opencode \
            --model=opencode/claude-sonnet-4-6 \
            --coverprofile=coverage.out \
            --max-crapload=38 \
            --max-gaze-crapload=6 \
            --min-contract-coverage=8
```

This pattern splits the quality gate into two steps:

1. **Threshold check** (`--format=json`) — runs on every PR, no secrets needed, fails the build if thresholds are exceeded
2. **AI report** (`--ai=opencode`) — runs on push to main only in this example (gated on `github.event_name == 'push'`); the [Reusable Workflow](#reusable-workflow) also runs it on same-repo PRs, where org secrets resolve. Requires an API key secret. The adapter supplies only the summary and recommendations, which Gaze validates and renders into the deterministic report, producing a human-readable Step Summary

## Deterministic Reports and AI Judgment

Gaze renders every report section itself: the tables, metrics, grades, and
deterministic recommendations come from the analysis data, so identical data
always produces identical output. In text mode the AI adapter adds only two
things — a plain-prose summary and a prioritized recommendation list — as strict
JSON that Gaze validates before rendering.

That gives CI two useful properties:

- **No secret needed for a full report.** `--format=markdown` produces the
  complete report, including the Overall Health scorecard, without installing or
  calling an AI provider:

  ```yaml
  - name: Gaze report
    run: ./gaze report ./... --format=markdown --coverprofile=coverage.out
  ```

- **Invalid judgment fails loudly.** Gaze validates the adapter's answer against
  a fixed contract: one JSON object with an English summary of 1–1,200
  characters and 1–5 recommendations of at most 400 characters each. A rejected
  answer exits non-zero even when every threshold passes, and the deterministic
  report plus a `> ⚠️ AI narrative rejected:` callout are still written to
  stdout and the step summary. A run never passes on narration alone.

`gaze report` always uses its built-in report-mode prompt. A local
`.opencode/agents/gaze-reporter.md` is ignored — Gaze prints a one-line notice
to stderr — so a project-customized agent cannot change CI output.

The [Reusable Workflow](#reusable-workflow) has this behavior from v2.4.0, the
first release that contains it. Its `gaze-version` default is `v2.10.0`. A
caller that pins `uses:` below `@v2.4.0`, or passes an older `gaze-version`,
installs a binary whose adapter output is not validated. (Gaze's own CI
dogfoods the reusable workflow with `build-from-source: true`, so it always
reports with the commit under test.)

## Reusable Workflow

Gaze publishes a provider-agnostic reusable workflow at
[`.github/workflows/reusable_gaze_ai_report.yml`](https://github.com/unbound-force/gaze/blob/main/.github/workflows/reusable_gaze_ai_report.yml)
so consumers don't have to duplicate the opencode installation and provider
configuration machinery. The caller supplies a coverage profile artifact (plus
optional model and thresholds); the entire opencode configuration — provider,
model, permissions, and API key — arrives through a single secret, so the
consumer controls the whole configuration. The workflow installs pinned
toolchains, runs `gaze report --ai=opencode`, and enforces the supplied
thresholds. Unset thresholds are report-only from v2.7.1: on earlier tags an
unset threshold input arrives as `0` and is enforced, so a caller pinned below
`@v2.7.1` that sets no thresholds fails on any project with a CRAPload above 0.

### Inputs and secrets

| Input | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `model` | string | no | — | Optional model override; when unset, opencode uses the config's top-level `model`. |
| `coverage-artifact` | string | yes | — | Artifact name (uploaded earlier in the same run) containing the coverprofile. |
| `coverprofile` | string | no | `coverage.out` | Path to the coverprofile after artifact extraction, relative to the workspace root; must match the artifact's internal layout. |
| `max-crapload` | number | no | `-1` | Fail when the CRAPload exceeds this value. A negative value means unset: the flag is omitted and the report is report-only for this threshold. `0` is a live threshold. |
| `max-gaze-crapload` | number | no | `-1` | Fail when the GazeCRAPload exceeds this value. A negative value means unset: the flag is omitted and the report is report-only for this threshold. `0` is a live threshold. |
| `min-contract-coverage` | number | no | `-1` | Fail when average contract coverage falls below this percentage. A negative value means unset: the flag is omitted and the report is report-only for this threshold. `0` is a live threshold. |
| `opencode-version` | string | no | `1.19.0` | opencode-ai npm version to install. |
| `gaze-version` | string | no | `v2.10.0` | gaze release tag to install. Ignored when `build-from-source` is `true`. |
| `build-from-source` | boolean | no | `false` | Build gaze from the checked-out tree instead of installing `gaze-version`. Intended only for the gaze repository's own dogfood job; fails unless the checked-out module is `github.com/unbound-force/gaze/v2`. |
| `go-version` | string | no | `1.27` | Go toolchain version for the report job. |
| `analyzer` | string | no | `""` | External analyzer binary (e.g. `gaze-analyzer-typescript`, `gaze-analyzer-python`). When set, the report runs `gaze report <packages> --analyzer=<analyzer>` and `coverprofile` is omitted — the analyzer reads coverage from the artifact contents. |
| `language` | string | no | `""` | Language override passed as `--language` when non-empty. |
| `packages` | string | no | `./...` | Package pattern to analyze (e.g. `./src/...` to exclude scaffolded `.opencode/` code). Replaces the hard-coded `./...` positional argument. |
| `setup` | string | no | `""` | Optional shell snippet run before the report to install/link the analyzer (e.g. `npm ci && npm run build && npm link`). |
| `node-version` | string | no | `""` | Node.js version for `setup-node` (e.g. `24`). When empty, the step is skipped. |
| `python-version` | string | no | `""` | Python version for `setup-python` (e.g. `3.12`). When empty, the step is skipped. |

Secret `opencode-config` (optional): the consumer's entire strict-JSON
opencode configuration — provider, model, permissions, and the literal API
key. The workflow exports it verbatim to the report step as
`OPENCODE_CONFIG_CONTENT`. Because the config carries key material, keep it
in an org- or repo-level secret (never in a workflow file) and include
permission denials so the report step cannot edit files or reach the network
beyond the provider call:

```json
{
  "model": "enmaas/rits/zai-org/glm-5-3",
  "permission": { "edit": "deny", "bash": "deny", "webfetch": "deny", "websearch": "deny" },
  "provider": {
    "enmaas": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "EnMaaS",
      "options": {
        "baseURL": "https://api.enmaas.devshift.net/v1",
        "apiKey": "<LITERAL API KEY>"
      },
      "models": {
        "rits/zai-org/glm-5-3": {
          "name": "GLM 5.3",
          "limit": { "context": 262144, "output": 65536 }
        }
      }
    }
  }
}
```

The value must be strict JSON (no comments). The `apiKey` is the literal key:
the config is injected as one unit, so there is no separate env-var secret to
resolve. Any custom opencode provider works; the workflow does not hardcode
one. The trade-off is that the config leaves code review — it is a write-only
secret controlled by the org or repo administrator.

When `opencode-config` is unavailable (for example on fork PRs, where secrets
are never exposed), the workflow downloads the artifact and installs gaze,
then skips the opencode install and report with a notice — so every run that
reaches the job still validates the artifact handoff, including that the
coverprofile file exists inside the downloaded artifact. On non-fork runs
where the secret is missing, the skip step emits a warning annotation
pointing at the secret name and scope.

### Secret hygiene and stderr redaction

The `opencode-config` secret embeds the literal API key inside a larger JSON
document. GitHub's automatic masking hides the full secret value in job logs,
but a bare key fragment echoed on its own — for example, an AI CLI printing a
config parse error — would appear unmasked. Two defense-in-depth layers
address this: gaze scrubs adapter stderr before surfacing it, and you can
register the bare key for platform-side masking in the calling job.

When `gaze report` surfaces the AI CLI's stderr in an error message, gaze
first replaces every sensitive inherited env-var value with a
`[REDACTED:<VAR_NAME>]` marker — for example,
`[REDACTED:OPENCODE_CONFIG_CONTENT]`. Both surfacing paths are covered:
adapter-failure errors and empty-output errors each embed up to 512 bytes of
child stderr. A value is scrubbed when its variable name contains `KEY`,
`TOKEN`, `SECRET`, or `CONFIG_CONTENT` (case-insensitive), or when the value
is at least 32 bytes long regardless of name — so the whole
`OPENCODE_CONFIG_CONTENT` document is caught by both rules. The marker names
the variable — env-var names are not secret — keeping the error diagnosable.
The scrub runs on the full stderr buffer before the 512-byte truncation, so a
value straddling the truncation boundary cannot leak a prefix.

The scrub is verbatim-value replacement, so it has known limits. Values
shorter than 4 bytes are never replaced — replacing them would garble the
surrounding error text — and oddly-named secrets below the 32-byte threshold
are not caught. The bare `apiKey` inside the config is not an env-var value
by itself, so an echo of that fragment alone evades the scrub, as does a
transformed value — a child process that base64-encodes or rewraps the
secret. The second-secret pattern below closes the fragment gap at the
platform layer; transformed values remain a residual risk.

Register the bare API key as a second secret — for example, `OPENCODE_API_KEY`
— and reference it in an unused env var on any step of the calling job.
GitHub then masks verbatim occurrences of the bare key anywhere in that job's
logs, covering fragment echoes the scrub cannot see:

```yaml
- name: Test with coverage
  run: go test -race -count=1 -short -coverprofile=coverage.out ./...
  env:
    # Unused by the step: referencing the bare key registers it
    # with GitHub's log masking for the job.
    OPENCODE_API_KEY_MASK: ${{ secrets.OPENCODE_API_KEY }}
```

Prefer a single-line strict-JSON value for the `opencode-config` secret.
GitHub's multiline secret masking is unreliable, so a pretty-printed config
echoed into a log may appear unmasked; gaze's byte-exact scrub is unaffected
by line breaks, so the single-line shape costs nothing. Minify the JSON
before storing it — `jq -c .` emits the single-line form. The pretty-printed
example above is for readability; the actual secret value you store should be
the same JSON minified to one line. See
[Troubleshooting](#troubleshooting) for validating the config with `jq`
before storing it.

### Scaffolded install: `gaze init --ci`

The preferred adoption path is to let gaze generate the caller workflow for
you:

```bash
gaze init --ci
```

In a repository with a recognized project marker at the root, this writes
`.github/workflows/gaze-ai-report.yml` — a self-contained caller that owns
its own `test` job and calls the reusable workflow with the coverage
artifact and the `OPENCODE_CONFIG_CONTENT` secret:

- **Go** (`go.mod` present): checkout → `setup-go` (version from `go` directive) → `go test -race -count=1 -short -coverprofile=coverage.out ./...` → upload `coverage.out`
- **Node** (`package.json` present, no `go.mod`): checkout → setup and test
  steps chosen by detected runner (see Runner variants below) → stage
  `coverage/` under `$RUNNER_TEMP` (outside the workspace, outside hidden
  paths) before upload, preserving the `coverage/` prefix in the artifact;
  caller passes `analyzer: gaze-analyzer-typescript`, `packages: ./src/...`,
  `node-version: "24"`, and `setup: npm ci && npm run build && npm link` so
  the report job installs the analyzer on its own runner (the Bun variant
  passes `setup: npm install && npm run build && npm link` — the report
  runner provides Node and npm, not Bun, and `npm ci` requires a
  `package-lock.json` a Bun-first project does not carry). Consumers
  scaffolded on the broken v2.7.0 staging (a hidden `.gaze-artifact` directory
  in the workspace that uploaded nothing) should regenerate with
  `gaze init --ci --force` or hand-apply the staging change.

  **Runner variants**: `gaze init --ci` picks the Node test step by test
  runner. Bun is detected by `bun.lockb` / `bun.lock` / `bunfig.toml` or
  `bun test` / `bun --bun` in `scripts.test` and scaffolds `oven-sh/setup-bun` →
  `bun install --frozen-lockfile` → `bun test --coverage
  --coverage-reporter=lcov`. `node:test` is detected by `node --test` in
  `scripts.test` and scaffolds `mkdir -p coverage && node --test
  --experimental-test-coverage --test-reporter=lcov
  --test-reporter-destination=coverage/lcov.info` (the mkdir is required:
  Node's test runner opens the reporter destination as a write stream and
  does not create parent directories, so a fresh checkout would otherwise
  fail with ENOENT). Everything else keeps `npm ci` →
  `npm test -- --coverage` for vitest/jest. Bun and node:test write
  `coverage/lcov.info` (Bun's file has `SF` and `DA` but no `FN`/`FNDA`
  records; node:test's has both) where the report job stages it — the
  default vitest/jest template writes Istanbul coverage files under
  `coverage/` instead. Until the analyzer supports lcov, Bun and node:test
  variants produce the right file but the report will be empty.
- **Python** (`pyproject.toml` present, no `go.mod`/`package.json`): checkout → `setup-python` (3.12) → `pip install -e . && pip install pytest pytest-cov` → `pytest --cov` → upload `coverage.xml`; caller passes `analyzer: gaze-analyzer-python`, `packages: ./src/...`, `python-version: "3.12"`, and `setup: pip install -e .` so the report job installs the analyzer on its own runner

The `uses:` pin is resolved from the running gaze binary's version
and validated against the detected caller's floor: `>= v2.3.0` for Go
(the first release containing the reusable workflow) and `>= v2.7.0` for
Node/Python (the first release whose reusable workflow defines the analyzer
inputs their templates pass). Dev builds fail closed rather than writing an
unusable pin, and `--gaze-version` overrides the pin with the same
validation. For Go, the `setup-go` version is read from the module's `go`
directive. When no recognized marker (`go.mod`, `package.json`, `pyproject.toml`) exists at the repository root, CI scaffolding
is skipped with a warning and only the `.opencode/` scaffolding runs.

Two ownership notes:

- The scaffolded workflow is **report-only** until you uncomment its
  threshold inputs — it exits 0 and appends the AI report to the step
  summary without enforcing anything. Choose values with the guidance in
  [Threshold Flags](#threshold-flags), then uncomment the lines.
- The file is **user-owned** after first write: re-running `gaze init --ci`
  skips it (threshold edits survive); only `--force` regenerates it.

See [`gaze init`](../reference/cli/init.md) for the full flag reference.
The hand-written example below shows what the scaffolded file contains,
for consumers who prefer to own the YAML from the start or need a shape
the scaffold does not emit.

### Consumer example

```yaml
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v7
        with:
          go-version: "1.25"
          # setup-go v7 sets GOTOOLCHAIN=local: fetch the newest patch release.
          check-latest: true
      - name: Test with coverage
        run: go test -race -count=1 -short -coverprofile=coverage.out ./...
      - name: Upload coverage
        uses: actions/upload-artifact@v4
        with:
          name: coverage-out
          path: coverage.out

  gaze-ai-report:
    needs: test
    permissions:
      contents: read
    uses: unbound-force/gaze/.github/workflows/reusable_gaze_ai_report.yml@v2.10.0
    with:
      coverage-artifact: coverage-out
      gaze-version: v2.10.0
      max-crapload: 38
      max-gaze-crapload: 6
      min-contract-coverage: 8
    secrets:
      opencode-config: ${{ secrets.OPENCODE_CONFIG_CONTENT }}
```

Pin `uses:` to a release tag that actually contains the workflow — it
first ships in `v2.3.0`; older tags predate the file and fail to
resolve. Pin the latest release tag when adopting, and set `gaze-version`
to the same tag so the installed binary stays explicit when you bump the pin
(`gaze init --ci` scaffolds it this way).

The coverage profile must come from the same run and commit: both jobs
check out the same SHA, so the profile's import paths map onto identical
source files. See [Troubleshooting](#troubleshooting) for the limits of
profile portability.

### Concurrency

The reusable workflow defines no concurrency group of its own — a called
workflow joins the caller's run, so the supersede/cancel policy is
caller-owned. Callers SHOULD define a workflow-level `concurrency:` group
so rapid pushes don't stack AI-report runs (each report is a paid LLM
call). The pattern gaze's own CI uses:

```yaml
concurrency:
  group: ${{ github.ref }}-${{ github.workflow }}
  cancel-in-progress: ${{ github.ref != 'refs/heads/main' }}
```

### External analyzers (TypeScript, Python)

Consumers using an external analyzer (e.g. [reading-stone](https://github.com/zero-dot-force/reading-stone) for TypeScript, [snake-eyes](https://github.com/unbound-force/snake-eyes) for Python) pass `analyzer` and `packages` so the report runs without Go-native `coverprofile`:

```yaml
  gaze-ai-report:
    uses: unbound-force/gaze/.github/workflows/reusable_gaze_ai_report.yml@v2.10.0
    with:
      coverage-artifact: coverage-out
      analyzer: gaze-analyzer-typescript
      packages: ./src/...
      node-version: "24"
      setup: npm ci && npm run build && npm link
    secrets:
      opencode-config: ${{ secrets.OPENCODE_CONFIG_CONTENT }}
```

The `analyzer`, `packages`, `setup`, `node-version`, and `python-version` inputs exist only in gaze releases that ship external-analyzer support (v2.7.0 and later). Pinning an older tag together with these inputs fails at workflow load time — GitHub rejects a `with:` block naming inputs the called workflow does not define — so keep the `uses:` pin at or above the release that introduced the inputs you pass. `gaze init --ci` enforces this floor at scaffold time: its Node and Python caller templates pass these inputs, so the scaffold validates the pin against `v2.7.0` and fails closed rather than writing a workflow GitHub would reject at load time.

The `setup` input is required in practice whenever `analyzer` is set: the report job runs on its own runner, so the analyzer binary must be installed there before `gaze report` can spawn it — the snippet above assumes the analyzer is the calling repository's own root package; adjust it to wherever your analyzer lives. In analyzer mode the reusable workflow skips `--coverprofile` — the analyzer reads coverage data from its own artifact layout (e.g. `coverage/` or `coverage.xml`) — and the skipped-report path validates the artifact's arrival through the download step's conclusion (`actions/download-artifact` fails when the named artifact does not exist, and an empty artifact cannot be uploaded). `gaze init --ci` scaffolds the Node/Python caller automatically when `go.mod` is absent but `package.json` or `pyproject.toml` is present.

### Requirements and limitations

- The calling job must grant at least `contents: read` — a called
  workflow can only downgrade permissions, never elevate them.
- The Go workflow analyzes `./...` from the repository root: the caller
  must be a Go module rooted at the repo root. External-analyzer callers analyze the configured `packages` pattern (e.g. `./src/...`).
- Providers that authenticate via the GitHub token (for example GitHub
  Models) cannot work — the report step unsets `GITHUB_TOKEN` and
  `GH_TOKEN` before invoking the AI CLI.
- Supply-chain-sensitive consumers may pin `uses:` to the release tag's
  commit SHA instead of the mutable tag.
- Installing gaze compiles it on the report-job runner (`go install`), so the
  runner's Go toolchain must satisfy the `go` directive of the pinned
  `gaze-version`. Gaze releases that carry the Go 1.27 module directive
  require Go 1.27.5 or newer; with `GOTOOLCHAIN=auto` (the Go default) an
  older `go-version` input forwards automatically, while `GOTOOLCHAIN=local`
  pinned below 1.27.5 fails the install with
  `go.mod requires go >= 1.27.5`. `build-from-source: true` builds the
  checked-out gaze tree and carries the same requirement.

## PR Gate (Reusable Workflow)

The PR gate is a second reusable workflow, `.github/workflows/reusable_gaze_gate.yml`, built to be a required check: it needs no AI and no secrets, and it judges what a pull request changed instead of the repository's totals. A whole-repository limit blames the wrong PR. Once `main` creeps over it, every unrelated pull request fails. While `main` is under it, a pull request can add risky functions until the headroom runs out. The gate avoids both.

### What the gate checks

The gate checks out the pull request's base commit in a git worktree, scores it with the same gaze binary (and the same external analyzer) as the pull request, then runs [`gaze crap`](../reference/cli/crap.md) at the pull request with `--baseline=<base report> --baseline-regressions=over-threshold`. It fails when the pull request:

- **adds a function over a threshold** — its CRAP or GazeCRAP score is above the threshold (an untested complex function, for example), or
- **makes an existing function worse past a threshold** — a metric that rose by more than epsilon (0.5) is now above its threshold.

It passes when a pull request touches a function that was already over a threshold without making it worse, and when it makes a function a little worse while it stays at or under the threshold. The thresholds are the baseline comparison's, read from the pull request's `.gaze.yaml`: `baseline.new_function_threshold` (CRAP) and `baseline.new_function_gaze_crap_threshold` (GazeCRAP), both `30` by default, compared with a strict `>`. See [Tuning Comparison Sensitivity](#tuning-comparison-sensitivity).

The gate fails, and never passes, when it cannot measure. Each of these stops the job with the reason in the log and the step summary:

- either coverage artifact is missing, or (Go) its coverprofile is empty or holds no coverage blocks;
- in analyzer mode, no function has any line coverage on a side: the analyzer found no coverage data;
- the base commit is unavailable (for example, a `push` event with no `base-ref`), or gaze cannot analyze either side;
- a side scores no functions;
- contract coverage could not be computed for any package on a side (`ssa_all_degraded`), so GazeCRAP cannot be compared. When SSA degraded for only some packages, the gate warns and compares CRAP alone for those functions.

The step summary lists each failing function with its base and pull-request scores.

### Calling the gate

The caller produces two coverage artifacts with the same test command: one at the pull request and one at its base commit. Coverage from different commands (for example, with and without `-short`) is not comparable. A matrix job keeps the two identical:

```yaml
name: Gaze Gate

on:
  pull_request:
    branches: [main]

permissions:
  contents: read

concurrency:
  group: ${{ github.ref }}-${{ github.workflow }}
  cancel-in-progress: true

jobs:
  test:
    name: Test (${{ matrix.side }})
    runs-on: ubuntu-latest
    strategy:
      matrix:
        side: [pr, base]
    steps:
      - uses: actions/checkout@11bd71901bbe5b1630ceea73d27597364c9af683  # v4.2.2
        with:
          # An empty ref checks out the pull request (the default).
          ref: ${{ matrix.side == 'base' && github.event.pull_request.base.sha || '' }}
          persist-credentials: false
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5  # v7.1.0
        with:
          go-version: "1.27"
          check-latest: true
      - run: go test -race -count=1 -short -coverprofile=coverage.out ./...
      - uses: actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02  # v4.6.2
        with:
          name: coverage-${{ matrix.side }}
          path: coverage.out
          if-no-files-found: error

  gaze-gate:
    name: Gaze Gate
    needs: test
    # Run even when a test job failed, so the gate fails on the missing
    # coverage instead of being skipped (see "Making the gate required").
    if: ${{ !cancelled() }}
    permissions:
      contents: read
    uses: unbound-force/gaze/.github/workflows/reusable_gaze_gate.yml@v2.11.0
    with:
      coverage-artifact: coverage-pr
      base-coverage-artifact: coverage-base
```

[`gaze init --ci`](../reference/cli/init.md#ci-workflow-scaffolding) scaffolds this workflow as `.github/workflows/gaze-gate.yml`, next to the AI report, for the Go, Node (npm, Bun, `node:test`), and Python variants. The gate first ships in `v2.11.0`.

### Gate inputs

| Input | Required | Default | Description |
| --- | --- | --- | --- |
| `coverage-artifact` | yes | — | Artifact holding the pull request's coverage data. |
| `base-coverage-artifact` | yes | — | Artifact holding coverage data built from the base commit with the same test command. |
| `coverprofile` | no | `coverage.out` | Go mode: the coverprofile's path inside both artifacts, relative to the checkout root. |
| `base-ref` | no | `""` | Commit to compare against. Empty means the pull request's base SHA. |
| `changed-packages-only` | no | `true` | Go mode: score only the packages the pull request touched (see [Speed](#speed)). |
| `max-crapload` | no | `-1` (unset) | Optional whole-repository limit on the CRAPload. |
| `max-gaze-crapload` | no | `-1` (unset) | Optional whole-repository limit on the GazeCRAPload. |
| `min-contract-coverage` | no | `-1` (unset) | Optional whole-repository floor on average contract coverage. |
| `gaze-version` | no | the release tag shipping the file | gaze release tag to install. |
| `go-version` | no | `1.27` | Go toolchain for `setup-go`. |
| `analyzer`, `language`, `packages`, `setup`, `node-version`, `python-version` | no | as in the [AI report](#inputs-and-secrets) | External-analyzer support, with the same meaning as in the AI report. `setup` runs in the pull request checkout, and both sides are analyzed with the analyzer it installs. |

The whole-repository limits are off by default, so a pull request is never blamed for debt already on `main`. When you set one, the gate also runs a full `gaze report` with that limit after the change check passes. An explicit `0` is a live limit, as in the AI report. The gate declares no secrets, so fork and Dependabot pull requests are gated like any other.

### Making the gate required

**Directly.** After the gate has run once on a pull request, add its check to the branch protection rule (or ruleset) for `main`. A reusable workflow's check is named `<caller job name> / <called job name>`, so the scaffolded workflow reports `Gaze Gate / Gaze Gate`.

**Through an aggregate job.** Repositories that require a single aggregate check, such as this repository's `CI OK`, add the gate to that job's `needs` and check its result there. GitHub treats a skipped job as passing, both as a required check and in a `needs` chain that does not inspect results. A gate skipped by `if:` must therefore count as a pass only where the skip was intended, for example a `push` event or a pull request that changes only non-code files. Anywhere else, a skip is a failure. Run the aggregate with `if: always()` so it reports even when a dependency failed or was cancelled, then compare each result with what the event called for:

```yaml
  ci-ok:
    name: CI OK
    needs: [test, gaze-gate]
    if: always()
    runs-on: ubuntu-latest
    steps:
      - env:
          TEST: ${{ needs.test.result }}
          GATE: ${{ needs.gaze-gate.result }}
          EVENT: ${{ github.event_name }}
        run: |
          set -euo pipefail
          [ "$TEST" = success ] || { echo "::error::test: $TEST"; exit 1; }
          # The gate runs on pull requests only; its skip is intended on a push.
          want_gate=skipped
          [ "$EVENT" != pull_request ] || want_gate=success
          [ "$GATE" = "$want_gate" ] || { echo "::error::gaze-gate: $GATE, want $want_gate"; exit 1; }
```

The same reasoning is why the scaffolded `gaze-gate` job runs with `if: ${{ !cancelled() }}`. If it used the default `success()`, a failed test job would skip the gate, and the skipped required check would read as a pass.

### Speed

In Go mode the gate scores only the packages the pull request touched, on both sides, and gives the same verdict for them as a full run. A function's CRAP and GazeCRAP scores depend only on its own complexity, its coverage entries in the profile, and its own package's tests. Each changed file counts for the nearest enclosing package that `go list <packages>` lists in that tree, so changed test data and embedded files count for the package that reads them. The gate scores the full `packages` pattern instead when:

- `go.mod`, `go.sum`, `go.work`, `go.work.sum`, or `.gaze.yaml` changed,
- the pull request touches no package (for example, a documentation-only change), or
- a touched package has no functions on one side.

Turn the narrowing off with `changed-packages-only: false` when tests in one package produce coverage for another (`go test -coverpkg=...`). In that setup a change to package A's tests can move package B's coverage, and narrowing would not score B. The optional whole-repository limits always analyze the full pattern.

External analyzers always score the full `packages` pattern: the gate cannot map changed files to an analyzer's packages, so it does not narrow them.

### Limits

- Go mode assumes a Go module rooted at the repository root, as the AI report does.
- The gate runs on `pull_request` events. On other events, pass `base-ref`, or the job fails for lack of a base.
- A function is matched between the base and the pull request by its `file:function` key, so a moved or renamed function reads as removed plus new, and the new one is judged as a new function.
- The Bun and `node:test` variants write lcov coverage, which the TypeScript analyzer does not read yet. Until it does, their gate fails with "cannot measure" rather than passing without coverage.
- Testing the base commit doubles the caller's test time, though the two test runs proceed in parallel.

## Coverage Profile Reuse

The `--coverprofile` flag is the key to avoiding double test runs. Without it, [`gaze report`](../reference/cli/report.md) spawns its own `go test -coverprofile` internally — meaning your tests run twice per CI job.

```bash
# Step 1: Run tests once with coverage
go test -race -count=1 -coverprofile=coverage.out ./...

# Step 2: Pass the profile to Gaze
gaze report ./... --coverprofile=coverage.out --format=json
```

The coverage data used for [CRAP](../concepts/scoring.md) scores is the same high-quality profile produced by the race-detecting test run. No data is lost.

If you omit `--coverprofile`, Gaze generates its own profile by running `go test -short -coverprofile=<tmpfile> ./...` internally. This is convenient for local use but wasteful in CI where you've already run tests.

## Threshold Flags

Three threshold flags control CI enforcement:

| Flag | Type | Description |
|------|------|-------------|
| `--max-crapload` | int | Maximum number of functions at or above the [CRAP threshold](../reference/glossary.md) (default threshold: 15). Zero is a live threshold — it means "no crappy functions allowed." |
| `--max-gaze-crapload` | int | Maximum number of functions at or above the [GazeCRAP](../reference/glossary.md) threshold. Zero is a live threshold. |
| `--min-contract-coverage` | int | Minimum average [contract coverage](../reference/glossary.md) percentage across all analyzed functions. |

When a threshold is exceeded, Gaze:

1. Prints a summary line to stderr showing each threshold's pass/fail status
2. Exits with a non-zero exit code, failing the CI step

When no threshold flags are provided, Gaze operates in report-only mode and always exits 0.

### Choosing Thresholds

Start with permissive thresholds and tighten over time:

```yaml
# Week 1: Establish baseline
--max-crapload=50 --max-gaze-crapload=20 --min-contract-coverage=5

# Month 1: Prevent regression
--max-crapload=40 --max-gaze-crapload=15 --min-contract-coverage=10

# Steady state: Ratchet toward quality
--max-crapload=20 --max-gaze-crapload=5 --min-contract-coverage=30
```

The goal is to prevent regression first, then gradually improve. See [Improving Scores](improving-scores.md) for strategies to reduce [CRAPload](../reference/glossary.md) and increase contract coverage.

## GitHub Step Summary

When the `$GITHUB_STEP_SUMMARY` environment variable is set (as it is automatically in GitHub Actions), [`gaze report`](../reference/cli/report.md) appends the formatted AI report to the workflow step summary. This makes the report visible directly in the GitHub Actions UI without opening logs.

The step summary write is non-fatal — if it fails (e.g., permissions issue), Gaze prints a warning to stderr and exits 0. The report is still written to stdout.

The step summary uses symlink-safe writes (`O_NOFOLLOW`) to prevent symlink attacks in shared runner environments.

## Using [`gaze crap`](../reference/cli/crap.md) Instead of [`gaze report`](../reference/cli/report.md)

If you only need CRAP scores without the full analysis pipeline (no quality assessment, no classification, no docscan), you can use [`gaze crap`](../reference/cli/crap.md) directly:

```yaml
- name: CRAP check
  run: |
    gaze crap ./... \
      --coverprofile=coverage.out \
      --max-crapload=10 \
      --max-gaze-crapload=5
```

The [`gaze crap`](../reference/cli/crap.md) command supports the same `--max-crapload` and `--max-gaze-crapload` threshold flags. It does not support `--min-contract-coverage` (that requires the full quality pipeline via [`gaze report`](../reference/cli/report.md)).

## Baseline Comparison

Baseline comparison detects per-function CRAP and GazeCRAP regressions by comparing the current analysis against a saved baseline. When `.gaze/baseline.json` exists and is non-empty, [`gaze crap`](../reference/cli/crap.md) auto-detects it and activates comparison mode. No flags required.

### Creating a Baseline

```bash
mkdir -p .gaze
go test -coverprofile=coverage.out -count=1 ./...
gaze crap --format=json --coverprofile=coverage.out ./... > .gaze/baseline.json
git add .gaze/baseline.json && git commit -m "chore: add CRAP baseline"
```

Commit the baseline to version control so CI can compare every PR against it.

### How Comparison Works

Each function is matched between baseline and current results by its `file:function` key. For each matched function, CRAP and GazeCRAP deltas are computed:

| Status | Condition |
|--------|-----------|
| `regression` | CRAP or GazeCRAP delta exceeds epsilon (default 0.5) |
| `improvement` | CRAP or GazeCRAP delta exceeds negative epsilon |
| `unchanged` | Delta within epsilon tolerance |
| `new` | Function not in baseline, CRAP below threshold |
| `new_violation` | Function not in baseline, CRAP above threshold (default 30) |
| `removed` | Function in baseline but not in current results |

The comparison passes when there are zero regressions and zero new-function violations. `gaze crap` exits with code 1 when the comparison fails -- independently of any threshold flags (`--max-crapload`, etc.).

`--baseline-regressions=over-threshold` narrows which regressions fail: only a function that got worse on a metric now above its new-function threshold. A function that got a little worse but stays at or under the threshold, or one already over it that did not get worse, passes. The [PR gate](#pr-gate-reusable-workflow) uses this rule against a baseline built from the pull request's base commit.

### CI Workflow with Baseline

```yaml
- name: Test with coverage
  run: go test -race -count=1 -coverprofile=coverage.out ./...

- name: Check for regressions
  run: gaze crap --coverprofile=coverage.out ./...
```

That's it. If `.gaze/baseline.json` is committed, the comparison runs automatically. If the file doesn't exist, `gaze crap` behaves as normal.

### Overriding the Baseline Path

Use `--baseline` to point to a baseline file at a non-default location:

```bash
gaze crap --baseline path/to/other-baseline.json --coverprofile=coverage.out ./...
```

When `--baseline` is specified explicitly, a missing or empty file is an error.

### Migrating Historical Absolute-Path Baselines

Baselines saved by gaze v1.9.x and earlier record absolute file paths, while current reports record module-relative paths. `gaze crap` reconciles the two representations automatically when it can, and fails with an actionable diagnostic when it cannot — it never silently treats every function as new and removed.

| Situation | Action |
|---|---|
| Same checkout path as when the baseline was generated | Nothing — auto-reconciliation rewrites the absolute paths to module-relative form |
| Relocated checkout (different machine or directory) | `gaze crap --baseline-root <old-module-root> ./...` once, then regenerate |
| Historical root unknown or cross-OS baseline | Regenerate: `gaze crap --format=json --coverprofile=coverage.out ./... > .gaze/baseline.json` |

For a relocated checkout, name the directory the baseline was generated under:

```bash
gaze crap --baseline-root /home/alice/gaze --coverprofile=coverage.out ./...
```

The path rewrite is deterministic full-prefix relativization — a wrong root produces paths that match nothing (surfaced by the zero-match warning on stderr) rather than silently mis-matched functions. When baseline paths sit under neither the current module directory nor `--baseline-root`, the run fails before any comparison output with the regenerate command and the `--baseline-root` remediation in the error message. Cross-OS baselines (e.g., generated on Windows) are not translatable and must be regenerated.

### Tuning Comparison Sensitivity

Add a `baseline` section to `.gaze.yaml`:

```yaml
baseline:
  epsilon: 0.5               # score change tolerance (default)
  new_function_threshold: 30  # max CRAP for new functions (default)
```

These defaults are production-validated. Increase epsilon if platform-induced score jitter causes false regressions. Lower the new-function threshold to enforce stricter standards on new code.

### Refreshing the Baseline

The baseline is a snapshot that drifts over time. Refresh it periodically:

```bash
gaze crap --format=json --coverprofile=coverage.out ./... > .gaze/baseline.json
```

A good cadence is after each release or when you intentionally accept score changes. Functions added to main after the baseline was created appear as "new" until the baseline is refreshed -- this is informational, not a failure (unless they exceed the new-function threshold).

## Troubleshooting

### Tests run twice

You're not using `--coverprofile`. Add `-coverprofile=coverage.out` to your test step and `--coverprofile=coverage.out` to your [`gaze report`](../reference/cli/report.md) step.

### Threshold check passes locally but fails in CI

Coverage profiles are not portable across machines or runs. Generate the profile from the same commit you analyze, and don't cache profiles across runs. Uploading a profile for a later job in the same run — as the [reusable workflow](#reusable-workflow) does — is safe: both jobs check out the same commit, so the profile's import paths map to identical source files.

### AI report step fails with "empty output"

The AI adapter returned no content. Check that:

- The API key secret is configured correctly
- The AI CLI binary is installed (the `Install OpenCode` step ran)
- The model name is valid for your adapter
- The `opencode-config` secret (reusable workflow) parses as strict JSON — a malformed config surfaces as "empty output"; validate it locally with `jq` before storing it

See [AI Reports](ai-reports.md) for adapter-specific setup.

### Every package reports SSA degradation

Gaze's SSA quality analysis probes the `go` toolchain on `PATH` with a query that bypasses `GOTOOLCHAIN` forwarding. When that `go` binary is older than your module's `go` directive (a mixed-toolchain environment), the standard library is type-checked at the older version and SSA degrades on every package with tests — the report flags it as a tooling limitation (`ssa_all_degraded`), not a coverage gap. Run gaze with the toolchain matching your `go` directive on `PATH`, and unset any stale exported `GOROOT`; each degradation warning names the underlying error, which is the quickest confirmation of the mismatch.
