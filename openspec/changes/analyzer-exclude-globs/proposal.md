## Why

Nothing keeps a directory out of CRAP, GazeCRAP or quality scoring except
narrowing the `packages` argument. The only `exclude` config today is
docscan's (`classification.doc_scan.exclude`).

That breaks down for projects whose code isn't under one prefix. The
jflowers/opencode-* plugins put their entry at a root `index.ts` and also
carry uf's scaffolded `.opencode/` tree. On jflowers/opencode-supervisor
with gaze 2.7.0 and reading-stone 0.2.2, `./...` reports 1120 functions,
CRAPload 350 and GazeCRAPload 470; `./src/... ./index.ts` reports 306,
21 and 140. About 800 of the `./...` functions are untested `.opencode/`
scaffold code. Explicit patterns work, but every repo has to work out its
own list, and the scaffold can't set a default.

Reported in [#468](https://github.com/unbound-force/gaze/issues/468).

## What Changes

- A top-level `exclude` list of globs in `.gaze.yaml`, relative to the
  project root (e.g. `.opencode/**`), validated when the config loads.
- Gaze applies the list itself after every provider returns, on both the
  Go-native and external-analyzer paths, for `gaze crap`, `gaze quality`
  and `gaze report`: excluded functions drop out of CRAP and GazeCRAP
  scores and their summaries, and excluded tests drop out of quality.
- The list is forwarded to external analyzers in the `initialize`
  handshake (protocol 1.3.0, new optional `exclude` param), so
  reading-stone and snake-eyes can skip the work too. Analyzers that
  predate 1.3.0 ignore the field; gaze's own filtering still applies.
- docscan's glob matcher moves to a shared `internal/pathglob` package
  (same semantics, plus `**` anywhere in a pattern) used by both.

## Capabilities

### New Capabilities
- `analyzer-wide exclude`: `.gaze.yaml` `exclude` removes matching
  files from CRAP, GazeCRAP and quality scoring for every analyzer.
- `protocol exclude forwarding`: `initialize` carries `exclude` to
  external analyzers (protocol 1.3.0).

### Modified Capabilities
- `config.Load`: parses and validates `exclude`.
- `crap.Analyze`: drops scores whose file matches `Options.Exclude`
  before building the summary.
- `quality` (native and external): skips excluded packages and tests.
- `docscan.Filter`: uses `internal/pathglob` (behavior preserved).

### Removed Capabilities
- None.

## Impact

- `internal/pathglob/` (new), `internal/config/`, `internal/crap/analyze.go`,
  `internal/loader/`, `internal/adapter/session.go`, `internal/protocol/types.go`,
  `internal/docscan/filter.go`, `internal/aireport/runner_steps.go`,
  `cmd/gaze/main.go`.
- `docs/protocol.md`, `docs/reference/configuration.md`, `README.md`.
- Wire protocol: additive, optional field. No break for existing analyzers.
- Default behavior unchanged: the default `exclude` list is empty.

## Constitution Alignment

Assessed against the Gaze project constitution.

### I. Accuracy

**Assessment**: PASS

Scaffold and vendored code that the project does not own currently
inflates CRAPload and GazeCRAPload. Excluding it makes the metrics
describe the code under review. Excluded functions are removed before
summaries are computed, so counts and averages stay consistent.

### II. Minimal Assumptions

**Assessment**: PASS

Nothing is excluded unless the project says so; the default list is
empty and gaze does not guess tool-specific directories.

### III. Actionable Output

**Assessment**: PASS

Reports focus on code the team owns. Invalid patterns fail config
loading with a message naming the pattern.

### IV. Testability

**Assessment**: PASS

The matcher is a pure function; config validation, score filtering,
package filtering and quality-input filtering are each unit-tested,
and the protocol field is covered by the fake analyzer round-trip.
