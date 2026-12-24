# Proposal: Analysis-Root Argument

## Why

unbound-force/unbound-force#1211 (review-head-preflight) makes
`/uf.review-pr` and `/uf.review-council` run local gates against a PR's
frozen head. When the reviewer's checkout is not already that head, the
head is materialized as a detached git worktree under
`.uf/review-head/<id>` and pre-flight runs there.

`gaze-reporter` has no way to target a directory other than the agent's
working directory, so the council currently **skips Gaze (Phase 1b)
whenever the head is in a worktree**, with the note "Gaze skipped: the
PR head is in a temporary worktree and gaze-reporter has no root
argument". Gaze only runs when the reviewer's checkout is already the
clean PR head.

Agent session audits from 2026-12-12 to 2026-12-24 across three machines
found **117 of 117 PR head preparations produced worktrees, zero
produced checkouts** — so dispatched PR reviews of Go repos currently
get no Gaze data at all: the `divisor-gaze-testing` reviewer still runs,
but from the diff alone, without CRAP or contract-coverage numbers.
Issue #378.

The `gaze` CLI itself has the same limitation: every analysis command
resolves its analysis root from `os.Getwd()`. A caller who cannot
`chdir` (a review agent whose working directory must stay in the
reviewer's checkout, a CI step that analyzes a mounted or materialized
tree) cannot point Gaze at that tree at all.

## What Changes

- Add an optional `--analysis-root <dir>` flag to `gaze report`, `gaze
  crap`, and `gaze quality` (both the Go-native and external-analyzer
  paths). When set, the whole analysis behaves **as if gaze had been
  started in `<dir>`**: module-root discovery, package discovery,
  coverage generation (`go test` runs with its working directory at the
  resolved module root), CRAP/quality/classification/docscan source
  reads, `.gaze.yaml` discovery, and auto-detected baseline resolution
  all start from the root.
- Omitting the flag keeps today's behavior byte-for-byte: the analysis
  root is the working directory, exactly as now.
- Report paths remain relative to the analysis root: `crap.Score.File`
  relativizes against the resolved module dir and `quality` sanitizes
  against `quality.Options.ModuleDir`, so a report run against a
  worktree shows `internal/foo/bar.go`, not
  `/repo/.uf/review-head/<id>/internal/foo/bar.go`.
- Explicitly-passed file-path flags (`--coverprofile`, `--baseline`,
  `--baseline-root`, `--config`) and output destinations (stdout,
  `$GITHUB_STEP_SUMMARY`, the system temp directory) resolve from the
  invocation working directory, unchanged.
- The `gaze-reporter` agent (`.opencode/agents/gaze-reporter.md` and its
  embedded mirror) accepts an `--analysis-root <path>` argument: it
  parses the flag out of `/gaze`'s arguments, validates the directory,
  reads `.gaze.yaml` and project markers from the root, forwards
  `--analysis-root <path>` to every `gaze` invocation it drives, and
  prefers the root's own `cmd/gaze` source when building Gaze from
  source (dogfood parity with the CI `build-from-source` pattern).
- The `/gaze` command doc (`.opencode/commands/gaze.md` and its embedded
  mirror) documents the argument.
- Reference docs (`docs/reference/cli/report.md`, `crap.md`,
  `quality.md`) document the flag and its path-resolution rules.

**In scope**: the Gaze half only. The review commands that pass the
prepared root (`/uf.review-pr`, `/uf.review-council`) are a separate
follow-up change in the unbound-force repository
(unbound-force/unbound-force#1722).

## Capabilities

### New Capabilities

- `analysis-root`: `gaze report`, `gaze crap`, and `gaze quality` accept
  an optional `--analysis-root <dir>` argument that relocates every
  analysis input the commands discover today (module root, packages,
  coverage, config, baseline) while explicit file-path flags and output
  destinations stay anchored to the invocation directory;
  `gaze-reporter` accepts and forwards the same argument.

### Modified Capabilities

- `gaze report` command: new optional `--analysis-root` flag.
- `gaze crap` command: new optional `--analysis-root` flag.
- `gaze quality` command: new optional `--analysis-root` flag.
- `gaze-reporter` agent: new optional `--analysis-root` argument
  parsing, root-aware config/marker detection, root-preferred source
  builds, and flag forwarding.

### Removed Capabilities

- None.

## Impact

### Files Modified

- `cmd/gaze/main.go` — `--analysis-root` flag registration and
  pre-flight validation on `report`/`crap`/`quality`;
  `resolveAnalysisRoot` helper; `analysisRoot` fields on
  `reportParams`/`crapParams`/`qualityParams`; `resolveReportModuleDir`,
  `resolveBaselineAndCompare` call sites, `runQuality`'s config search,
  and the external-session initializers take the resolved root.
- `internal/loader/loader.go` — `Load` and `IsMainPkg` gain a directory
  parameter (`packages.Config.Dir`), closing the last cwd-bound package
  loads.
- `internal/analysis/analyzer.go` — `Options` gains a `Dir` field;
  `LoadAndAnalyze` loads in that directory.
- `internal/provider/goprovider/` — `LoadTestPackage` gains a directory
  parameter; side-effect/contract-coverage paths thread the module dir
  into the dir-aware loaders.
- `internal/aireport/runner_steps.go` — quality/classify step seams
  thread `moduleDir` into the dir-aware loaders;
  `quality.Options.ModuleDir` set on the CLI quality path.
- `internal/diff/git.go` — `GitDiffer` gains a `Dir` field so
  `--gate-on-change` runs git in the analysis root (the `Differ`
  interface is unchanged).
- `internal/quality/` — no API change; `Options.ModuleDir` already
  exists and is now populated on the `gaze quality` CLI path.
- `.opencode/agents/gaze-reporter.md` +
  `internal/scaffold/assets/agents/gaze-reporter.md` (byte-identical
  mirror) — analysis root parsing, detection, forwarding, and
  source-build preference.
- `.opencode/commands/gaze.md` +
  `internal/scaffold/assets/commands/gaze.md` (byte-identical mirror) —
  argument documentation.
- `docs/reference/cli/report.md`, `docs/reference/cli/crap.md`,
  `docs/reference/cli/quality.md` — flag rows and path-resolution
  semantics.
- `README.md` — reviewed; adjusted only where inaccurate.
- Tests across `cmd/gaze/`, `internal/loader/`, `internal/analysis/`,
  `internal/provider/goprovider/`, `internal/aireport/`,
  `internal/diff/`, and `internal/scaffold/` (embedded-asset
  byte-identity).

### Behavior Changes

- New optional flag on three commands; every run that omits it is
  unchanged.
- With `--analysis-root <dir>`: source, coverage, config discovery, and
  baseline auto-detection read from `<dir>`; report paths render
  root-relative; `go test` runs with `<dir>` (or the module root found
  from it) as its working directory.
- With `--analysis-root <dir>` set, `--gate-on-change` runs git in the
  resolved module dir instead of the raw process working directory;
  flag-omitted runs keep today's gate behavior byte-for-byte (the
  subdirectory diff quirk is pre-existing, out of scope; noted in design
  D6).
- `gaze quality` now populates `quality.Options.ModuleDir`, so
  SSA-degradation causes and sanitized paths render module-relative on
  the CLI path (report pipeline already did this).
- No protocol, JSON schema, exit-code, or output-format changes. The
  external-analyzer protocol is untouched — `root_path` already carries
  the root (docs/protocol.md).

### Constitution Alignment — Unbound Force Org Constitution

Assessed against the Unbound Force org constitution.

### I. Autonomous Collaboration

**Assessment**: PASS

The flag is a self-describing artifact boundary: callers hand Gaze a
directory and receive the same machine-parseable report, with no runtime
coupling to the caller's working directory. The review council can pass
the prepared head root as data instead of skipping the Gaze phase, and
the agent's report (verbatim rendered report plus assessment) remains a
well-formed artifact regardless of where the analyzed tree lives.

### II. Composability First

**Assessment**: PASS

Gaze remains independently usable alone: the flag is optional, defaults
to today's working-directory behavior, and adds no mandatory dependency.
The external-analyzer contract is unchanged (`root_path` already exists
in the protocol), so existing analyzers keep working without
modification. Gaze-reporter gains capability without requiring any
particular caller — the review-command integration is a separate,
independently shippable change (unbound-force/unbound-force#1722).

### III. Observable Quality

**Assessment**: PASS

Output shape, formats, provenance metadata, and threshold gates are
unchanged; only the source of the analyzed tree moves. Report paths stay
machine-parseable and are root-relative (acceptance criterion), so
findings name `internal/foo/bar.go` rather than an ephemeral worktree
path. A pre-flight validation error names the offending
`--analysis-root` value, keeping failures actionable and attributable.

### IV. Testability

**Assessment**: PASS

The root resolution is a pure, table-testable function; the dir-aware
loaders (`loader.Load`, `IsMainPkg`, `LoadTestPackage`,
`analysis.Options.Dir`) are testable against `t.TempDir()` fixtures
without external services; and the full omission-compatibility contract
is pinnable with hermetic tests (two temp modules, cwd outside both).
`GitDiffer` keeps its injectable `Differ` seam with a `Dir` field.

### Constitution Alignment — Gaze Project Constitution

Assessed against the Gaze project constitution
(`.specify/memory/constitution.md` v1.4.0).

- **I. Accuracy — PASS.** Today a review against a worktree head
  produces *no* Gaze analysis at all; after the change it produces the
  same analysis a checkout run would, from the exact frozen head. The
  equivalence (`--analysis-root X` ≡ run in `X`) is pinned by an
  automated byte-identity test, and report paths keep naming real files
  root-relative.
- **II. Minimal Assumptions — PASS.** No source annotation,
  restructuring, or new config keys; one optional flag with an explicit,
  documented semantic. The flag is enforced at the analysis entry point
  (validated pre-flight; a missing directory is a hard error, never
  silently ignored), and the no-flag default is unchanged for every
  supported environment.
- **III. Actionable Output — PASS.** Reports keep identifying the
  specific test, target, and unasserted change — now against trees that
  were previously unreachable. Invalid roots fail before analysis with a
  diagnostic naming the path; metrics stay comparable across runs
  because the same tree analyzed via the flag or via `chdir` yields
  identical output.
- **IV. Testability — PASS.** Every touched seam stays injectable
  (`Differ`, `analyzeFunc`, provider interfaces); new code paths are
  covered by hermetic tests using `t.TempDir()` modules and `t.Chdir`,
  run under `-race -count=1` per CI.
