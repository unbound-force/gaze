package aireport

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T030 (FR-009, FR-010, SC-004; contracts/all-degraded.md): the
// all-degraded condition is exposed as a machine-readable JSON flag so CI
// automation can distinguish it from partial degradation, and it MUST NOT
// appear when only a subset of packages degraded, when none did, or on the
// external-analyzer path where SSA diagnostics are absent (pinned end to end
// in cmd/gaze/external_analyzer_test.go). The text header (T027), markdown
// callout (T028), and HTML banner (T029) have their own tests; these tests
// pin the JSON wire surfaces of the same flag:
//
//   - the full --format=json payload carries it through the embedded CRAP
//     section (.crap.summary.ssa_all_degraded) because ReportSummary itself
//     is json:"-";
//   - the compact AI payload (CompactForAI) carries it at the top level
//     (summary.ssa_all_degraded) so the AI narrative can frame an
//     all-degraded run as a tooling limitation, not a coverage gap.

// allDegradedCase is one row of the contracts/all-degraded.md negative-case
// table: the degraded packages in the run and whether they exhaust every
// analyzable package.
type allDegradedCase struct {
	name        string
	pkgs        []string
	allDegraded bool
}

// allDegradedCases covers the table's three native rows: all, some, none.
var allDegradedCases = []allDegradedCase{
	{name: "all-degraded", pkgs: []string{"example.com/mod/alpha", "example.com/mod/beta"}, allDegraded: true},
	{name: "partial-degraded", pkgs: []string{"example.com/mod/alpha"}, allDegraded: false},
	{name: "healthy", pkgs: nil, allDegraded: false},
}

// degradedCause is the synthetic one-line cause for every degraded package.
const degradedCause = "ssa build failed: unsupported type substitution"

// degradedDetailsFor builds the cause-bearing, index-aligned companion of
// pkgs (contracts/degraded-json.md): entry i pairs pkgs[i] with its cause.
func degradedDetailsFor(pkgs []string) []taxonomy.SSADegradedPackage {
	if len(pkgs) == 0 {
		return nil
	}
	details := make([]taxonomy.SSADegradedPackage, len(pkgs))
	for i, pkg := range pkgs {
		details[i] = taxonomy.SSADegradedPackage{Package: pkg, Cause: degradedCause}
	}
	return details
}

// syntheticAllDegradedPayload builds the payload the report pipeline would
// produce for the case: the CRAP raw JSON comes from the real crap.WriteJSON
// of a matching synthetic report — the same capture runCRAPStep embeds
// (runner_steps.go) — and Summary mirrors what the pipeline threads onto the
// payload. No analysis runs; the fixture is synthetic by design (research
// R9).
func syntheticAllDegradedPayload(t *testing.T, tc allDegradedCase) *ReportPayload {
	t.Helper()

	rpt := &crap.Report{
		Summary: crap.Summary{
			SSADegradedPackages: tc.pkgs,
			SSADegradedDetails:  degradedDetailsFor(tc.pkgs),
			SSAAllDegraded:      tc.allDegraded,
		},
	}

	var buf bytes.Buffer
	if err := crap.WriteJSON(&buf, rpt); err != nil {
		t.Fatalf("crap.WriteJSON: %v", err)
	}

	return &ReportPayload{
		Summary: ReportSummary{
			SSADegraded:         len(tc.pkgs) > 0,
			SSADegradedPackages: tc.pkgs,
			SSADegradedDetails:  degradedDetailsFor(tc.pkgs),
			SSAAllDegraded:      tc.allDegraded,
		},
		CRAP: json.RawMessage(buf.Bytes()),
	}
}

// assertAllDegradedKeys asserts the two keys whose emission contract is
// identical on every JSON surface (FR-009, FR-010): ssa_all_degraded is
// present and true exactly when every analyzable package degraded, and
// ssa_degraded_details is present — index-aligned with the package list,
// each entry carrying its cause — exactly when at least one package
// degraded. label names the surface in failure messages.
func assertAllDegradedKeys(t *testing.T, summary map[string]json.RawMessage, tc allDegradedCase, label string) {
	t.Helper()

	if raw, ok := summary["ssa_all_degraded"]; tc.allDegraded {
		if !ok || string(raw) != "true" {
			t.Errorf("%s.ssa_all_degraded = %s (present=%v), want true", label, raw, ok)
		}
	} else if ok {
		t.Errorf("%s.ssa_all_degraded = %s, want the key omitted", label, raw)
	}

	rawDetails, ok := summary["ssa_degraded_details"]
	if len(tc.pkgs) == 0 {
		if ok {
			t.Errorf("%s.ssa_degraded_details = %s, want the key omitted", label, rawDetails)
		}
		return
	}
	if !ok {
		t.Fatalf("%s.ssa_degraded_details missing, want %d entries", label, len(tc.pkgs))
	}

	var details []taxonomy.SSADegradedPackage
	if err := json.Unmarshal(rawDetails, &details); err != nil {
		t.Fatalf("unmarshal %s.ssa_degraded_details: %v\nraw: %s", label, err, rawDetails)
	}
	if len(details) != len(tc.pkgs) {
		t.Fatalf("%s.ssa_degraded_details length = %d, want %d", label, len(details), len(tc.pkgs))
	}
	for i, pkg := range tc.pkgs {
		if details[i].Package != pkg || details[i].Cause != degradedCause {
			t.Errorf("%s.ssa_degraded_details[%d] = {%s, %s}, want {%s, %s}",
				label, i, details[i].Package, details[i].Cause, pkg, degradedCause)
		}
	}
}

// assertPackageList asserts a surface's ssa_degraded_packages against the
// case. Degraded runs list exactly the case's packages in order; healthy
// runs keep the surface's pre-041 shape — the key omitted when the surface
// marks it omitempty (the full CRAP summary), null when the key is always
// present (the compact summary).
func assertPackageList(t *testing.T, summary map[string]json.RawMessage, tc allDegradedCase, label string, nullWhenHealthy bool) {
	t.Helper()

	raw, ok := summary["ssa_degraded_packages"]
	if len(tc.pkgs) == 0 {
		switch {
		case nullWhenHealthy && !ok:
			t.Errorf("%s.ssa_degraded_packages key missing — the always-present shape predates spec 041", label)
		case nullWhenHealthy && string(raw) != "null":
			t.Errorf("%s.ssa_degraded_packages = %s, want null", label, raw)
		case !nullWhenHealthy && ok:
			t.Errorf("%s.ssa_degraded_packages = %s, want the key omitted", label, raw)
		}
		return
	}
	if !ok {
		t.Fatalf("%s.ssa_degraded_packages missing, want %v", label, tc.pkgs)
	}

	var pkgs []string
	if err := json.Unmarshal(raw, &pkgs); err != nil {
		t.Fatalf("unmarshal %s.ssa_degraded_packages: %v\nraw: %s", label, err, raw)
	}
	if len(pkgs) != len(tc.pkgs) {
		t.Fatalf("%s.ssa_degraded_packages = %v, want %v", label, pkgs, tc.pkgs)
	}
	for i, pkg := range tc.pkgs {
		if pkgs[i] != pkg {
			t.Errorf("%s.ssa_degraded_packages[%d] = %q, want %q", label, i, pkgs[i], pkg)
		}
	}
}

// TestReportPayload_AllDegradedFlagRidesCRAPSection pins the --format=json
// surface of the all-degraded flag (SC-004). ReportSummary is json:"-", so
// the machine-readable flag reaches the wire through the embedded CRAP
// section: true exactly when every analyzable package degraded, omitted for
// partial and healthy runs (FR-010) — a false value would read as a
// fabricated diagnostic where none exists.
func TestReportPayload_AllDegradedFlagRidesCRAPSection(t *testing.T) {
	for _, tc := range allDegradedCases {
		t.Run(tc.name, func(t *testing.T) {
			payload := syntheticAllDegradedPayload(t, tc)

			data, err := json.Marshal(payload)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}

			var top map[string]json.RawMessage
			if err := json.Unmarshal(data, &top); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if _, ok := top["summary"]; ok {
				t.Errorf("top-level summary key must not be serialised: %s", data)
			}
			rawCRAP, ok := top["crap"]
			if !ok {
				t.Fatalf("payload missing the embedded crap section: %s", data)
			}

			var envelope struct {
				Summary map[string]json.RawMessage `json:"summary"`
			}
			if err := json.Unmarshal(rawCRAP, &envelope); err != nil {
				t.Fatalf("unmarshal CRAP section: %v\nraw: %s", err, rawCRAP)
			}

			assertAllDegradedKeys(t, envelope.Summary, tc, "crap.summary")
			assertPackageList(t, envelope.Summary, tc, "crap.summary", false)
		})
	}
}

// TestCompactForAI_AllDegradedFlagEmittedOnlyWhenTrue pins the AI-facing
// surface: the compact payload's top-level summary carries the flag and its
// cause-bearing details so the AI narrative can frame an all-degraded run as
// a tooling limitation; partial and healthy runs omit both optional keys
// (FR-010). The pre-041 always-present keys keep their shape: ssa_degraded
// mirrors the run state and ssa_degraded_packages is null — not omitted —
// when nothing degraded.
func TestCompactForAI_AllDegradedFlagEmittedOnlyWhenTrue(t *testing.T) {
	for _, tc := range allDegradedCases {
		t.Run(tc.name, func(t *testing.T) {
			payload := syntheticAllDegradedPayload(t, tc)

			data, err := payload.CompactForAI()
			if err != nil {
				t.Fatalf("CompactForAI: %v", err)
			}

			var top struct {
				Summary map[string]json.RawMessage `json:"summary"`
			}
			if err := json.Unmarshal(data, &top); err != nil {
				t.Fatalf("unmarshal compact payload: %v", err)
			}
			if top.Summary == nil {
				t.Fatalf("compact payload missing the summary key: %s", data)
			}

			assertAllDegradedKeys(t, top.Summary, tc, "summary")
			assertPackageList(t, top.Summary, tc, "summary", true)

			// ssa_degraded has no omitempty: the key is always present and
			// mirrors whether anything degraded.
			if raw, ok := top.Summary["ssa_degraded"]; !ok || (string(raw) == "true") != (len(tc.pkgs) > 0) {
				t.Errorf("summary.ssa_degraded = %s (present=%v), want %v", raw, ok, len(tc.pkgs) > 0)
			}
		})
	}
}
