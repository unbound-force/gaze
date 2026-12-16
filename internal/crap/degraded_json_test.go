package crap_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// pre041Summary mirrors crap.Summary as it stood before spec 041, with the
// two spec-041 additions (SSADegradedDetails, SSAAllDegraded) stripped. The
// surviving fields keep crap.Summary's declaration order and exact JSON tags,
// so a summary whose new fields are zero-valued must marshal to byte-identical
// JSON (specs/041-ssa-go127-degradation/contracts/degraded-json.md, "Healthy
// runs — byte-identical").
type pre041Summary struct {
	TotalFunctions              int                      `json:"total_functions"`
	AvgComplexity               float64                  `json:"avg_complexity"`
	AvgLineCoverage             float64                  `json:"avg_line_coverage"`
	AvgCRAP                     float64                  `json:"avg_crap"`
	CRAPload                    int                      `json:"crapload"`
	CRAPThreshold               float64                  `json:"crap_threshold"`
	GazeCRAPload                *int                     `json:"gaze_crapload,omitempty"`
	GazeCRAPThreshold           *float64                 `json:"gaze_crap_threshold,omitempty"`
	AvgGazeCRAP                 *float64                 `json:"avg_gaze_crap,omitempty"`
	AvgContractCoverage         *float64                 `json:"avg_contract_coverage,omitempty"`
	QuadrantCounts              map[crap.Quadrant]int    `json:"quadrant_counts,omitempty"`
	FixStrategyCounts           map[crap.FixStrategy]int `json:"fix_strategy_counts,omitempty"`
	WorstCRAP                   []crap.Score             `json:"worst_crap"`
	WorstGazeCRAP               []crap.Score             `json:"worst_gaze_crap,omitempty"`
	RecommendedActions          []crap.RecommendedAction `json:"recommended_actions,omitempty"`
	SSADegradedPackages         []string                 `json:"ssa_degraded_packages,omitempty"`
	CognitiveComplexityTotal    *int                     `json:"cognitive_complexity_total,omitempty"`
	CognitiveComplexityExceeded *int                     `json:"cognitive_complexity_exceeded,omitempty"`
}

// TestSummary_DegradedDetailsRoundTripPreservesAlignment pins the dual-field
// contract from specs/041-ssa-go127-degradation/contracts/degraded-json.md:
// SSADegradedDetails is the index-aligned companion of SSADegradedPackages —
// same cardinality, same package at position i, same order — and every entry
// carries the per-package "package" and "cause" keys. The package order is
// deliberately non-sorted so the round trip pins positional (not sorted)
// alignment: reordering either list breaks the contract even when the sets
// match.
func TestSummary_DegradedDetailsRoundTripPreservesAlignment(t *testing.T) {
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
	details := make([]taxonomy.SSADegradedPackage, len(pkgs))
	for i, pkg := range pkgs {
		details[i] = taxonomy.SSADegradedPackage{Package: pkg, Cause: causes[i]}
	}

	summary := crap.Summary{
		TotalFunctions:      3,
		AvgComplexity:       4.5,
		AvgLineCoverage:     60.0,
		AvgCRAP:             12.5,
		CRAPload:            1,
		CRAPThreshold:       30.0,
		SSADegradedPackages: pkgs,
		SSADegradedDetails:  details,
	}

	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("failed to marshal degraded Summary: %v", err)
	}

	// Raw-key pass: the details array must carry the per-package
	// package/cause keys, index-aligned with the packages array.
	var raw struct {
		SSADegradedPackages []string            `json:"ssa_degraded_packages"`
		SSADegradedDetails  []map[string]string `json:"ssa_degraded_details"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("failed to unmarshal degraded Summary JSON: %v\nJSON: %s", err, data)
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

	// Typed round trip: unmarshaling back into crap.Summary must preserve
	// the alignment, order, and values.
	var roundTripped crap.Summary
	if err := json.Unmarshal(data, &roundTripped); err != nil {
		t.Fatalf("failed to unmarshal into crap.Summary: %v", err)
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

// TestSummary_HealthyPayloadByteIdenticalToPre041Shape pins the byte-identity
// half of the degraded-json contract: a Summary whose spec-041 fields are
// zero-valued must marshal to the exact bytes a pre-041 Summary produced. The
// pre-change shape is reconstructed by round-tripping the marshaled JSON
// through pre041Summary (a struct with the new fields stripped), so the two
// marshals must agree byte-for-byte.
func TestSummary_HealthyPayloadByteIdenticalToPre041Shape(t *testing.T) {
	score := crap.Score{
		Package:      "pkg",
		Function:     "Foo",
		File:         "pkg/foo.go",
		Line:         10,
		EndLine:      25,
		Complexity:   5,
		LineCoverage: 80.0,
		CRAP:         5.0,
	}

	buildHealthy := func() crap.Summary {
		gazeLoad := 3
		gazeThreshold := 22.5
		avgGaze := 15.5
		avgContract := 71.25
		cogTotal := 9
		cogExceeded := 1
		return crap.Summary{
			TotalFunctions:              12,
			AvgComplexity:               4.5,
			AvgLineCoverage:             62.5,
			AvgCRAP:                     14.25,
			CRAPload:                    2,
			CRAPThreshold:               30.0,
			GazeCRAPload:                &gazeLoad,
			GazeCRAPThreshold:           &gazeThreshold,
			AvgGazeCRAP:                 &avgGaze,
			AvgContractCoverage:         &avgContract,
			QuadrantCounts:              map[crap.Quadrant]int{crap.Q1Safe: 10, crap.Q4Dangerous: 2},
			FixStrategyCounts:           map[crap.FixStrategy]int{crap.FixAddTests: 1, crap.FixDecompose: 1},
			WorstCRAP:                   []crap.Score{score},
			RecommendedActions:          []crap.RecommendedAction{{Function: "Foo", Package: "pkg", File: "pkg/foo.go", Line: 10, FixStrategy: crap.FixAddTests, CRAP: 42.0, Complexity: 21}},
			CognitiveComplexityTotal:    &cogTotal,
			CognitiveComplexityExceeded: &cogExceeded,
		}
	}

	cases := []struct {
		name    string
		summary crap.Summary
	}{
		{
			// A healthy run: no degraded packages, both new fields zero.
			name:    "healthy run",
			summary: buildHealthy(),
		},
		{
			// A pre-041 degraded run: package list only, no details and no
			// all-degraded flag. Post-041 code that leaves the new fields
			// zero must still emit the pre-041 bytes.
			name: "legacy degraded run with packages list only",
			summary: func() crap.Summary {
				s := buildHealthy()
				s.SSADegradedPackages = []string{"github.com/example/proj/internal/chrome"}
				return s
			}(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newBytes, err := json.Marshal(tc.summary)
			if err != nil {
				t.Fatalf("failed to marshal Summary: %v", err)
			}

			var legacy pre041Summary
			if err := json.Unmarshal(newBytes, &legacy); err != nil {
				t.Fatalf("failed to unmarshal into pre-041 shape: %v\nJSON: %s", err, newBytes)
			}
			legacyBytes, err := json.Marshal(legacy)
			if err != nil {
				t.Fatalf("failed to marshal pre-041 shape: %v", err)
			}

			if !bytes.Equal(newBytes, legacyBytes) {
				t.Fatalf("Summary JSON is not byte-identical to the pre-041 shape:\ngot:  %s\nwant: %s", newBytes, legacyBytes)
			}
			for _, key := range []string{`"ssa_degraded_details"`, `"ssa_all_degraded"`} {
				if strings.Contains(string(newBytes), key) {
					t.Errorf("Summary JSON must not contain %s when the spec-041 fields are zero-valued:\n%s", key, newBytes)
				}
			}
		})
	}
}

// TestSummary_SSAAllDegradedEmittedOnlyWhenTrue pins the single nullability
// contract from the human-approved spec-review advisory: SSAAllDegraded is a
// plain bool with omitempty, so the wire form is "present only when true" —
// byte-identical to the contract's original *bool prose, with nil-vs-false
// never distinguished. An all-degraded run emits ssa_all_degraded:true;
// partial degradation and healthy runs omit the key entirely.
func TestSummary_SSAAllDegradedEmittedOnlyWhenTrue(t *testing.T) {
	cases := []struct {
		name      string
		summary   crap.Summary
		wantKey   bool
		wantValue bool
	}{
		{
			name: "all degraded emits true",
			summary: crap.Summary{
				SSADegradedPackages: []string{"github.com/example/proj/internal/chrome"},
				SSADegradedDetails: []taxonomy.SSADegradedPackage{{
					Package: "github.com/example/proj/internal/chrome",
					Cause:   "SSA build failed: type error in chrome.go:12",
				}},
				SSAAllDegraded: true,
			},
			wantKey:   true,
			wantValue: true,
		},
		{
			name: "partial degraded omits the key",
			summary: crap.Summary{
				SSADegradedPackages: []string{
					"github.com/example/proj/internal/chrome",
					"github.com/example/proj/internal/healthy",
				},
				SSADegradedDetails: []taxonomy.SSADegradedPackage{
					{Package: "github.com/example/proj/internal/chrome", Cause: "SSA build failed: type error in chrome.go:12"},
					{Package: "github.com/example/proj/internal/healthy", Cause: "SSA build failed: type error in healthy.go:7"},
				},
				SSAAllDegraded: false,
			},
			wantKey: false,
		},
		{
			name:    "healthy omits the key",
			summary: crap.Summary{},
			wantKey: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.summary)
			if err != nil {
				t.Fatalf("failed to marshal Summary: %v", err)
			}

			var probe map[string]json.RawMessage
			if err := json.Unmarshal(data, &probe); err != nil {
				t.Fatalf("failed to unmarshal Summary JSON: %v", err)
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
					t.Errorf("all-degraded Summary must carry \"ssa_all_degraded\":true verbatim:\n%s", data)
				}
			}

			// Wiring: the companion fields must match the scenario, so the
			// presence/absence of ssa_all_degraded above is not vacuous.
			_, degradedPkgsPresent := probe["ssa_degraded_packages"]
			_, degradedDetailsPresent := probe["ssa_degraded_details"]
			if tc.summary.SSADegradedPackages != nil {
				if !degradedPkgsPresent || !degradedDetailsPresent {
					t.Errorf("degraded Summary must carry both companion fields: ssa_degraded_packages=%v ssa_degraded_details=%v\nJSON: %s",
						degradedPkgsPresent, degradedDetailsPresent, data)
				}
			} else if degradedPkgsPresent || degradedDetailsPresent {
				t.Errorf("healthy Summary must carry no SSA degraded fields: ssa_degraded_packages=%v ssa_degraded_details=%v\nJSON: %s",
					degradedPkgsPresent, degradedDetailsPresent, data)
			}
		})
	}
}
