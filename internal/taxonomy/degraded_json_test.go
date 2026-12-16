package taxonomy

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// pre041PackageSummary mirrors PackageSummary as it stood before spec 041,
// with the two spec-041 additions (SSADegradedDetails, SSAAllDegraded)
// stripped. The surviving fields keep PackageSummary's declaration order and
// exact JSON tags, so a summary whose new fields are zero-valued must marshal
// to byte-identical JSON (specs/041-ssa-go127-degradation/contracts/
// degraded-json.md, "Healthy runs — byte-identical").
type pre041PackageSummary struct {
	Reason                       string                `json:"reason,omitempty"`
	TotalTests                   int                   `json:"total_tests"`
	AverageContractCoverage      float64               `json:"average_contract_coverage"`
	TotalOverSpecifications      int                   `json:"total_over_specifications"`
	WorstCoverageTests           []QualityReport       `json:"worst_coverage_tests"`
	AssertionDetectionConfidence int                   `json:"assertion_detection_confidence"`
	SSADegraded                  bool                  `json:"ssa_degraded"`
	SSADegradedPackages          []string              `json:"ssa_degraded_packages,omitempty"`
	SkippedTests                 int                   `json:"skipped_tests"`
	SkippedTestNames             []string              `json:"skipped_test_names,omitempty"`
	ClassificationCounts         *ClassificationCounts `json:"classification_counts,omitempty"`
}

// TestSSADegradedPackage_JSONFieldNames pins the entry shape the report
// schemas mark required: both the package and cause keys are always emitted —
// never omitted for zero values — because CrapSchema and QualitySchema both
// list them as required properties of SSADegradedPackage.
func TestSSADegradedPackage_JSONFieldNames(t *testing.T) {
	entry := SSADegradedPackage{
		Package: "github.com/example/proj/internal/foo",
		Cause:   "cannot parse file foo.go: unexpected token",
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("failed to marshal SSADegradedPackage: %v", err)
	}
	want := `{"package":"github.com/example/proj/internal/foo","cause":"cannot parse file foo.go: unexpected token"}`
	if string(data) != want {
		t.Errorf("SSADegradedPackage JSON = %s\nwant: %s", data, want)
	}

	// Zero values must still emit both keys: the schemas require them, so
	// the struct tags MUST NOT carry omitempty.
	empty, err := json.Marshal(SSADegradedPackage{})
	if err != nil {
		t.Fatalf("failed to marshal zero-value SSADegradedPackage: %v", err)
	}
	if string(empty) != `{"package":"","cause":""}` {
		t.Errorf("zero-value SSADegradedPackage JSON = %s, want %s", empty, `{"package":"","cause":""}`)
	}
}

// TestPackageSummary_DegradedDetailsRoundTripPreservesAlignment pins the
// dual-field contract from specs/041-ssa-go127-degradation/contracts/
// degraded-json.md for the quality side: SSADegradedDetails is the
// index-aligned companion of SSADegradedPackages — same cardinality, same
// package at position i, same order — every entry carries the per-package
// "package" and "cause" keys, and the old ssa_degraded field stays present.
// The package order is deliberately non-sorted so the round trip pins
// positional (not sorted) alignment.
func TestPackageSummary_DegradedDetailsRoundTripPreservesAlignment(t *testing.T) {
	pkgs := []string{
		"github.com/example/proj/internal/zebra",
		"github.com/example/proj/internal/alpha",
		"github.com/example/proj/internal/middle",
	}
	causes := []string{
		"cannot parse file zebra.go: unexpected token",
		"SSA build failed: type error in alpha.go:12",
		"packages.Load: no Go files in middle",
	}
	details := make([]SSADegradedPackage, len(pkgs))
	for i, pkg := range pkgs {
		details[i] = SSADegradedPackage{Package: pkg, Cause: causes[i]}
	}

	summary := PackageSummary{
		TotalTests:                   3,
		AverageContractCoverage:      40.0,
		TotalOverSpecifications:      0,
		AssertionDetectionConfidence: 80,
		SSADegraded:                  true,
		SSADegradedPackages:          pkgs,
		SSADegradedDetails:           details,
	}

	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("failed to marshal degraded PackageSummary: %v", err)
	}

	// Raw-key pass: the details array must carry the per-package
	// package/cause keys, index-aligned with the packages array, and the
	// old ssa_degraded field must stay present (old fields unchanged).
	var raw struct {
		SSADegraded         bool                `json:"ssa_degraded"`
		SSADegradedPackages []string            `json:"ssa_degraded_packages"`
		SSADegradedDetails  []map[string]string `json:"ssa_degraded_details"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("failed to unmarshal degraded PackageSummary JSON: %v\nJSON: %s", err, data)
	}
	if !raw.SSADegraded {
		t.Errorf("ssa_degraded = false, want true (old field must remain present on degraded runs)")
	}
	if len(raw.SSADegradedPackages) != len(pkgs) {
		t.Fatalf("ssa_degraded_packages cardinality = %d, want %d", len(raw.SSADegradedPackages), len(pkgs))
	}
	if len(raw.SSADegradedDetails) != len(raw.SSADegradedPackages) {
		t.Fatalf("ssa_degraded_details cardinality %d != ssa_degraded_packages cardinality %d (index alignment requires equal length)",
			len(raw.SSADegradedDetails), len(raw.SSADegradedPackages))
	}
	for i, detail := range raw.SSADegradedDetails {
		if got := detail["package"]; got != pkgs[i] {
			t.Errorf("ssa_degraded_details[%d][\"package\"] = %q, want %q (index-aligned with ssa_degraded_packages[%d])",
				i, got, pkgs[i], i)
		}
		if got := detail["cause"]; got != causes[i] {
			t.Errorf("ssa_degraded_details[%d][\"cause\"] = %q, want %q", i, got, causes[i])
		}
	}

	// Typed round trip: unmarshaling back into PackageSummary must preserve
	// the alignment, order, and values.
	var roundTripped PackageSummary
	if err := json.Unmarshal(data, &roundTripped); err != nil {
		t.Fatalf("failed to unmarshal into PackageSummary: %v", err)
	}
	if len(roundTripped.SSADegradedDetails) != len(roundTripped.SSADegradedPackages) {
		t.Fatalf("round-tripped details cardinality %d != packages cardinality %d",
			len(roundTripped.SSADegradedDetails), len(roundTripped.SSADegradedPackages))
	}
	for i, pkg := range roundTripped.SSADegradedPackages {
		if roundTripped.SSADegradedDetails[i].Package != pkg {
			t.Errorf("round-tripped details[%d].Package = %q, want %q (same package at position %d in both lists)",
				i, roundTripped.SSADegradedDetails[i].Package, pkg, i)
		}
		if roundTripped.SSADegradedDetails[i].Cause != causes[i] {
			t.Errorf("round-tripped details[%d].Cause = %q, want %q",
				i, roundTripped.SSADegradedDetails[i].Cause, causes[i])
		}
	}
}

// TestPackageSummary_HealthyPayloadByteIdenticalToPre041Shape pins the
// byte-identity half of the degraded-json contract: a PackageSummary whose
// spec-041 fields are zero-valued must marshal to the exact bytes a pre-041
// PackageSummary produced. The pre-change shape is reconstructed by
// round-tripping the marshaled JSON through pre041PackageSummary (a struct
// with the new fields stripped), so the two marshals must agree
// byte-for-byte.
func TestPackageSummary_HealthyPayloadByteIdenticalToPre041Shape(t *testing.T) {
	buildHealthy := func() PackageSummary {
		return PackageSummary{
			TotalTests:                   12,
			AverageContractCoverage:      87.5,
			TotalOverSpecifications:      1,
			WorstCoverageTests:           []QualityReport{{TestFunction: "TestSave", TestLocation: "store_test.go:10"}},
			AssertionDetectionConfidence: 90,
			SSADegraded:                  false,
			SkippedTests:                 2,
			SkippedTestNames:             []string{"TestBDDStyle"},
		}
	}

	cases := []struct {
		name    string
		summary PackageSummary
	}{
		{
			// A healthy run: no degraded packages, both new fields zero.
			name:    "healthy run",
			summary: buildHealthy(),
		},
		{
			// A pre-041 degraded run: ssa_degraded plus the package list
			// only. Post-041 code that leaves the new fields zero must
			// still emit the pre-041 bytes.
			name: "legacy degraded run with packages list only",
			summary: func() PackageSummary {
				s := buildHealthy()
				s.SSADegraded = true
				s.SSADegradedPackages = []string{"github.com/example/proj/internal/chrome"}
				return s
			}(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newBytes, err := json.Marshal(tc.summary)
			if err != nil {
				t.Fatalf("failed to marshal PackageSummary: %v", err)
			}

			var legacy pre041PackageSummary
			if err := json.Unmarshal(newBytes, &legacy); err != nil {
				t.Fatalf("failed to unmarshal into pre-041 shape: %v\nJSON: %s", err, newBytes)
			}
			legacyBytes, err := json.Marshal(legacy)
			if err != nil {
				t.Fatalf("failed to marshal pre-041 shape: %v", err)
			}

			if !bytes.Equal(newBytes, legacyBytes) {
				t.Fatalf("PackageSummary JSON is not byte-identical to the pre-041 shape:\ngot:  %s\nwant: %s", newBytes, legacyBytes)
			}
			for _, key := range []string{`"ssa_degraded_details"`, `"ssa_all_degraded"`} {
				if strings.Contains(string(newBytes), key) {
					t.Errorf("PackageSummary JSON must not contain %s when the spec-041 fields are zero-valued:\n%s", key, newBytes)
				}
			}
		})
	}
}

// TestPackageSummary_SSAAllDegradedEmittedOnlyWhenTrue pins the single
// nullability contract from the human-approved spec-review advisory:
// SSAAllDegraded is a plain bool with omitempty, so the wire form is "present
// only when true" — byte-identical to the contract's original *bool prose,
// with nil-vs-false never distinguished. An all-degraded run emits
// ssa_all_degraded:true; partial degradation and healthy runs omit the key
// entirely while the old ssa_degraded field stays present in every case.
func TestPackageSummary_SSAAllDegradedEmittedOnlyWhenTrue(t *testing.T) {
	cases := []struct {
		name       string
		summary    PackageSummary
		wantKey    bool
		wantValue  bool
		wantSSAKey string // expected literal ssa_degraded value in the JSON
	}{
		{
			name: "all degraded emits true",
			summary: PackageSummary{
				SSADegraded:         true,
				SSADegradedPackages: []string{"github.com/example/proj/internal/chrome"},
				SSADegradedDetails: []SSADegradedPackage{{
					Package: "github.com/example/proj/internal/chrome",
					Cause:   "SSA build failed: type error in chrome.go:12",
				}},
				SSAAllDegraded: true,
			},
			wantKey:    true,
			wantValue:  true,
			wantSSAKey: `"ssa_degraded":true`,
		},
		{
			name: "partial degraded omits the key",
			summary: PackageSummary{
				SSADegraded: true,
				SSADegradedPackages: []string{
					"github.com/example/proj/internal/chrome",
					"github.com/example/proj/internal/healthy",
				},
				SSADegradedDetails: []SSADegradedPackage{
					{Package: "github.com/example/proj/internal/chrome", Cause: "SSA build failed: type error in chrome.go:12"},
					{Package: "github.com/example/proj/internal/healthy", Cause: "SSA build failed: type error in healthy.go:7"},
				},
				SSAAllDegraded: false,
			},
			wantKey:    false,
			wantSSAKey: `"ssa_degraded":true`,
		},
		{
			name:       "healthy omits the key",
			summary:    PackageSummary{},
			wantKey:    false,
			wantSSAKey: `"ssa_degraded":false`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.summary)
			if err != nil {
				t.Fatalf("failed to marshal PackageSummary: %v", err)
			}

			// Old-field wiring: ssa_degraded carries no omitempty, so it is
			// present in every payload — degraded or healthy.
			if !strings.Contains(string(data), tc.wantSSAKey) {
				t.Fatalf("PackageSummary JSON must carry %s:\n%s", tc.wantSSAKey, data)
			}

			var probe map[string]json.RawMessage
			if err := json.Unmarshal(data, &probe); err != nil {
				t.Fatalf("failed to unmarshal PackageSummary JSON: %v", err)
			}
			raw, present := probe["ssa_all_degraded"]
			if present != tc.wantKey {
				t.Fatalf("ssa_all_degraded presence = %v, want %v\nJSON: %s", present, tc.wantKey, data)
			}
			if present {
				var got bool
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatalf("ssa_all_degraded is not a bool: %v\nJSON: %s", err, data)
				}
				if got != tc.wantValue {
					t.Errorf("ssa_all_degraded = %v, want %v", got, tc.wantValue)
				}
				if tc.wantValue && !strings.Contains(string(data), `"ssa_all_degraded":true`) {
					t.Errorf("all-degraded PackageSummary must carry \"ssa_all_degraded\":true verbatim:\n%s", data)
				}
			}

			// Wiring: the companion fields must match the scenario, so the
			// presence/absence of ssa_all_degraded above is not vacuous.
			_, degradedPkgsPresent := probe["ssa_degraded_packages"]
			_, degradedDetailsPresent := probe["ssa_degraded_details"]
			if tc.summary.SSADegradedPackages != nil {
				if !degradedPkgsPresent || !degradedDetailsPresent {
					t.Errorf("degraded PackageSummary must carry both companion fields: ssa_degraded_packages=%v ssa_degraded_details=%v\nJSON: %s",
						degradedPkgsPresent, degradedDetailsPresent, data)
				}
			} else if degradedPkgsPresent || degradedDetailsPresent {
				t.Errorf("healthy PackageSummary must carry no SSA degraded companion fields: ssa_degraded_packages=%v ssa_degraded_details=%v\nJSON: %s",
					degradedPkgsPresent, degradedDetailsPresent, data)
			}
		})
	}
}
