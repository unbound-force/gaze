# Delta Spec: Analyzer-wide exclude globs

## ADDED Requirements

### Requirement: `exclude` in `.gaze.yaml`

`.gaze.yaml` MUST accept a top-level `exclude` list of glob patterns,
relative to the project root. The default MUST be empty. `config.Load`
MUST reject an empty pattern, an absolute pattern, or a pattern with
invalid glob syntax, with an error naming the pattern.

#### Scenario: Valid list loads
- **GIVEN** a `.gaze.yaml` with `exclude: [".opencode/**", "gen/*.go"]`
- **WHEN** `config.Load` reads it
- **THEN** `cfg.Exclude` MUST equal that list and no error is returned

#### Scenario: Invalid pattern rejected
- **GIVEN** a `.gaze.yaml` with `exclude: ["src/[bad"]`
- **WHEN** `config.Load` reads it
- **THEN** it MUST return an error containing `exclude` and `src/[bad`

### Requirement: Glob semantics

`pathglob.Match` MUST treat `**` as zero or more path segments anywhere
in a pattern, match other segments with `path.Match`, and match a
pattern without `/` against the base name as well as the full path.

#### Scenario: Directory prefix
- **GIVEN** pattern `.opencode/**`
- **THEN** `.opencode`, `.opencode/lib/a.ts` MUST match and
  `src/.opencode.ts` MUST NOT

#### Scenario: Leading double star
- **GIVEN** pattern `**/generated/**`
- **THEN** `generated/a.go` and `pkg/x/generated/b.go` MUST match

### Requirement: CRAP and GazeCRAP exclusion

`crap.Analyze` MUST drop every score whose module-relative file matches
`Options.Exclude` before computing the summary, on the Go-native and
external-analyzer paths of `gaze crap` and `gaze report`.

#### Scenario: Excluded function leaves the report
- **GIVEN** functions in `src/a.ts` and `.opencode/b.ts` and
  `exclude: [".opencode/**"]`
- **WHEN** CRAP is computed
- **THEN** the report MUST list only `src/a.ts`, and `TotalFunctions`,
  `CRAPload` and `GazeCRAPload` MUST count only it

### Requirement: Quality exclusion

Native `gaze quality` and the native report quality step MUST skip a
package when all of its Go files match `exclude`. The external-analyzer
quality path MUST drop test mappings whose test file matches and
analysis results whose target location matches before building reports.

#### Scenario: Excluded test leaves quality
- **GIVEN** test mappings from `src/a.test.ts` and `.opencode/b.test.ts`
  and `exclude: [".opencode/**"]`
- **WHEN** external quality is built
- **THEN** only the test in `src/a.test.ts` MUST be reported

### Requirement: Protocol forwarding

`InitializeParams` MUST carry the `exclude` list as the optional
`exclude` field, omitted when empty. `ProtocolVersion` MUST be `1.3.0`.
Analyzers SHOULD leave matching files out of every later method.

#### Scenario: Forwarded at initialize
- **GIVEN** `exclude: [".opencode/**"]`
- **WHEN** gaze starts an external analyzer session
- **THEN** the `initialize` request params MUST contain
  `"exclude": [".opencode/**"]`

#### Scenario: Omitted when empty
- **GIVEN** no `exclude` in `.gaze.yaml`
- **WHEN** gaze sends `initialize`
- **THEN** the params MUST NOT contain an `exclude` key
