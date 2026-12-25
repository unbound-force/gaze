# gaze quality

Assess how well a package's tests assert on the [contractual](../glossary.md) side effects of the functions they test. Reports [Contract Coverage](../glossary.md) (ratio of contractual effects that are asserted on) and [Over-Specification](../glossary.md) Score (assertions on incidental implementation details).

The target package must have existing `*_test.go` files.

## Synopsis

```text
gaze quality [packages...] [flags]
```

## Arguments

| Argument | Required | Description |
|----------|----------|-------------|
| `packages...` | Yes (at least one) | One or more Go package import paths, relative paths, or patterns (e.g., `./internal/crap`, `./...`) |

At least one package argument is required. Wildcard patterns like `./...` are expanded to all matching packages. Packages without test files are skipped with a warning.

**Auto-detection**: When a target package is `package main`, unexported functions are automatically included (a `main` package has no exported API by definition). This behavior is equivalent to passing `--include-unexported`. Detection is applied per package.

## Flags

| Flag | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--format` | | `string` | `text` | Output format: `text`, `json`, or `html` |
| `--analyzer` | | `string` | `""` | External analyzer binary (e.g., `snake-eyes`) for language-neutral test-to-target mapping |
| `--language` | | `string` | `""` | Target language for analyzer discovery (e.g., `python`) |
| `--target` | | `string` | `""` (all) | Restrict analysis to tests that exercise this specific function |
| `--verbose` | `-v` | `bool` | `false` | Show detailed assertion and mapping information |
| `--include-unexported` | | `bool` | `false` | Include unexported functions (auto-enabled for `package main`) |
| `--config` | | `string` | `""` (search CWD) | Path to `.gaze.yaml` config file |
| `--analysis-root` | | `string` | `""` (CWD) | Analyze this directory as if Gaze was started there: discovery — module root, packages, tests, the external analyzer session root — follows it, while `.gaze.yaml`, an explicitly passed `--config` path, and outputs still resolve from the invocation directory. See [Analysis root](#analysis-root). |
| `--contractual-threshold` | | `int` | `-1` (from config or 80) | Override contractual confidence threshold |
| `--incidental-threshold` | | `int` | `-1` (from config or 50) | Override incidental confidence threshold |
| `--min-contract-coverage` | | `int` | `0` (no limit) | CI gate: fail if any test's contract coverage is below this percentage |
| `--max-over-specification` | | `int` | `0` (no limit) | CI gate: fail if any test's over-specification count exceeds this value |
| `--ai-mapper` | | `string` | `""` | AI backend for assertion mapping fallback: `claude`, `gemini`, `ollama`, or `opencode` |
| `--ai-mapper-model` | | `string` | `""` | Model name for AI mapper (required for `ollama`) |

> **Note**: Go-specific flags (`--target`, `--ai-mapper`, `--include-unexported`) are rejected when `--analyzer` or `--language` is set. The external analyzer provides its own test-to-target mapping and assertion detection, so those Go-only analysis features do not apply.

When the external analyzer does not support `test_mapping` (or the call fails), `gaze quality` degrades gracefully: it reports zero contract coverage and sets a stable `reason` field in the JSON summary (`test_mapping_unavailable` or `test_mapping_error`) instead of failing.

## Configuration Interaction

The following flags interact with `.gaze.yaml`:

| Flag | Config Key | Behavior |
|------|-----------|----------|
| `--config` | — | Specifies the config file path. If omitted, Gaze searches for `.gaze.yaml` starting from the invocation directory — the current working directory, narrowed to its enclosing module root. `--analysis-root` does not move this search. |
| `--contractual-threshold` | `classification.thresholds.contractual` | Overrides the config value when set. Valid range: 1–99. |
| `--incidental-threshold` | `classification.thresholds.incidental` | Overrides the config value when set. Valid range: 1–99. |

Classification thresholds directly affect contract coverage: a lower contractual threshold means more effects are classified as contractual, which changes the denominator of the coverage ratio.

See [Configuration Reference](../configuration.md) for all `.gaze.yaml` options.

## Analysis root

`--analysis-root <dir>` makes the run behave as if Gaze had been started in `<dir>`: everything the run *discovers* — the module root, package patterns, test files, and the external analyzer's session root — anchors to the resolved directory, and report paths render relative to it. In effect, `gaze quality --analysis-root X ./...` behaves like `(cd X && gaze quality ./...)`, with the exceptions below.

The exceptions resolve from the directory Gaze was invoked in: discovered configuration (`.gaze.yaml` — its search never moves to the root, so the analyzed tree's own config does not silently apply) and an explicitly passed `--config` path. The same split applies to [`gaze report`](report.md#analysis-root) and [`gaze crap`](crap.md#analysis-root).

The motivating use case is review automation: a pull request head materialized as a detached worktree under `.uf/review-head/<id>` can be assessed in place, without a `cd` that would disturb the surrounding pipeline. Omitting the flag keeps working-directory behavior exactly as before.

Only `gaze report`, `gaze crap`, and `gaze quality` accept the flag; `gaze analyze`, `gaze docscan`, and `gaze self-check` do not.

## CI Threshold Behavior

The `--min-contract-coverage` and `--max-over-specification` thresholds are evaluated **per test-target pair**, not on the package average. This means every individual test must meet the threshold, not just the average across all tests.

When SSA construction fails (degraded mode), CI thresholds are automatically skipped to avoid false-positive failures from zero-valued metrics. A warning is printed to stderr.

## External Analyzer Mode

When `--analyzer` or `--language` is set, quality reports are built from the external analyzer's `test_mapping` data. A test function's mappings can reference more than one target function, and each report unions the contractual effects of every mapped target, so a single test's gaps can belong to different functions. Gap rows name the function that owns each gap rather than the report's first mapped target:

- Text: gap lines are prefixed with the owning function (e.g., `- [(*Store).Save] ReturnValue: ...`).
- HTML: gap items are prefixed with the owning function.
- JSON: `contract_coverage.gap_targets` carries the owning function for each gap, index-parallel to `gaps` (entry `i` identifies the function that owns `gaps[i]`; see [JSON Schemas](../json-schemas.md)).
- `gaze report --format=markdown`: the coverage-gaps table's Target column names the owning function.

When per-gap attribution is absent (the Go-native path never populates `gap_targets`, and a malformed or truncated `gap_targets` payload can lose it), gap rows fall back to the report-level target label.

Quality output in this mode is deterministic across runs on identical input: identical analyzer responses produce byte-identical JSON, text, HTML, and `gaze report` markdown output. Gap order is canonical: gaps are grouped by owning target in (package, function) order, with each target's effects in analysis-result order (the order the analyzer reported them) within its group. Ties elsewhere (same-named tests in different files, equal contract-coverage percentages) break deterministically by test function, then test location.

## HTML Output

Select `--format=html` to write a complete quality report as HTML. The report represents each resolved test-target pair and its package summary, including identities, contract coverage, over-specification, and assertion-detection confidence. When available, it also includes gaps and hints, discarded returns, remediation suggestions, ambiguous effects, unmapped assertions and their reasons, skipped-test diagnostics, lowest-coverage tests, and SSA degradation details.

Empty and degraded analyses remain explicit. The report states when no test-target pairs were resolved and includes available skipped-test, SSA degradation, or unavailable-analysis reasons without inventing findings or presenting unavailable metrics as measured zeroes.

HTML reports are self-contained files with inline styling. They do not load external stylesheets, fonts, images, scripts, or other network resources, and their content remains readable offline without JavaScript.

## Examples

### Basic quality assessment

```bash
gaze quality ./internal/crap
```

```text
Test Quality Report
═══════════════════════════════════════════════════════════════

  Test: TestFormula_ZeroCoverage
  Target: Formula
  Contract Coverage: 100% (1/1 contractual effects asserted)
  Over-Specification: 0 (0.00 ratio)

  ...

Summary
  Total tests: 12
  Average contract coverage: 85.0%
  Total over-specifications: 2
```

### Assess all packages in a module

```bash
gaze quality ./...
```

Expands `./...` to all packages with test files and reports quality metrics for each. Packages without tests are skipped with a warning.

### CI quality gate

```bash
gaze quality ./internal/crap --min-contract-coverage=80
```

Exits with code 1 if any test's contract coverage falls below 80%. All violations are reported at once.

### Verbose output with assertion mapping details

```bash
gaze quality ./internal/crap --verbose
```

Shows which assertions map to which side effects, the mapping confidence level, and the mapping pass that matched (direct identity, indirect root, helper bridge, or inline call).

### JSON output

```bash
gaze quality ./internal/crap --format=json | jq '.quality_summary'
```

See [JSON Schemas](../json-schemas.md) for the full output structure.

### Write an HTML report to a file

```bash
gaze quality ./... --format=html > quality-report.html
```

## See Also

- [Quality](../../concepts/quality.md) — test-target pairing, assertion mapping, and contract coverage
- [Classification](../../concepts/classification.md) — how contractual/incidental labels affect coverage
- [JSON Schemas](../json-schemas.md) — schema reference for `--format=json` output
- [Configuration](../configuration.md) — `.gaze.yaml` options including classification thresholds
- [`gaze analyze`](analyze.md) — detect side effects (step 1 of the quality pipeline)
- [`gaze crap`](crap.md) — CRAP scoring (uses contract coverage from quality)
