# Verification — external-analyzer-quality-gap-order-is-n

Task-by-task verification evidence for the change. This file feeds the PR
description.

## Task 6.4 — CRAP thresholds

**Verdict: PASS.** Every new/modified function in the scoped packages is
within the CRAP threshold of 30 (max observed: 23.0). The scoped CRAPload
(count of functions at or above gaze's default flagging threshold of 15) is
**14, identical to the merge-base value of 14** — this change adds no
CRAPload entry. No gate was adjusted.

### Commands run

All against the uncommitted working tree on branch
`opsx/external-analyzer-quality-gap-order-is-n` (merge-base `7f39ed8`).
Gaze was built from the current tree per the dogfood standard (the
mise-installed gaze may differ from this branch):

```bash
mkdir -p /tmp/opencode/gaze-6.4 && go build -o /tmp/opencode/gaze-6.4/gaze ./cmd/gaze

# Scoped CRAP analysis (spawns go test -coverprofile on the three packages;
# session-level tests carry GAZE_COVERAGE_RUN recursion guards and skip inside it)
/tmp/opencode/gaze-6.4/gaze crap -- ./internal/adapter/ ./internal/aireport/ ./internal/quality/
/tmp/opencode/gaze-6.4/gaze crap --format=json -- ./internal/adapter/ ./internal/aireport/ ./internal/quality/

# Merge-base baseline for the stay-within comparison (read-only detached
# worktree in /tmp; working tree untouched, nothing committed/stashed/reset)
git worktree add --detach /tmp/opencode/gaze-6.4/pre 7f39ed8
#   (then the same gaze crap --format=json command inside that worktree,
#    using the same gaze binary as the control)
git worktree remove /tmp/opencode/gaze-6.4/pre && git worktree prune
```

### Scoped gaze crap summary (working tree)

| Metric | Value |
|---|---|
| Functions analyzed | 356 |
| CRAP threshold (gaze default flagging threshold) | 15 |
| **CRAPload** | **14** |
| GazeCRAP threshold / GazeCRAPload | 15 / 4 |
| Avg complexity / coverage / CRAP | 4.6 / 88.8% / 5.8 |

CRAPload by package (working tree, and identical at merge-base `7f39ed8`
where the total was also 14 over 354 functions):

| Package | CRAPload (≥15) | Functions |
|---|---|---|
| internal/adapter | 1 | `BuildQualityFromMappings` (23.0 — modified by this change; already 17/Q4_Dangerous pre-change) |
| internal/aireport | 1 | `resolveQualityDeps` (15.0 — pre-existing, untouched) |
| internal/adapter/docsignal | 7 | all pre-existing, untouched |
| internal/quality | 5 | all pre-existing, untouched (`quality.go`/`coverage.go` unmodified per epic constraint) |

### Threshold reconciliation

The task gate is the project CRAPload definition, CRAP 30. Gaze's own
summary prints a default flagging threshold of 15 (what CRAPload counts
against); both are reported above so neither reading is hidden. The pass
gate for this task is 30.

### Per-function CRAP scores (new/modified functions)

Function inventory from `git diff HEAD` over the changed production files.
`internal/taxonomy/types.go` (struct field) and `internal/report/schema.go`
(schema const string) carry no function-level changes; both sit outside the
scoped packages. `internal/protocol/testdata/fake_analyzer/main.go`
(+`multiTargetAnalyzeResponse`, +`multiTargetTestMappingResponse`, modified
`handleRequest`) is a test fixture under `testdata/`, excluded from package
patterns and outside the scoped production packages.

| Function | File | CRAP (pre → post) | Complexity (pre → post) | Coverage (post) | Quadrant |
|---|---|---|---|---|---|
| `BuildQualityFromMappings` | internal/adapter/quality.go | 17 → **23.0** | 17 → 23 | 98.5% | Q4_Dangerous (pre and post) |
| `buildQualitySummary` | internal/adapter/quality.go | 8 → 10 | 8 → 10 | 100% | — |
| `compactQualityField` | internal/aireport/compact.go | 6 → 8.0 | 6 → 8 | 95.5% | — |
| `projectContractCoverage` | internal/aireport/compact.go | 1 → 1 | 1 → 1 | 100% | — |
| `writeGapRows` | internal/aireport/render_markdown.go | 3 → 3 | 3 → 3 | 100% | — |
| `gapOwnerName` (new) | internal/aireport/render_markdown.go | — → 3 | — → 3 | 100% | — |
| `buildQualityHTMLData` | internal/quality/html.go | 7 → 7 | 7 → 7 | 100% | — |
| `buildQualityHTMLEffects` | internal/quality/html.go | 3 → 5 | 3 → 5 | 100% | — |
| `writeGapsSection` | internal/quality/report.go | 5 → 6 | 5 → 6 | 100% | — |
| `gapOwner` (new) | internal/quality/report.go | — → 3 | — → 3 | 100% | — |

"Pre" is the merge-base commit `7f39ed8` measured in the detached worktree
with the same gaze binary; "post" is the working tree.

### Pass conclusion

- **Gate (CRAP 30): PASS.** Max score among new/modified functions is
  `BuildQualityFromMappings` at 23.0 — below 30. All renderer helpers and
  both new gap-owner helpers are ≤ 10.
- **CRAPload parity: PASS.** Scoped CRAPload is 14 before and after; the
  only CRAPload function this change touches (`BuildQualityFromMappings`,
  17 → 23.0) was already at/above the 15 flagging threshold and Q4_Dangerous
  at the merge-base, so no function newly crosses it and no package's count
  changes. This also pre-establishes the task-6.5 CRAPload
  non-regression clause against the merge-base summary.
- Honest watch item (not a gate violation): the deterministic
  union/sort/attribution logic added to `BuildQualityFromMappings` raises
  its complexity 17 → 23 and dips coverage 100% → 98.5% (a defensive
  `ownerByEffectID` miss branch is exercised only by the malformed-payload
  resilience tests). CRAP stays at 23.0 because coverage remains high, and
  gaze's remediation label is the pre-existing `decompose`. If a future
  change grows this function further, decomposition is the indicated
  strategy — but this change stays within every threshold, and nothing was
  refactored or weakened here to make it pass.

## Task 6.5 — Coverage ratchet (Constitution Principle IV)

**Verdict: PASS.** Every new/changed function measures **100.0%** line
coverage under the CI-reproducible `-short` command, the
statement-weighted aggregate over the changed functions is **100.0%**
(163/163 statements), and the scoped CRAPload is **14 on the working
tree versus 14 at merge-base `7f39ed8` — identical function sets, no
regression**. No gate was adjusted and no production code was modified;
two test functions were strengthened in (see below).

### Commands run

All against the uncommitted working tree on branch
`opsx/external-analyzer-quality-gap-order-is-n` (merge-base `7f39ed8`):

```bash
mkdir -p /tmp/opencode/gaze-6.5

# CI-reproducible coverage (matches the CI unit+integration suite shape;
# session-level subprocess tests skip under -short and under
# GAZE_COVERAGE_RUN by design)
go test -race -count=1 -short -coverprofile=/tmp/opencode/gaze-6.5/coverage.out \
  ./internal/adapter/ ./internal/quality/ ./internal/aireport/
go tool cover -func=/tmp/opencode/gaze-6.5/coverage.out

# Aggregate over the changed functions: the profile filtered to the ten
# functions' blocks (110 blocks) and re-run through go tool cover -func,
# cross-checked by direct statement summation (163 found / 163 hit)

# CRAPload non-regression (same from-source gaze binary on both sides)
go build -o /tmp/opencode/gaze-6.5/gaze ./cmd/gaze
/tmp/opencode/gaze-6.5/gaze crap -- ./internal/adapter/ ./internal/aireport/ ./internal/quality/
/tmp/opencode/gaze-6.5/gaze crap --format=json -- ./internal/adapter/ ./internal/aireport/ ./internal/quality/
git worktree add --detach /tmp/opencode/gaze-6.5/pre 7f39ed8
#   (the same two gaze crap commands inside that worktree, read-only,
#    nothing committed/stashed/reset in the main tree)
git worktree remove /tmp/opencode/gaze-6.5/pre && git worktree prune
```

Test run result: all three packages `ok` under `-race -count=1 -short`
(adapter 92.1%, quality 88.6%, aireport 91.3% package-level statement
coverage — package totals, not the ratchet subject).

### Function inventory

Re-verified against `git diff HEAD` over the five changed files; the
`writeDetectionConfidence` hunk header in report.go is context only
(its body is unchanged). `internal/taxonomy/types.go` (struct field)
and `internal/report/schema.go` (schema const) carry no function-level
changes; the fake_analyzer fixture is test data outside the scoped
packages. Ten functions total:

| Function | File |
|---|---|
| `BuildQualityFromMappings` | internal/adapter/quality.go |
| `buildQualitySummary` | internal/adapter/quality.go |
| `compactQualityField` | internal/aireport/compact.go |
| `projectContractCoverage` | internal/aireport/compact.go |
| `writeGapRows` | internal/aireport/render_markdown.go |
| `gapOwnerName` (new) | internal/aireport/render_markdown.go |
| `buildQualityHTMLData` | internal/quality/html.go |
| `buildQualityHTMLEffects` | internal/quality/html.go |
| `writeGapsSection` | internal/quality/report.go |
| `gapOwner` (new) | internal/quality/report.go |

### go tool cover -func rows (new/changed functions, verbatim)

```
github.com/unbound-force/gaze/v2/internal/adapter/quality.go:37:		BuildQualityFromMappings		100.0%
github.com/unbound-force/gaze/v2/internal/adapter/quality.go:280:		buildQualitySummary			100.0%
github.com/unbound-force/gaze/v2/internal/aireport/compact.go:260:		compactQualityField			100.0%
github.com/unbound-force/gaze/v2/internal/aireport/compact.go:354:		projectContractCoverage		100.0%
github.com/unbound-force/gaze/v2/internal/aireport/render_markdown.go:520:	writeGapRows				100.0%
github.com/unbound-force/gaze/v2/internal/aireport/render_markdown.go:541:	gapOwnerName				100.0%
github.com/unbound-force/gaze/v2/internal/quality/html.go:107:			buildQualityHTMLData		100.0%
github.com/unbound-force/gaze/v2/internal/quality/html.go:149:			buildQualityHTMLEffects		100.0%
github.com/unbound-force/gaze/v2/internal/quality/report.go:132:		writeGapsSection			100.0%
github.com/unbound-force/gaze/v2/internal/quality/report.go:156:		gapOwner				100.0%
```

### Per-function and aggregate percentages

All ten functions: **100.0%**. Aggregate (statement-weighted over the
ten functions' 110 profile blocks): **100.0%** — 163 of 163 statements
covered, confirmed two ways (`go tool cover -func`'s total row on the
filtered profile, and direct statement summation of the profile).

- **Ratchet (≥90% per changed function): PASS.** Meets the bar with
  margin at 100%.
- Test additions made to get here (tests only, no production changes):
  the first measurement already met the ratchet (minimum 95.5%
  `compactQualityField`, 98.5% `BuildQualityFromMappings`), but exactly
  two statements were uncovered in every mode — both deterministic-sort
  tie-break arms added by this change and never exercised by any
  existing test: the target sort's same-package function-name tie
  (`internal/adapter/quality.go:105`) and the compact report sort's
  final test-location tie (`internal/aireport/compact.go:282`, the
  equal-percentage same-named-tests shape this change's determinism
  guarantee claims to order). Two focused table-driven tests were added
  in the files the task sanctions for strengthening, closing those gaps:
  - `TestBuildQualityFromMappings_SamePackageTargetsUnionOrder`
    (`internal/adapter/quality_determinism_test.go`) — one test whose
    mappings reference two same-package targets listed in reverse sort
    order, with effect IDs and locations chosen so results-slice,
    ID-lexicographic, and location-lexicographic order all disagree
    with the pinned union order; asserts the gap sequence, per-gap
    owners, and byte-identity across 25 iterations of randomized map
    iteration.
  - `TestCompactForAI_QualitySameNameEqualCoverageLocationTieBreak`
    (`internal/aireport/compact_test.go`) — two equal-coverage
    same-named reports in reversed input order with mismatched gap-ID
    lex order; asserts the compact payload orders them by test location
    and each report's gap content follows its own report.
  Both pass under `-race -count=1`; `gofmt` clean. After the additions
  the same CI-reproducible command was re-run end to end (results
  above). No production file was touched for coverage.

### CRAPload non-regression vs merge-base

Re-measured after the test additions with the same from-source gaze
binary on both sides (not restated from 6.4):

| Side | Functions | CRAPload (≥15) | Set identity |
|---|---|---|---|
| Working tree (this change, strengthened tests) | 356 | **14** | — |
| Merge-base `7f39ed8` (detached worktree) | 354 | **14** | identical to working tree |

The CRAPload sets are identical between the two sides — no function
enters or leaves the set. The only changed function in it,
`BuildQualityFromMappings`, was already at/above the 15 flagging
threshold at the merge-base (17 → 23; Q4_Dangerous pre and post per task
6.4; its CRAP is complexity-driven — coverage is 100% on both sides in
gaze's own coverage run). The function-count delta (356 vs 354) is the
two new helpers `gapOwner` and `gapOwnerName` (CRAP 1.0 each). Per-package
attribution is unchanged from 6.4's table: internal/adapter 1,
internal/aireport 1, internal/adapter/docsignal 7, internal/quality 5.

- **CRAPload non-regression: PASS.** 14 = 14 with identical sets;
  regression (> merge-base) would have been task failure.
- Full working-tree CRAPload list (all 14 at/above threshold, both
  sides): `docsignal` fanOut 42.0, mergeWithSidecar 56.0,
  parseAnnotations 72.0, resolveConflicts 30.0, LoadSidecar 30.0,
  buildSidecarSignals 90.0, parseSidecar 20.0;
  `adapter/quality.go` BuildQualityFromMappings 23.0;
  `aireport/runner_steps.go` resolveQualityDeps 15.0;
  `quality` hintForEffect 20.0, findHelperCallInFuncDepth 19.8,
  matchInlineCall 17.5, resolveSSAValueToObj 29.4, Assess 25.9.
