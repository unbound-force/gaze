## Context

`gaze crap`, `gaze quality` and `gaze report` score every function the
`packages` patterns reach. On the external-analyzer path the analyzer
decides what those patterns cover; reading-stone already prunes
`node_modules`, `dist`, `build`, `coverage` and `.git`, but has no way to
learn about project-chosen paths. The issue asks for one list in
`.gaze.yaml` that both the Go-native path and every external analyzer
honor, and leaves the wire shape to the maintainers.

## Goals / Non-Goals

### Goals
- One `exclude` list in `.gaze.yaml` that removes matching files from
  CRAP, GazeCRAP and quality scoring on every path.
- Correct results with analyzers that do not understand the new field.
- Let analyzers that do understand it skip the work.

### Non-Goals
- docscan: it keeps its own `classification.doc_scan.exclude`, which
  covers documents, not code.
- `gaze analyze`, `gaze classify` and `gaze self-check` are unchanged.
- No CLI flag; the list is project configuration.

## Decisions

### D1: Top-level `exclude` key

`GazeConfig.Exclude []string` (`yaml:"exclude"`), default empty.
`config.Load` rejects empty patterns, absolute patterns and patterns
with bad glob syntax, naming the offending entry. A rejected file falls
back to defaults through `LoadFromDir`, as every other invalid key does.

### D2: Shared matcher in `internal/pathglob`

docscan's `matchGlob` moves to `pathglob.Match(pattern, rel)` and is
generalized to segment matching: `**` matches zero or more path segments
anywhere in a pattern, other segments use `path.Match`, and a pattern
without `/` also matches the base name. Every pattern docscan accepts
today matches the same paths. `pathglob.Rel(root, p)` normalizes a
provider path: absolute paths are made relative to the root, separators
become `/`, a leading `./` is dropped and a `:line[:col]` location
suffix is stripped.

### D3: Gaze filters results itself

Filtering in gaze is authoritative, so the list holds whatever the
analyzer does:

- CRAP: `crap.Options.Exclude`. `crap.Analyze` drops scores whose
  module-relative file matches, before `buildSummary`, so CRAPload,
  GazeCRAPload, quadrants and fix strategies all exclude them. The
  Go-native callers load the list from `.gaze.yaml`; the external path
  takes it from `adapter.Providers.Exclude`.
- Native quality: `loader.ExcludePackages` drops a package when every
  one of its Go files matches. An empty list loads nothing.
- External quality: `Session.ExcludeQualityInputs` drops test mappings
  whose test file matches and analysis results whose target location
  matches, before `BuildQualityFromMappings`.

### D4: Wire shape: `exclude` in `initialize`, protocol 1.3.0

`InitializeParams` gains `exclude []string` (`omitempty`). The list is
project configuration, the same for every call in a session, and
`initialize` already carries project-level settings (`root_path`,
`config`). Analyzers SHOULD leave matching files out of every later
method, `discover` included.

Considered: an `exclude` param beside `patterns` on each of the seven
methods that take patterns. Rejected: it repeats one value seven times
per session and widens the surface analyzers must implement, with no
per-call variation to justify it.

The field is optional and additive, so it is a minor version bump.
Analyzers that ignore unknown fields keep working, and D3 still filters
their results.

## Risks / Trade-offs

- An analyzer older than 1.3.0 still spends time analyzing excluded
  files; only the scoring is corrected.
- Native quality excludes whole packages only. A package with some
  excluded and some kept files is still assessed; CRAP filtering is
  per function, so its excluded functions still leave the CRAP report.
- Native GazeCRAP still runs the quality pipeline over excluded
  packages when building contract coverage; their scores are dropped
  afterward.
