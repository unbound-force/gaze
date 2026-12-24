# Design: Analysis-Root Argument

## Context

Every analysis command in `cmd/gaze/main.go` resolves its analysis root
from `os.Getwd()` at the top of its `RunE`:

- `runCrap` — `crapParams.moduleDir` starts as the working directory,
  then `loader.FindModuleRoot(p.moduleDir)` narrows it to the Go module
  root (the external-analyzer path passes the working directory through
  as the session's module dir).
- `runQuality` / `runQualityWithExternalAnalyzer` — `moduleDir` from
  `os.Getwd()`, feeding `loader.ResolvePackagePaths`,
  `loader.ExcludePackages`, `loader.LoadModule`, and
  `initExternalSession`.
- `runReport` — `resolveReportModuleDir(p)` reads `os.Getwd()`, returns
  it verbatim on the external path, and `loader.FindModuleRoot(cwd)` on
  the Go-native path; the resolved dir flows into
  `aireport.RunnerOptions.ModuleDir`, which every step function already
  threads (`runCRAPStep`, `runQualityStep`, `runClassifyStep`,
  `RunDocscanStep`).
- `runDocscan`, `runAnalyze`, `runSelfCheck` — same pattern, not in this
  change's flag surface (see D5).

Most of the machinery below the command layer is **already
directory-parameterized**:
`loader.ResolvePackagePaths`/`LoadModule`/`ExcludePackages` set
`packages.Config.Dir`; `crap.ParseCoverProfile` and
`resolveModulePackages` fall back to the working directory only when
their dir argument is empty; `GoLineCoverageProvider.Coverage` runs `go
test` with `cmd.Dir = moduleDir`; `GoComplexityProvider.Analyze` and the
cognitive provider resolve through `crap.ResolvePatterns(patterns,
rootDir)`; `crap.Analyze` relativizes `Score.File` against `moduleDir`;
the external-analyzer protocol carries the root as the `root_path`
parameter (docs/protocol.md) and `adapter.Session` forwards `rootDir`
into every method; config and baseline loading (`config.LoadFromDir`,
`resolveBaselinePath`) take the module dir.

Four loaders are **not** directory-aware and silently resolve against
the process working directory:

1. `loader.Load(pattern)` — no `packages.Config.Dir`. Reached by
   `analysis.LoadAndAnalyze` (side-effect detection), `runClassify` /
   `runClassifyResults` (target-package load for classification),
   `GoSideEffectAnalyzer.Analyze`, and `goprovider`'s contract-coverage
   path.
2. `loader.IsMainPkg(pkgPath)` — no `Dir`. Reached by
   `autoDetectMainPkg`, the report classify/quality steps,
   `GoSideEffectAnalyzer`, and the contract-coverage provider.
3. `goprovider.LoadTestPackage(pkgPath)` — no `Dir` (`Tests: true`).
   Reached by the `gaze quality` CLI path and the contract-coverage
   provider.
4. `analysis.LoadAndAnalyze(pattern, opts)` — delegates to
   `loader.Load`; its `Options` struct has no directory field.

One auxiliary path is also working-directory-bound:
`diff.GitDiffer.Diff` runs `git diff` with no `cmd.Dir` (used by `gaze
crap --gate-on-change`).

The motivation (issue #378): review-head-preflight materializes PR heads
as detached worktrees under `.uf/review-head/<id>`, `gaze-reporter`
cannot target them, and the review council skips its Gaze phase for
every worktree-prepared head — which is all of them in the observed
audit (117/117). This change is the Gaze half; the review-command
consumption is unbound-force/unbound-force#1722.

## Goals / Non-Goals

### Goals

- `--analysis-root <dir>` on `gaze report`, `gaze crap`, and `gaze
  quality`, native and external paths, with "as-if-started-in-`<dir>`"
  semantics for everything the analysis discovers.
- Omitting the flag is byte-identical to today (acceptance criterion 1).
- Report paths render relative to the root (acceptance criterion 3,
  satisfied by the existing relativization once the root flows).
- Close the four cwd-bound loader gaps so the semantic actually holds
  end-to-end.
- `gaze-reporter` accepts, validates, and forwards the argument;
  detection (`.gaze.yaml`, language markers) and source builds follow
  the root.
- Keep the external-analyzer protocol, JSON schemas, output formats, and
  exit codes untouched.

### Non-Goals

- No `--analysis-root` on `gaze analyze`, `gaze docscan`, `gaze
  self-check`, `gaze init`, or `gaze schema` (D5).
- No review-command changes (`/uf.review-pr`, `/uf.review-council` pass
  the prepared root in unbound-force/unbound-force#1722; the worktree
  note text lives there).
- No protocol version bump or analyzer-subprocess working-directory
  change — `root_path` is the contract.
- No new config keys in `.gaze.yaml`; the root is a per-invocation
  argument, not project state.
- No change to how explicitly-passed file-path flags resolve.

## Decisions

### D1: One flag, three commands, "as-if-cwd" semantics

`--analysis-root <dir>` on `report`, `crap`, and `quality`. Semantics:
with the flag, the run behaves exactly as if the gaze process had been
started in `<dir>`, for everything the run *discovers* — module root
(walk up from `<dir>`), packages, coverage, source, `.gaze.yaml`,
auto-detected baseline, docscan documents — while things the caller
*passes explicitly* or that are *output* stay anchored to the
invocation: `--coverprofile`, `--baseline`, `--baseline-root`,
`--config` resolve against the invocation working directory, and stdout
/ `$GITHUB_STEP_SUMMARY` / system temp are unchanged. This is the
one-sentence mental model the docs can state and the tests can pin:
`gaze <cmd> --analysis-root X ...` ≡ `(cd X && gaze <cmd> ...)` with
file arguments still resolved by the caller.

Alternatives rejected:

- *Config from the invocation directory* (the other reading of "config
  and output stay where they are today" in issue #378): rejected because
  `.gaze.yaml` is per-project state of the analyzed tree — reading the
  reviewer's checkout config while analyzing a PR head would
  misconfigure the analysis whenever the PR changes its own config, and
  would be incoherent when the root is a foreign project. The chosen
  model keeps the *rule* ("config lives at the analyzed project's root")
  unchanged; only which tree that is moves. The issue text admits both
  readings; this design resolves it as above because it is the only
  coherent per-project semantic and matches the review use case. The
  resolution was confirmed and recorded during the spec review (decision
  `c0c67dd4-4064-417a-ae4d-7861c9915d71` in the human-decision record);
  if the other reading were ever wanted, only `loadQualityConfig`'s
  search dir and the `LoadFromDir` argument change; the flag plumbing is
  unaffected.
- *A positional argument*: rejected — the three commands take package
  patterns as positionals; a flag is unambiguous, matches
  `--baseline-root` naming precedent, and lets the agent and review
  commands append it without disturbing mode/pattern parsing.

### D2: Root resolution is one shared, pre-flight-validated helper

`resolveAnalysisRoot(flagValue string) (string, error)` in
`cmd/gaze/main.go`:

- Omitted flag → `os.Getwd()`, preserving today's behavior byte-for-byte
  (including the `getting working directory` error text). A flag
  explicitly set to an empty value fails pre-flight — cobra's
  `Changed()` distinguishes omitted from empty at the command layer, so
  an interpolated empty variable in a review pipeline fails closed
  instead of silently analyzing the wrong tree (AR-FR-001).
- Non-empty input → `os.Stat` pre-flight (mirroring the `--coverprofile`
  FR-004/005 style): a missing path, a non-directory, or a value that
  cannot be stat'd (permission denied) fails with `--analysis-root %q:
  ...` before any analysis starts — preserving the underlying `os.Stat`
  error text alongside the quoted value — where the value is truncated
  to 200 runes before `%q` quoting (the `quality.SanitizeCause`
  precedent) so control characters and ANSI escapes in a flag value
  cannot corrupt stderr, `$GITHUB_STEP_SUMMARY`, or review comments
  (AR-FR-001). The symlink-evaluation fallback warning uses the same
  truncated, quoted rendering (AR-FR-001). A value that passes
  validation is canonicalized once here — `filepath.Abs` then
  `filepath.EvalSymlinks`, falling back to the Abs path with a warning
  when symlink evaluation fails — and every downstream consumer uses the
  canonical path, so two filesystem names for the same tree produce
  identical reports (AR-FR-001).

Each command's `RunE` computes `base, err :=
resolveAnalysisRoot(analysisRoot)` and substitutes `base` wherever
`os.Getwd()` is read today; the existing
`FindModuleRoot`/external-branch narrowing then proceeds identically
(`resolveReportModuleDir` narrows to `base`, `runCrap` to
`FindModuleRoot(base)`, `runQuality` uses `base` for pattern resolution
and `FindModuleRoot` where it currently walks from cwd). One helper, one
validation site, three thin call sites — no per-command divergence (DRY,
AP-002).

The `analysisRoot` string rides
`reportParams`/`crapParams`/`qualityParams` so the extracted `runXxx`
bodies stay unit-testable without cobra (AP-003).

### D3: Close the four cwd-bound loader gaps by threading a dir parameter

Signature changes (all under `internal/`, no external API):

- `loader.Load(dir, pattern string)` — sets `packages.Config.Dir`. Every
  current caller (`analysis.LoadAndAnalyze`, `runClassify`,
  `runClassifyResults`, `GoSideEffectAnalyzer.Analyze`, `goprovider`
  contract coverage) has the module dir in scope at its call site; none
  genuinely wants the process cwd. No cwd-defaulting wrapper is kept — a
  `Load(pattern)` that silently reads cwd would be exactly the footgun
  this change removes (Zero-Waste).
- `loader.IsMainPkg(dir, pkgPath string)` — same treatment;
  `autoDetectMainPkg` gains a `moduleDir` parameter.
- `goprovider.LoadTestPackage(dir, pkgPath string)` — sets `Dir` with
  `Tests: true`.
- `analysis.Options` gains `Dir string`; `LoadAndAnalyze` loads in
  `opts.Dir`.

The report pipeline's `qualityPipelineDeps` seams (`d.loadAndAnalyze`,
and any seam wrapping the above loaders) gain the dir parameter
alongside their existing arguments, keeping the dependency-injection
shape and its tests intact. The `GAZE_COVERAGE_RUN` recursion guard is
untouched — it is an environment contract of the coverage subprocess,
which already runs with `cmd.Dir = moduleDir`.

The external-analyzer path needs no loader changes:
`adapter.Session.rootDir` already flows into `root_path` for every
protocol method, and `ExcludeQualityInputs` relativizes against it.

### D4: Quality config search and `quality.Options.ModuleDir` follow the root

`loadConfig(path, ...)`'s empty-path search (working directory →
`FindModuleRoot` → `.gaze.yaml`) gains a search-dir parameter:
`loadConfig(path, searchDir, ...)`. In-scope commands pass the analysis
root; `runDocscan` and `runAnalyze` (out of flag scope) pass their
existing cwd-derived dir, preserving their behavior verbatim.

`runQualityPerPackage` now sets `qualOpts.ModuleDir = moduleDir`. The
report pipeline already does this (`runner_steps.go`); the CLI path did
not, so SSA-degradation causes and sanitized paths rendered `<path>`
instead of module-relative values. With the flag, correct root-relative
rendering is an acceptance criterion, and the CLI path gains it as a
strict improvement (the value equals the cwd-derived module root when
the flag is omitted).

### D5: Flag surface limited to `report`, `crap`, `quality`

The gaze-reporter agent drives exactly `gaze report --format=markdown`
(all three modes via `--sections`) and `gaze quality --format=json`
(unmapped-assertion pass); `gaze crap` is included because it mirrors
the report's CRAP section — the "`--sections=crap` works against a root
but `gaze crap` doesn't" asymmetry would be indefensible, and CI
pipelines analyzing materialized trees use `gaze crap` as the gate
command.

Excluded, with rationale:

- `gaze analyze` / `gaze docscan` — not driven by gaze-reporter; no
  coverage, CRAP, or quality computation (the issue's enumeration). The
  internal dir-awareness (D3/D4) lands in the packages they share, so a
  follow-up can extend the flag to them cheaply. This mirrors
  quality-classification-counts D12's precedent of scoping analyzer
  flags to crap/quality/report.
- `gaze self-check` — analyzes *Gaze's own* source by definition; a root
  argument would contradict the command's meaning.
- `gaze init` / `gaze schema` — scaffold and metadata output; no
  analysis.

### D6: `--gate-on-change` runs git in the analysis root

`diff.GitDiffer` gains a `Dir string` field (empty = process working
directory, preserving the injected-`Differ` seam and its existing
tests); `runCrap` constructs `&diff.GitDiffer{Dir: p.moduleDir}` **only
when `--analysis-root` was explicitly set** — the differ's `Dir` stays
empty (process working directory) when the flag is omitted, keeping
every flag-omitted run byte-identical to today. Without the redirect, a
root-directed run would diff the *invocation* tree and compare its paths
against score paths relativized against the *analysis* root — silently
wrong gate results. Deliberate scope boundary: this change does not
touch flag-omitted gate behavior. A run invoked from a module
subdirectory today diffs only that subtree (a pre-existing quirk);
preserving it keeps flag-omitted runs byte-identical, and aligning
subdir diff paths with `Score.File`'s module-root relativization is a
separate follow-up, not a rider on this change. The delta spec grounds
the flag-set behavior in AR-FR-002's "Gate-on-change diff runs inside
the root" scenario. A root that is not a git repository fails the gate
with an actionable error naming the root (AR-FR-002) — `GitDiffer`
propagates the git failure rather than treating it as an empty diff.

### D7: gaze-reporter: parse, validate, detect, forward, build from the root

The agent's `--analysis-root <path>` argument is parsed as a flag-style
token extracted before mode parsing, so mode/pattern parsing is
untouched:

1. **Parse** — scan `$ARGUMENTS` for `--analysis-root <path>` (also
   accepts `--analysis-root=<path>`); remove the pair; the remaining
   tokens parse exactly as today (mode, pattern, default `./...`).
2. **Validate** — the path must be an existing directory; otherwise
   report the error and stop without fabricating a report (the agent's
   existing errors-and-degradation rule).
3. **Detect** — `.gaze.yaml` reading and language-marker sniffing run
   against the root (cwd when absent). Detection must not read the
   reviewer's checkout config while analyzing the head tree.
4. **Forward** — every `gaze` invocation the agent drives (report in all
   modes, the quality JSON pass) carries `--analysis-root <path>`,
   forwarded as a discrete exec argument and never through shell
   interpolation (AR-FR-007).
5. **Build** — binary resolution's build-from-source step checks
   `<root>/cmd/gaze/main.go` instead of the working directory's, so a
   review of a Gaze PR analyzes the head tree with the head tree's Gaze
   (dogfood parity with the CI `build-from-source: true` pattern). PATH
   and release-install fallbacks are unchanged.

The rendered report needs no agent-side path rewriting: Gaze already
relativizes against the root (acceptance criterion 3), and the agent
shows output verbatim.

`.opencode/agents/gaze-reporter.md` and `.opencode/commands/gaze.md`
change together with their byte-identical embedded mirrors
(`internal/scaffold/assets/agents/gaze-reporter.md`,
`internal/scaffold/assets/commands/gaze.md`) — File Sync Invariants are
preserved and `TestEmbeddedAssetsMatchSource` stays green. The mirrors
are scaffold assets; the review-command consumption
(unbound-force/unbound-force#1722) will pass the argument through
`/gaze`, which already forwards `$ARGUMENTS` verbatim.

### D8: Tests pin the equivalence, not just the plumbing

- `resolveAnalysisRoot` table tests: omitted → cwd; valid dir →
  canonical absolute path (`EvalSymlinks` resolved); missing →
  pre-flight error naming the path; file → error; symlink to a dir → the
  target's canonical path.
- Hermetic end-to-end per command: build two `t.TempDir()` modules,
  `t.Chdir` to a scratch dir, pass one as the root — assert functions
  from the root module are reported (proves discovery + coverage +
  source all follow the root), config from the root applies, and report
  paths are root-relative. Slow paths that spawn `go test` use the
  `--coverprofile` pre-generated-profile seam or `testing.Short()`
  guards (TC-011).
- Byte-identity equivalence test: a run with `--analysis-root
  <cwd-derived module root>` produces output identical to the same run
  without the flag (acceptance criterion 1 as an executable contract).
- Loader unit tests for
  `Load`/`IsMainPkg`/`LoadTestPackage`/`Options.Dir` in a temp dir while
  cwd points elsewhere; `GitDiffer.Dir` test in `internal/diff`.
- External-path test using the existing fake analyzer: `root_path`
  received equals the root (the fake already echoes init params via
  `--echo-init-params`).
- Scaffold tests: embedded mirrors match the updated `.opencode/`
  sources; `gaze init` re-scaffold content assertions updated where they
  pin agent/command text.

## Risks / Trade-offs

- **Signature churn in `internal/`**: four loader signatures change with
  call sites across five packages. Contained by the fact that every
  caller already has the dir in scope; no wrapper compatibility shims
  are kept (deliberately — a cwd-defaulting overload would preserve the
  footgun).
- **`--gate-on-change` scope** (D6): the differ's `Dir` is redirected
  only when `--analysis-root` is explicitly set; flag-omitted runs keep
  today's behavior byte-for-byte, including the pre-existing
  subdirectory diff quirk. The iteration-4-flagged neighborhood risk
  (changing flag-omitted gate behavior) was eliminated by this scoping
  rather than documented; the subdir alignment is a follow-up, out of
  scope here.
- **Agent source-build preference** (D7): reviewing a Gaze PR now builds
  Gaze from the head tree; if the head does not compile, the agent falls
  back to PATH per its existing resolution ladder. Accepted — it matches
  CI dogfood semantics and fails soft.
- **Scope boundary risk**: users may expect the flag on
  `analyze`/`docscan` too. The internals are shared, so the follow-up is
  small; the boundary is documented in the reference docs rather than
  silently missing.
- **Sibling report-language-dispatch requirement** (D5/AR-FR-006): that
  merged-but-unarchived change's "External module-dir resolution"
  requirement ("MUST resolve its analysis root to the working
  directory") has no flag awareness. This change scopes AR-FR-006 to the
  flag-set case only, so the two requirements do not overlap; verified
  that a MODIFIED delta here would make archive refuse ("target spec
  does not exist" — the sibling has not synced to `openspec/specs/`
  yet). Follow-up needed when the sibling syncs: narrow its requirement
  text with the flag-aware clause.
- **No protocol/schema risk**: no serialization surface is touched; the
  external contract is the pre-existing `root_path`.

## Open Questions

None. The config-root reading (D1) was resolved during the spec review
and recorded in the human-decision record (decision
`c0c67dd4-4064-417a-ae4d-7861c9915d71`): discovered config follows the
analysis root — the per-project semantic; see D1 for the full rationale
and the blast radius of the alternative. The delta spec's AR-FR-004
requirement ("Discovered config and baseline follow the root") encodes
the chosen resolution.

## Constitution Alignment

Reference: proposal.md. Unbound Force org principles — Autonomous
Collaboration PASS (the root is data across an artifact boundary; the
council passes a directory and receives the same well-formed report),
Composability First PASS (optional flag, no new dependencies, protocol
unchanged, review-command integration independently shippable),
Observable Quality PASS (unchanged machine-parseable output with
root-relative paths and pre-flight validation errors), Testability PASS
(pure resolution helper, injectable seams preserved, hermetic temp-dir
tests). Gaze constitution v1.4.0 — Accuracy PASS (worktree heads get
real analysis instead of a skip; equivalence pinned by a byte-identity
test), Minimal Assumptions PASS (one optional flag, enforced at the
entry point, no new config keys), Actionable Output PASS (same report
content; failures name the offending path), Testability PASS (coverage
strategy specified per phase in tasks.md; `-race -count=1` CI parity).
