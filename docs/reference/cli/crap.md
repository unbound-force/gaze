# gaze crap

Compute [CRAP](../../concepts/scoring.md) (Change Risk Anti-Patterns) scores by combining cyclomatic complexity with test coverage. Reports per-function CRAP scores and the project's [CRAPload](../glossary.md) (count of functions above the threshold).

When contract coverage data is available (via the integrated quality pipeline), also computes [GazeCRAP](../glossary.md) scores and [quadrant](../../concepts/scoring.md) classifications.

## Synopsis

```text
gaze crap [packages...] [flags]
```

## Arguments

| Argument | Required | Description |
|----------|----------|-------------|
| `packages` | Yes (1+) | One or more Go package patterns (e.g., `./...`, `./internal/crap`, `./cmd/...`) |

At least one package pattern is required. Use `./...` to analyze the entire module.

## Flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--format` | `string` | `text` | Output format: `text`, `json`, or `html` |
| `--analyzer` | `string` | `""` | External analyzer binary (e.g., `snake-eyes`) for language-neutral side effect and CRAP analysis |
| `--language` | `string` | `""` | Target language for analyzer discovery (e.g., `python`) |
| `--coverprofile` | `string` | `""` (generate via `go test`) | Path to a pre-generated Go coverage profile. When omitted, Gaze runs `go test -coverprofile` automatically. |
| `--crap-threshold` | `float64` | `15` | CRAP score threshold for flagging functions. Functions at or above this score are counted in the CRAPload. |
| `--gaze-crap-threshold` | `float64` | `15` | GazeCRAP score threshold. Used when contract coverage is available to compute GazeCRAPload. |
| `--max-crapload` | `int` | `0` (no limit) | CI gate: fail with non-zero exit code if CRAPload exceeds this value. |
| `--max-gaze-crapload` | `int` | `0` (no limit) | CI gate: fail with non-zero exit code if GazeCRAPload exceeds this value. |
| `--ai-mapper` | `string` | `""` | AI backend for assertion mapping fallback: `claude`, `gemini`, `ollama`, or `opencode`. When set, unmapped assertions are sent to the AI for semantic matching. |
| `--ai-mapper-model` | `string` | `""` | Model name for the AI mapper. Required when `--ai-mapper=ollama`. |
| `--baseline` | `string` | `""` | Path to a baseline JSON file for comparison. Overrides auto-detection of `.gaze/baseline.json` and the `baseline.file` config value. Errors if the specified file does not exist. |
| `--baseline-regressions` | `string` | `all` | Which baseline regressions fail the comparison. `all` fails on every regression. `over-threshold` fails only on a function that got worse on a metric now above its new-function threshold (`baseline.new_function_threshold` for CRAP, `baseline.new_function_gaze_crap_threshold` for GazeCRAP); new-function violations fail as usual. The [PR gate](../../guides/ci-integration.md#pr-gate-reusable-workflow) runs with `over-threshold`. See [Regressions over the threshold](#regressions-over-the-threshold). |
| `--baseline-root` | `string` | `""` | Module root the baseline was generated under. Reconciles historical absolute-path baselines from relocated checkouts to module-relative paths before comparison. Inert when the baseline is module-relative or absent; no `.gaze.yaml` equivalent. See [Baseline path compatibility](#baseline-path-compatibility). |
| `--analysis-root` | `string` | `""` (CWD) | Analyze this directory as if Gaze was started there: discovery — module root, packages, coverage, the external analyzer session root — follows it, while `.gaze.yaml`, the auto-detected `.gaze/baseline.json`, explicitly passed file-path flags (`--coverprofile`, `--baseline`, `--baseline-root`), and outputs still resolve from the invocation directory. See [Analysis root](#analysis-root). |
| `--gate-on-change` | `string` | `""` | Fail if any function modified in the current changeset exceeds the CRAP threshold. Accepts a git ref (e.g., `origin/main`, `HEAD~3`) or `staged` for index-only changes. Requires `git` on PATH. |

## Configuration Interaction

The `gaze crap` command reads the `baseline` section from `.gaze.yaml` for baseline comparison settings (`file`, `epsilon`, `new_function_threshold`). The integrated quality pipeline (which provides contract coverage for GazeCRAP) also uses classification thresholds from the config file internally.

The `--coverprofile` flag is the primary configuration point — providing a pre-generated profile avoids running `go test` again (useful in CI where tests have already run).

### Nested coverage guard

When Gaze spawns `go test -coverprofile` itself, it sets the `GAZE_COVERAGE_RUN` environment variable. If `gaze crap` inherits a non-empty `GAZE_COVERAGE_RUN` (the command runs inside a Gaze coverage collection, such as Gaze's own self-analyzing tests) and no `--coverprofile` is passed, coverage generation is refused with:

```text
nested coverage generation refused: GAZE_COVERAGE_RUN is set, so this process already runs inside a gaze coverage collection; pass a pre-generated --coverprofile instead
```

Pass a pre-generated profile via `--coverprofile` to run inside such an environment. Normal (non-nested) runs are unaffected.

### Coverage matching

Gaze attaches per-function line coverage to each complexity entry by trying four lookup keys, from most to least specific. The order matters when coverage and complexity data disagree on file paths or function names, and when two functions start on the same line. The keys, in lookup order:

1. Exact file path, start line, and function name
2. Exact file path and start line (positional)
3. File basename, start line, and function name
4. File basename and start line (positional)

Each tier is gated on uniqueness: a key is used only when exactly one coverage entry maps to it. When two or more entries share a key — two functions starting on the same line, two same-basename files with entries at the same line, or one entry reported twice — the key is ambiguous and the lookup falls through to the next tier. Gaze compares function names by exact string equality; no normalization or fuzzy matching is performed.

Two function declarations in one Go file start on the same line only in unformatted code, so gofmt'd projects keep every positional key unambiguous. In TypeScript and JavaScript, chained callbacks such as `rows.filter((r) => r.active).map((r) => r.id)` routinely declare two functions on one line; when names match, each function receives its own percentage through the name-keyed tiers, and a function whose name matches no coverage entry falls through to 0%. That 0% fallthrough is the general rule whenever no tier yields a usable key: a conservative result that can raise a CRAP score but never hide risk.

Baseline detection order:

1. `--baseline FILE` → use specified path (error if not found or empty)
2. `.gaze.yaml` `baseline.file` → use configured path (skip silently if not found)
3. Default `.gaze/baseline.json` → use if exists (skip silently if not found)

Steps 2–3 anchor on config discovery, which always starts from the directory Gaze was invoked in — with `--analysis-root` set, the analyzed tree's own `.gaze.yaml` and `.gaze/baseline.json` are never read (see [Analysis root](#analysis-root)). Loaded baseline *contents* still reconcile against the analysis root.

See [Configuration Reference](../configuration.md) for full details on the `baseline` config section.

## Analysis root

`--analysis-root <dir>` makes the run behave as if Gaze had been started in `<dir>`: everything the run *discovers* — the module root, package patterns, coverage generation, and the external analyzer's session root — anchors to the resolved directory, and score paths render relative to it. In effect, `gaze crap --analysis-root X ./...` behaves like `(cd X && gaze crap ./...)`, with the exceptions below.

The exceptions resolve from the directory Gaze was invoked in: discovered configuration (`.gaze.yaml` and the auto-detected `.gaze/baseline.json` — never read from the root) and the explicitly passed file-path flags `--coverprofile`, `--baseline`, and `--baseline-root`. Do not confuse the two root flags — `--analysis-root` moves where analysis runs, while `--baseline-root` reconciles a baseline generated under a historical root. With `--analysis-root` set, `--gate-on-change` diffs the tree under the root. The same split applies to [`gaze report`](report.md#analysis-root) and [`gaze quality`](quality.md#analysis-root).

The motivating use case is review automation: a pull request head materialized as a detached worktree under `.uf/review-head/<id>` can be gated in place, without a `cd` that would disturb the surrounding pipeline. Omitting the flag keeps working-directory behavior exactly as before.

Only `gaze report`, `gaze crap`, and `gaze quality` accept the flag; `gaze analyze`, `gaze docscan`, and `gaze self-check` do not.

## Examples

### Basic CRAP analysis

```bash
gaze crap ./...
```

```text
CRAP Scores
═══════════════════════════════════════════════════════════════

  Function                    Complexity  Coverage  CRAP
  ─────────────────────────── ──────────  ────────  ────
  runAnalyze                  8           85.0%     10.2
  loadConfig                  12          92.0%     13.8
  ...

Summary
  Total functions: 142
  Average complexity: 4.2
  Average line coverage: 78.5%
  CRAPload: 5 (threshold: 15.0)
```

### CI quality gate with thresholds

```bash
gaze crap ./... --max-crapload=10 --max-gaze-crapload=5
```

Exits with code 1 if CRAPload exceeds 10 or GazeCRAPload exceeds 5. Prints a CI summary line to stderr:

```text
CRAPload: 5/10 (PASS) | GazeCRAPload: 3/5 (PASS)
```

### Using a pre-generated coverage profile

```bash
# Generate coverage during test run
go test -race -count=1 -coverprofile=coverage.out ./...

# Analyze without re-running tests
gaze crap ./... --coverprofile=coverage.out
```

### JSON output

```bash
gaze crap ./... --format=json | jq '.summary.crapload'
```

See [JSON Schemas](../json-schemas.md) for the full output structure.

### HTML output

```bash
gaze crap ./... --format=html --coverprofile=coverage.out > crap-report.html
```

HTML output is a complete, self-contained document with inline styling. It has no external stylesheets, fonts, images, scripts, or other network resources, and its core content does not require JavaScript. The resulting single file can be opened offline or uploaded as a CI artifact.

When a baseline is loaded, the HTML report includes the comparison result, aggregate counts, and categorized function changes alongside the current CRAP results. Without a baseline, it omits the comparison section rather than reporting an implied pass or fail. Baseline and threshold gates behave the same in HTML as they do in text and JSON output.

### Baseline comparison

```bash
# Create a baseline (first time)
mkdir -p .gaze
gaze crap --format=json --coverprofile=coverage.out ./... > .gaze/baseline.json

# Compare against baseline (auto-detected)
gaze crap --coverprofile=coverage.out ./...
```

When a baseline is loaded, the text output appends comparison sections:

```text
Baseline Comparison
═══════════════════════════════════════════════════════════════

  Result: FAIL (1 regression, 0 new violations)

  Regressions
  Function                     Baseline  Current   Delta
  ────────────────────────────  ────────  ────────  ──────
  internal/crap/analyze.go:    9.2       12.5      +3.3
    Analyze

  Improvements
  Function                     Baseline  Current   Delta
  ────────────────────────────  ────────  ────────  ──────
  internal/config/config.go:   18.3      8.0       -10.3
    LoadConfig

  New Functions: 2 (0 violations)
  Removed Functions: 1
```

### Regressions over the threshold

By default any regression fails the comparison, however small. A function whose CRAP score moves from 2 to 3 fails too. `--baseline-regressions=over-threshold` fails only on the regressions that matter for change risk: a CRAP increase beyond epsilon that leaves the score above `baseline.new_function_threshold`, or a GazeCRAP increase beyond epsilon that leaves it above `baseline.new_function_gaze_crap_threshold`. Both thresholds default to 30 and use a strict `>`, the same boundary as a new function.

```bash
# Score the base commit, then judge the change against it
gaze crap --format=json --coverprofile=base.out ./... > base.json   # at the base commit
gaze crap --coverprofile=coverage.out ./... \
  --baseline=base.json --baseline-regressions=over-threshold        # at the pull request
```

With this scope, the text output counts the failing regressions (`3 regressions (1 over threshold), ...`) and lists them in a `Regressions (over threshold)` table, apart from the ones that pass. The JSON `comparison` object gains `regression_scope: "over-threshold"` and `regression_violations`, and each failing regression in `scores` carries `violation: true`. The default `all` scope emits none of these fields, so its output is unchanged.

An explicit `--baseline` is also compared when `--analyzer` or `--language` is set, with the same rules. External-analyzer runs never auto-detect `.gaze/baseline.json`.

### Functions that share a name

Functions are matched between the baseline and the current report on their file and name. Several functions can share both, such as TypeScript methods named `execute` in one file or two Go `init` functions. Gaze pairs those one to one without using line numbers, because any edit above a function moves it:

1. Functions with identical measurements (complexity, length, coverage, CRAP, GazeCRAP) pair first. They are unchanged, so adding, removing, reordering or moving any of them reports nothing.
2. A function whose complexity and length match exactly one function on the other side pairs with it: the same code with different coverage.
3. When one function is left on each side, they pair: the function that was edited.

Anything left on both sides is ambiguous. Those current functions are judged as new functions against the new-function thresholds rather than against a guessed baseline, so a function over a threshold fails instead of passing on a worse neighbor's score, and the leftover baseline entries are reported removed. The text output prints how many functions were judged this way, and the JSON `comparison` object carries the count as `ambiguous_matches` (omitted when zero). Comparison tables label every function as `name (file:line)`.

### Baseline path compatibility

Baselines saved by gaze v1.9.x and earlier record absolute file paths; current reports record module-relative paths. When such a baseline is loaded, `gaze crap` rewrites each absolute path to module-relative form before the `file:function` comparison. This happens automatically when the absolute paths sit under the current module directory — the same checkout path as when the baseline was generated.

When the checkout has moved (different machine or directory), pass the historical module root explicitly:

```bash
gaze crap --baseline-root /home/alice/gaze --coverprofile=coverage.out ./...
```

The flag is inert when no baseline is loaded or the baseline already uses module-relative paths. There is deliberately no `.gaze.yaml` key for it: the root describes a historical machine state, not ongoing configuration.

If baseline paths sit under neither the current module directory nor `--baseline-root`, the comparison fails before any output with an actionable diagnostic:

```text
baseline .gaze/baseline.json: 12 baseline entries use absolute paths outside the current module (e.g. /home/alice/gaze/internal/crap/analyze.go). Regenerate the baseline with the current gaze version:
  gaze crap --format=json --coverprofile=coverage.out ./... > .gaze/baseline.json
or re-run with --baseline-root <old-module-root> (the module root the baseline was generated under)
```

The error is fatal for both explicit (`--baseline`) and auto-detected baselines — a parsed but incompatible baseline must not be silently skipped, or the regression gate would pass vacuously. Parse and IO errors keep their existing semantics (fatal when explicit, silently skipped when auto-detected).

Two stderr-only observability signals accompany reconciliation:

- **Normalization notice**: when paths were normalized, a one-line notice reports the count and recommends regenerating the baseline (`baseline: normalized 191 absolute paths to module-relative (historical baseline format; consider regenerating)`). It never appears on stdout, so `--format=json` output stays machine-parseable.
- **Zero-match warning**: when a comparison matches zero functions while both the baseline and the current report are non-empty, a warning names the likely causes — an incorrect `--baseline-root`, a baseline generated on another OS (Windows paths are not absolute per `filepath.IsAbs` on a Unix host and are left untouched), or an entirely rewritten codebase. The warning never changes the exit code.

Matching is always on the full `file:function` key — never basename or suffix matching, which could conflate same-named files in different packages.

### Gate on changed functions

```bash
# Fail if any function changed vs origin/main exceeds CRAP threshold
gaze crap --gate-on-change=origin/main ./...

# Check only staged (uncommitted) changes
gaze crap --gate-on-change=staged ./...
```

Enforces the Boy Scout Rule: code you touch must meet quality standards. Only functions with changed lines are evaluated against the `--crap-threshold` (default 15). The GazeCRAP threshold is also enforced when contract coverage is available.

JSON output includes a `changed_functions` array with per-function pass/fail status and a `changed_functions_summary` object.

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | Analysis succeeds with no regressions, no new-function violations, no threshold failures, and no change gate failures |
| `1` | At least one regression detected, a new-function violation found, a `--max-crapload` / `--max-gaze-crapload` threshold exceeded, or a `--gate-on-change` violation |

The baseline comparison gate, threshold gates (`--max-crapload`, `--max-gaze-crapload`), and change gate (`--gate-on-change`) are evaluated independently — exit code is 1 if any gate fails. Comparison output is always written regardless of threshold results.
When no baseline is loaded, exit code depends only on threshold flags (exit 0 if no thresholds are set).

## See Also

- [Scoring](../../concepts/scoring.md) — CRAP formula, GazeCRAP, quadrants, and fix strategies
- [CI Integration](../../guides/ci-integration.md) — setting up quality gates in GitHub Actions
- [Improving Scores](../../guides/improving-scores.md) — remediation strategies by fix type
- [JSON Schemas](../json-schemas.md) — schema reference for `--format=json` output
- [`gaze quality`](quality.md) — contract coverage analysis (feeds into GazeCRAP)
- [`gaze report`](report.md) — AI-formatted quality report combining all analyses
