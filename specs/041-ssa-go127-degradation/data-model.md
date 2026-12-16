# Data Model: SSA Go 1.27 Degradation Fix

**Feature**: `041-ssa-go127-degradation`
**Package**: new types in `internal/taxonomy` (shared) and
`internal/crap`; re-exported where the report pipeline needs
them.

Go snippets below are sketches that fix names, fields, and
JSON tags. Final GoDoc is written during implementation.

---

## 1. SSADegradedPackage — per-package cause

```go
// SSADegradedPackage pairs a degraded package with the
// underlying cause that triggered degradation.
type SSADegradedPackage struct {
    // Package is the import path of the degraded package
    // (e.g., "github.com/unbound-force/gaze/v2/internal/crap").
    Package string `json:"package"`

    // Cause is the one-line, sanitized summary of the
    // underlying error (R5): first line, trimmed, paths
    // relativized, capped at 200 chars.
    Cause string `json:"cause"`
}
```

**Source of truth**: `internal/taxonomy/types.go` (shared
between `crap` and `quality`/`aireport`), or
`internal/crap/crap.go` with a type alias in taxonomy —
whichever avoids an import cycle with the existing
`Summary` locations. The taxonomy location is preferred
because `PackageSummary` already carries
`SSADegradedPackages` there.

**Validation rules**:

- `Package` is non-empty; it is the same string already
  stored in `SSADegradedPackages`.
- `Cause` is non-empty when the degraded entry is produced;
  at least `"unknown"` if no error is available (should not
  happen — every degraded path has an error in scope).
- `Cause` is already sanitized at construction; no further
  trimming at render time.

---

## 2. Updated containers — additive fields

### 2.1 crap.Summary

```go
type Summary struct {
    TotalFunctions      int                 `json:"total_functions"`
    AvgComplexity       float64             `json:"avg_complexity"`
    AvgLineCoverage     float64             `json:"avg_line_coverage"`
    AvgCRAP             float64             `json:"avg_crap"`
    CRAPload            int                 `json:"crapload"`
    CRAPThreshold       float64             `json:"crap_threshold"`
    GazeCRAPload        *int                `json:"gaze_crapload,omitempty"`
    GazeCRAPThreshold   *float64            `json:"gaze_crap_threshold,omitempty"`
    AvgGazeCRAP         *float64            `json:"avg_gaze_crap,omitempty"`
    AvgContractCoverage *float64            `json:"avg_contract_coverage,omitempty"`
    QuadrantCounts      map[Quadrant]int    `json:"quadrant_counts,omitempty"`
    FixStrategyCounts   map[FixStrategy]int `json:"fix_strategy_counts,omitempty"`
    WorstCRAP           []Score             `json:"worst_crap"`
    WorstGazeCRAP       []Score             `json:"worst_gaze_crap,omitempty"`
    RecommendedActions  []RecommendedAction `json:"recommended_actions,omitempty"`

    // Existing — retained for backward compatibility.
    SSADegradedPackages []string `json:"ssa_degraded_packages,omitempty"`

    // NEW — per-package causes (FR-007). Populated alongside
    // SSADegradedPackages; same cardinality, same order.
    SSADegradedDetails []SSADegradedPackage `json:"ssa_degraded_details,omitempty"`

    // NEW — all-degraded flag (FR-009). Non-nil only when every
    // analyzable package degraded. Omitted otherwise.
    SSAAllDegraded *bool `json:"ssa_all_degraded,omitempty"`

    CognitiveComplexityTotal    *int `json:"cognitive_complexity_total,omitempty"`
    CognitiveComplexityExceeded *int `json:"cognitive_complexity_exceeded,omitempty"`
}
```

### 2.2 taxonomy.PackageSummary

```go
type PackageSummary struct {
    TotalTests                     int                   `json:"total_tests"`
    TotalContractual               int                   `json:"total_contractual"`
    TotalOverSpecifications        int                   `json:"total_over_specifications"`
    WorstCoverageTests             []QualityReport       `json:"worst_coverage_tests"`
    AssertionDetectionConfidence   int                   `json:"assertion_detection_confidence"`
    SSADegraded                    bool                  `json:"ssa_degraded"`
    SSADegradedPackages            []string              `json:"ssa_degraded_packages,omitempty"`
    SSADegradedDetails             []SSADegradedPackage  `json:"ssa_degraded_details,omitempty"` // NEW
    SSAAllDegraded                 bool                  `json:"ssa_all_degraded,omitempty"`     // NEW
    SkippedTests                   int                   `json:"skipped_tests"`
    SkippedTestNames               []string              `json:"skipped_test_names,omitempty"`
    ClassificationCounts           *ClassificationCounts `json:"classification_counts,omitempty"`
}
```

### 2.3 aireport report pipeline

```go
// internal/aireport/payload.go — ReportSummary or equivalent
// summary struct that backs the markdown/JSON header.

// Same additive fields as crap.Summary:
//   SSADegradedDetails []SSADegradedPackage
//   SSAAllDegraded     bool / *bool (matching container)

// internal/aireport/compact.go — compact payload
// mirrors the same fields so the AI prompt sees them.

// internal/aireport/runner_steps.go — step results
// crapStepResult, qualityStepResult carry degraded details
// through the pipeline.
```

### 2.4 crap.Options

```go
type Options struct {
    CoverProfile                   string
    CRAPThreshold                  float64
    GazeCRAPThreshold              float64
    IgnoreGenerated                bool
    Stderr                         io.Writer
    ComplexityProvider             ComplexityProvider
    LineCoverageProvider           LineCoverageProvider
    ContractCoverageProvider       ContractCoverageProvider
    CognitiveComplexityProvider    CognitiveComplexityProvider
    CognitiveComplexityThreshold   int
    SSADegradedPackages            []string             // existing
    SSADegradedDetails             []SSADegradedPackage // NEW — alternative to passing details via Options.SSADegradedPackages
    SSAAllDegraded                 *bool                // NEW
    Exclude                        []string
}
```

The `Options` path is the seam for `crap.Analyze` to
receive degraded state computed upstream by
`BuildContractCoverageFunc` / `runQualityForPackage`.

---

## 3. Relationships

```
quality.Assess  ──degraded──►  PackageSummary{SSADegraded, SSADegradedDetails}
                                   │
                                   ▼
analyzePackageCoverage  ──collect──►  degradedPkgs, degradedDetails
                                   │
                                   ▼
buildContractCoverageFuncImpl  ──►  crap.Options{SSADegradedPackages, SSADegradedDetails}
                                   │
                                   ▼
crap.Analyze  ──►  Summary{SSADegradedPackages, SSADegradedDetails, SSAAllDegraded}
                                   │
                                   ▼
aireport runner  ──►  ReportPayload{Summary{...}}  ──►  renderers + JSON
```

For the report pipeline, the same chain goes through
`runQualityStep` → `runCRAPStep` → `buildReportPayload`.

---

## 4. Derived field: SSAAllDegraded

Not stored as independent ground truth — computed from the
degraded set and the attempted-package count:

```
ssaAllDegraded = len(SSADegradedPackages) > 0
              && len(SSADegradedPackages) == totalPackagesAttempted
```

`totalPackagesAttempted` is `len(pkgPaths)` in the
`buildContractCoverageFunc` path and
`len(summary.SSADegradedPackages) + len(healthySummaries)`
in the pipeline path. The pointer form (`*bool` in
`crap.Summary`) keeps it absent from JSON when false.

---

## 5. State transitions for degraded packages

```
packages.Load error ──►  buildContractCoverageFuncImpl
                          returns nil coverage for that pkg
                          pkg NOT added to degraded list
                          (load failure ≠ SSA degradation;
                           no SSA was attempted)

quality.Assess SSA build error ──►  SSADegraded=true
                                    SSADegradedDetails=[{pkg, cause}]
                                    degraded warning on stderr
                                    partial reports returned

All packages degraded ──►  SSAAllDegraded=true
                           header-level tooling notice
                           + per-package cause list

Some packages degraded ──►  SSAAllDegraded absent
                             per-package cause list only

No packages degraded ──►  SSAAllDegraded absent
                           no SSA diagnostics section

External analyzer path ──►  no SSA diagnostics at all
                             (FR-010 / edge case)
```

---

## 6. Validation rules for new fields

- `SSADegradedDetails` length equals `SSADegradedPackages`
  length when both are present; entries are index-aligned
  (same order, same package at `i`).
- `SSAAllDegraded == true` only when
  `SSADegradedDetails` covers every attempted package.
- `Cause` is one line, ≤ 200 runes, no stack trace, paths
  module-relative.
- When `SSADegraded == false`, both `SSADegradedDetails`
  and `SSAAllDegraded` are absent (zero value / nil).

---

## 7. Serialization

New JSON fields are `omitempty` so existing consumers
ignoring unknown fields see no change, and healthy runs
produce byte-identical JSON to before (modulo the toolchain
bump's indirect effects on coverage numbers).

`internal/report/schema.go` gains:

```json
"ssa_degraded_details": {
  "type": "array",
  "items": { "$ref": "#/$defs/SSADegradedPackage" }
},
"ssa_all_degraded": {
  "type": "boolean"
}
```

```json
"SSADegradedPackage": {
  "type": "object",
  "required": ["package", "cause"],
  "properties": {
    "package": { "type": "string" },
    "cause":   { "type": "string" }
  }
}
```

---

## 8. Removed / unchanged entities

- No entity is removed. All existing fields retain their
  meaning.
- `SSADegradedPackages []string` stays the canonical
  package-name list.
- No new top-level entities outside the degraded model.
