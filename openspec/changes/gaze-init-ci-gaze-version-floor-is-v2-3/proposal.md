# Variant-Specific `--gaze-version` Floors for `gaze init --ci`

## Why

`gaze init --ci` applies a single `--gaze-version` floor — `const
minWorkflowTag = "v2.3.0"` in `internal/scaffold/scaffold.go` — to every
CI scaffold variant. That floor answers "does this release contain the
reusable workflow file?" and is correct for the Go template. But the Node
and Python variants (selected by `package.json` / `pyproject.toml`
markers) pass reusable-workflow inputs that only exist from `v2.7.0`
(issue #375): `analyzer`, `packages`, `setup`, `node-version`, and
`python-version`.

So `gaze init --ci --gaze-version v2.6.0` in a Node repository is
accepted, scaffolds a caller pinned to
`reusable_gaze_ai_report.yml@v2.6.0`, and GitHub rejects that workflow
at load time — a `with:` block naming inputs the called workflow does
not define. The consumer's AI report never runs, and the failure
surfaces far from the command that caused it. Issue #419 identified this
class before v2.7.0 existed ("validate every pin the generator threads
against the called workflow's full input surface, not just its
file-version floor"); the floor's concrete value was unknowable until
the analyzer-input release was tagged. It is now: `v2.7.0`.

Only explicit older pins are affected. The default pin (the binary's
own version) is always fine — any binary carrying the Node/Python
templates is itself `v2.7.0` or later — which is exactly the pinning
pattern `docs/reference/cli/init.md` suggests. This is one piece of
epic unbound-force/gaze#449 (post-v2.7.0 external-analyzer follow-ups);
#446 (Node scaffold pass-as-is) is already merged, and #448 (report
determinism/gap labels) is a separate run.

## What Changes

- **Variant-specific floors in the scaffold** (`internal/scaffold/scaffold.go`):
  keep `v2.3.0` for the Go variant; add a second floor constant (`v2.7.0`)
  for the Node and Python variants; a selector maps the detected variant
  to its floor. `resolveGazeVersion` becomes variant-aware — a pure
  function of `(opts, variant)` — and its error names the variant's floor.
- **Variant detection feeds floor validation**: `Run` currently resolves
  the CI pin before the variant is detected in `completeCIContext`. The
  design hoists a silent (stat-only, no output) variant detection ahead
  of version validation so the floor is variant-specific while preserving
  the fail-before-any-filesystem-write property (existing design D6 check
  ordering in `scaffold.go`).
- **No-marker directories keep today's behavior**: variant detection
  reports Go for a directory with none of the three markers, so version
  validation still uses the Go floor (the lowest) and the CI-skip path is
  reached only with a version that passes it — the current
  fail-closed-on-version-error behavior for marker-less directories is
  unchanged.
- **Comment rewording**: the `minWorkflowTag` comment claiming the floor
  "never moves" holds per variant, not across variants; it is reworded to
  state the per-variant invariant.
- **Release gate parses every floor declaration**: `.github/scripts/validate-workflow-floor.sh`
  and `.github/scripts/test-validate-workflow-floor.sh` currently parse
  exactly one `const minWorkflowTag` declaration and fail on more than
  one. Both are updated to parse and validate every floor declaration —
  the release guard is never loosened to "at most one floor". Each floor
  gets the existing checks (canonical form, tag ≥ floor, floor tag
  exists), and the analyzer floor's tag check additionally proves the
  workflow at that tag defines the analyzer inputs the Node/Python
  templates pass.
- **Tests**: the version-resolution matrix (`TestResolveGazeVersion`),
  the fail-closed Run tests, the anti-drift floor pin, and the
  release-gate script test matrix all gain variant dimensions.
- **Docs and help text**: `docs/reference/cli/init.md` (`--gaze-version`
  flag row, version-pinning paragraph, error example),
  `docs/guides/ci-integration.md` (per-variant minimums), the
  `--gaze-version` flag help text in `cmd/gaze/main.go`, and `AGENTS.md`
  CI/CD item 3 (release floor-gate description) are updated.
- **Website documentation gate**: this changes user-facing CLI behavior
  (previously accepted invocations now fail closed with guidance); a
  `unbound-force/website` issue is filed before the implementing PR
  merges.

Out of scope, per the epic's run boundaries: #446 (already merged), #448
(report determinism/gap labels), the Node/Python/Go template contents
and golden files (unaffected by a validation fix — only validation
logic, its tests, the release-gate script, and docs change), the
Go-native quality path (`internal/quality/quality.go` — different code
path), and the epic #449 body (automation tracks progress there; it is not
edited).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ci-scaffolding`: version-pin validation and fail-closed behavior
  become variant-aware — the floor is `v2.3.0` for Go and `v2.7.0` for
  Node/Python, with the error naming the variant's floor.
- `release-workflow-floor-validation`: floor extraction, per-floor tag
  consistency, and the CI drift guard cover every floor declaration in
  `internal/scaffold/scaffold.go`, not exactly one.

### Removed Capabilities

None.

## Impact

- `internal/scaffold/scaffold.go` — floor constants, variant-aware
  `resolveGazeVersion`, hoisted variant detection in `Run`, comment
  rewording. No template or golden-file changes.
- `internal/scaffold/ci_test.go` — variant dimension in the
  version-resolution matrix, per-variant guidance assertions, anti-drift
  floor pins, new Node/Python below-analyzer-floor and at-floor Run
  tests.
- `.github/scripts/validate-workflow-floor.sh` — multi-floor extraction
  and per-floor validation.
- `.github/scripts/test-validate-workflow-floor.sh` — repository
  invariants assert every expected floor constant; synthetic matrix
  gains multi-floor cases.
- `cmd/gaze/main.go` — `--gaze-version` help text only (validation
  semantics live in the scaffold package).
- `docs/reference/cli/init.md`, `docs/guides/ci-integration.md`,
  `AGENTS.md` (CI/CD item 3) — per-variant floor semantics.
- `unbound-force/website` — documentation issue (Website Documentation
  Gate): unbound-force/website#496.
- Observable behavior change: `gaze init --ci --gaze-version <v2.3.0 …
  v2.6.x>` in a Node or Python repository now fails closed with the
  variant's floor named, instead of scaffolding a workflow GitHub
  rejects at load time. No currently-working invocation stops working —
  those pins never produced a runnable workflow. Go-repository behavior
  is byte-identical for every input.

## Constitution Alignment

Assessed against the Gaze constitution
(`.specify/memory/constitution.md`, v1.4.0).

### I. Accuracy

**Assessment**: PASS

The current validation is inaccurate for Node/Python repositories: it
accepts pins that cannot work and attributes to them a property
("contains the reusable workflow") that is necessary but not sufficient.
This change makes the accepted-pin set match reality per variant, and
the rejection error names the true constraint (the analyzer inputs the
variant's template passes, and the release that first defines them).
Regression coverage pins both the accepted and rejected sides per
variant, per the accuracy mandate.

### II. Minimal Assumptions

**Assessment**: PASS

Variant detection reuses the project markers (`go.mod`, `package.json`,
`pyproject.toml`) the CI scaffolding already requires; no new user
burden, annotation, or configuration is introduced. The unavoidable
assumption — which release first defines the analyzer inputs — becomes
explicit in the floor constants and enforced at the analysis entry point
(`resolveGazeVersion`), never silently ignored. Go-repository behavior
is unchanged, satisfying the "new support must not alter
already-supported environments" clause.

### III. Actionable Output

**Assessment**: PASS

The rejection error carries the variant's concrete floor, why the floor
is what it is, and the two remedies (install a release tag at or above
the floor, or pass `--gaze-version` with one) — the same
actionable-guidance shape the single-floor error has today, now
variant-true. Docs state the per-variant minimums where the pinning
guidance lives.

### IV. Testability

**Assessment**: PASS

`resolveGazeVersion` stays a pure function — now of `(opts, variant)` —
so the version-resolution matrix remains a table-driven unit test with a
variant dimension. The hoisted variant detection is stat-only and
covered through `Run` tests against `t.TempDir()` markers. The
release-gate script keeps its synthetic-repo matrix, extended with
multi-floor cases; every floor declaration stays machine-parseable from
a single source of truth. No external services are required by any test.
