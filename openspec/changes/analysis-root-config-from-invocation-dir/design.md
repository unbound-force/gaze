## Context

`--analysis-root` (`analysis-root-argument`, #552) makes `gaze report`,
`gaze crap`, and `gaze quality` analyze a directory other than the
working directory. Its design D1 chose "as-if-cwd" semantics for
*everything*, including `.gaze.yaml` discovery and auto-detected
`.gaze/baseline.json` resolution (AR-FR-004). In the flag's motivating
deployment — review automation analyzing a PR head detached worktree —
that choice lets the tree under review pick its own thresholds,
excludes, and baseline. The human has reversed the original
automatically-recorded decision (c0c67dd4): the invocation directory
is the trusted side. The behavior is unreleased (post-v2.9.0), so the
fix needs no compatibility window.

The complete inventory of config/baseline consumption sites that
currently seed from the analysis root (`moduleDir`):

- `cmd/gaze/main.go`: the `runCrap` exclude load
  (`config.LoadFromDir(p.moduleDir, …)`), `resolveBaselinePath`
  (config-key `baseline.file` lookup plus the default
  `<moduleDir>/.gaze/baseline.json`), `loadAndCompare`
  (`CompareOptions`), `initExternalSession` (analyzer discovery +
  exclude, feeding `adapter.Providers.Exclude`), `loadQualityConfig`
  (walk-up search seeded with `moduleDir`), and the report pipeline's
  seeds via `resolveReportModuleDir`.
- `internal/aireport/runner_steps.go`: `buildCRAPStepOptions` (exclude
  load), `runQualityStep`, `runClassifyStep`, `RunDocscanStep`, and
  the `resolveQualityDeps` default `loadConfig`.
- `internal/provider/goprovider/contract.go`:
  `buildContractCoverageFuncImpl` loads `.gaze.yaml` for
  classification thresholds via `deps.loadCfg(moduleDir, …)`.
- `internal/config/config.go`: `LoadFromDir` reads `<dir>/.gaze.yaml`
  directly (no walk-up); the CLI's `loadConfig` helper performs the
  walk-up (`loader.FindModuleRoot` then fallback).

Constitution alignment is assessed in the proposal; this design
implements it. The decisions below favor Observable Quality (each rule
is deterministic and pinned by tests) and Testability (each seam is
injectable), per org principles III and IV.

## Goals / Non-Goals

### Goals

- With `--analysis-root` set, `.gaze.yaml` discovery and auto-detected
  baseline resolution start from the invocation working directory on
  all three commands, applying exactly the lookup each command applies
  when the flag is omitted — config discovery stops being an input of
  the analysis root.
- A config or baseline present only at the analysis root is not read.
- All `.gaze.yaml` content follows: thresholds, excludes, baseline
  settings, classification thresholds, analyzer discovery, docscan
  options.
- The `gaze-reporter` agent detects analyzer/language from the working
  directory.
- Flag help, CLI docs, and the agent prompt (plus embedded mirror)
  match the new rule.
- Flag-omitted behavior is byte-identical to today; every existing
  test seam is preserved.

### Non-Goals

- Explicit flag resolution (`--config`, `--baseline`,
  `--baseline-root`, `--coverprofile`) — AR-FR-005 is untouched.
- The external-analyzer protocol: `root_path` and the analyzer
  subprocess contract stay as AR-FR-006 defines them.
- `gaze analyze`, `gaze docscan`, and `gaze self-check` — outside the
  flag surface (prior design D5), unchanged.
- The agent's build-from-source preference (it still prefers the
  root's `cmd/gaze` when the root is a Gaze checkout). Building from
  the head tree executes head-tree code — a known, separately accepted
  dogfood-parity trade-off from the prior change, out of this issue's
  scope.
- `printIgnoredPromptNotice` and `reportMetadata` — they read the
  analyzed tree's OpenCode layout and go.mod, not `.gaze.yaml` or the
  baseline; they stay anchored to the analysis root.
- Exclude-pattern *relativization*: patterns are matched against
  analysis-root-relative paths (`loader.ExcludePackages`,
  `pathglob`); only where the patterns are *read from* changes.

## Decisions

### D1 — The rule: config discovery ignores the analysis root

Rather than inventing a second config-lookup mode, the flag-set run
reuses the flag-omitted lookup verbatim: each command seeds its config
discovery from the invocation working directory exactly as it does
today when the flag is absent. This makes the spec's rule literal —
"the same lookup the same command applies when the flag is omitted" —
and gives an implementation invariant: **config discovery is identical
whether or not `--analysis-root` is set, for the same working
directory.**

Mechanically, each command thread gains an optional *config dir* value
with an empty-string sentinel meaning "use `moduleDir` as today". The
sentinel preserves flag-omitted behavior byte-for-byte and keeps every
existing test that injects `moduleDir` working unmodified (the same
pattern the prior change used for `GitDiffer.Dir`, design D6 there).
Only when `--analysis-root` is set does the command populate the
config dir from the invocation directory.

### D2 — Deriving the invocation config dir per path

Each command derives its invocation config dir the way its own
flag-omitted twin derives config from cwd:

- **Go-native paths** (`runCrap` exclude/baseline/compare,
  `loadQualityConfig`, report steps, the goprovider contract-coverage
  config load): walk up from the invocation directory via
  `loader.FindModuleRoot`. Where the twin hard-fails when no module
  encloses the directory, the flag-set path **degrades gracefully** to
  the invocation directory itself — the analysis of the root must not
  fail merely because the reviewer's working directory is a scratch
  directory (delta scenario "Invocation directory outside any module
  still analyzes the root"). Defaults apply when that directory has no
  `.gaze.yaml`.
- **External-analyzer paths** (`initExternalSession`): the raw
  invocation directory, no walk-up — mirroring the external path's
  existing `LoadFromDir(moduleDir)` direct read.
- `os.Getwd` failure fails the run before any analysis starts
  (mirroring AR-FR-001 pre-flight failure style).

A single helper on the cmd layer encapsulates this
(seed-from-invocation, native-vs-external narrowing) so the three
commands share one definition.

### D3 — Threading per command

- **`runCrap`** (`crapParams`): the cobra layer seeds `moduleDir` from
  cwd today. When the flag is set, capture that pre-root value as the
  config seed before `moduleDir` is overwritten with the resolved
  root, then derive the config dir per D2. The config dir feeds: the
  exclude load, `resolveBaselinePath` (both the `baseline.file`
  config-key lookup and the default `<configDir>/.gaze/baseline.json`),
  `loadAndCompare`'s `CompareOptions`, and the
  `GoContractCoverageProvider` (below). Tests keep injecting the seed
  through the existing params struct — no `chdir` required.
- **`runQuality`**: `loadQualityConfig`'s search dir becomes the
  invocation directory (via the helper) when the flag is set, the
  `resolveAnalysisRoot` result otherwise — the walk-up lives inside
  `loadConfig` either way, so flag-omitted runs are untouched. The
  external path passes the config dir into `initExternalSession`.
- **`runReport`**: `RunnerOptions` gains `ConfigDir string` (empty =
  `ModuleDir`, resolved once in `Run`), threaded through
  `runProductionPipeline` into `runCRAPInto` (exclude load + provider
  config dir), `runQualityInto`, `runClassifyInto`, and
  `runDocscanInto` (config from the config dir; the scan tree stays
  `ModuleDir`). The external report path threads the same config dir
  into `initExternalSession` (whose session `RootPath` stays the
  analysis root) and `RunDocscanStep`.
- **`internal/provider/goprovider`**:
  `GoContractCoverageProvider` gains a `ConfigDir string` field; zero
  value preserves the `rootDir` behavior, so the `crap.ContractCoverageProvider`
  interface, `PrebuildContractCoverage`, mock providers, and the
  existing stub-based tests are untouched. `buildContractCoverageFuncImpl`
  reads `.gaze.yaml` from the config dir when set.
- **`initExternalSession`**: gains a config-dir parameter; the
  session's `root_path` forwarding is unchanged (AR-FR-006). Its other
  callers outside the flag surface (`gaze docscan` at `runDocscan`)
  pass their existing cwd-derived value — behavior unchanged there.

### D4 — Baseline specifics

`resolveBaselinePath` seeds both the `baseline.file` config-key lookup
and the default `.gaze/baseline.json` from the config dir. A relative
`baseline.file` resolves against the config dir (the config's home).
`crap.ReconcileBaselinePaths` (`--baseline-root`) still relativizes
historical baseline *contents* against the analysis `moduleDir` — the
baseline file's location and the module its function paths refer to
are separate concerns; only the former moves.

### D5 — Agent detection from the working directory

`.opencode/agents/gaze-reporter.md` (and its byte-identical embedded
mirror `internal/scaffold/assets/agents/gaze-reporter.md`, enforced by
`TestEmbeddedAssetsMatchSource`): the "Analysis Root" Detect step reads
`.gaze.yaml` and language markers from the working directory — never
from the root — with the trust-boundary rationale replacing the
current "must not read the reviewer's checkout config" sentence. The
build-from-source preference and diagnostics rendering are untouched.
`/gaze`'s command doc (`commands/gaze.md`) was reviewed: it says the
agent "runs every analysis there", which remains true (analysis, not
config); no change needed there.

### D6 — Surface text

- Flag help on all three commands (currently "module/package/coverage
  /config discovery follows it…"): config and auto-detected baseline
  move to the invocation-directory side of the sentence.
- `docs/reference/cli/{report,crap,quality}.md`: the flag-table rows
  and the "Analysis root" sections' discovery lists move
  `.gaze.yaml`/baseline to the exception side; the "(cd X && gaze
  …)" mental-model sentence gains the config/baseline exception next
  to `--coverprofile`.
- The report docs' "one exception below" paragraphs become the
  exceptions list (explicit file-path flags plus discovered config and
  baseline).

### D7 — Delta mechanics and archive ordering

The delta uses RENAMED (AR-FR-004 old name → new name) plus MODIFIED
(AR-FR-004 new text, AR-FR-007) with "Previously:" lines that name the
superseded scenarios, following the repo's established delta style
(e.g. `archive/2026-03-14-ssa-goroutine-panic`). The sync applies the
rename first, then the modification. `openspec/specs/analysis-root/`
does not exist yet — `analysis-root-argument` is still active — and a
RENAMED/MODIFIED delta can only sync against an existing main spec
(`openspec validate` reports this as an INFO today). **Archive
`analysis-root-argument` before archiving this change.**

## Risks / Trade-offs

- **Scratch invocation directory degrades to defaults.** A reviewer
  invoking from a directory with no `.gaze.yaml` and no module gets
  defaults and Go-native analysis even when the root declares
  analyzers. Accepted: that is the trusted side speaking. The normal
  review flow runs from a checkout of the project under review, where
  detection is unaffected.
- **Native/external lookup asymmetry in subdirectories.** Native
  paths walk up to the enclosing module; external paths read the
  invocation directory directly. This matches each path's existing
  flag-omitted behavior — the rule D1 commits to — at the cost of two
  lookup shapes in one flag. Documented per-command in the docs.
- **Root-side governance is silently ignored.** A PR carrying a
  loosened `.gaze.yaml` no longer gets its way, but nothing announces
  that its config went unread. A stderr notice was considered and
  rejected: the flag-omitted twin prints no such notice, and D1
  requires flag-set runs to match the twin exactly.
- **Agent/CLI detection divergence risk.** The agent detects from the
  working directory and the CLI now reads session config from the same
  directory — alignment is the point of D5. But the agent also sniffs
  language *markers* from the working directory; a scratch invocation
  directory defeats detection there too (same accepted trade-off as
  the first bullet).
