package crap

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// These tests pin the over-threshold regression scope behind the PR
// gate (issue #563): a baseline comparison taken at the PR's base fails
// on a new function over a threshold or on a function the PR made worse
// on a metric now over its threshold, and passes when the PR only
// touches functions that were already bad, or makes one worse while it
// stays within the threshold.

func overThresholdOpts() CompareOptions {
	opts := defaultNewFuncOpts()
	opts.RegressionScope = RegressionScopeOverThreshold
	return opts
}

func TestParseRegressionScope(t *testing.T) {
	tests := []struct {
		in      string
		want    RegressionScope
		wantErr bool
	}{
		{"", RegressionScopeAll, false},
		{"all", RegressionScopeAll, false},
		{"over-threshold", RegressionScopeOverThreshold, false},
		{"over_threshold", "", true},
		{"ALL", "", true},
		{"changed", "", true},
	}
	for _, tt := range tests {
		got, err := ParseRegressionScope(tt.in)
		if tt.wantErr {
			if err == nil || !strings.Contains(err.Error(), "over-threshold") {
				t.Errorf("ParseRegressionScope(%q) error = %v, want an error naming the valid values", tt.in, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("ParseRegressionScope(%q) = %q, %v; want %q, nil", tt.in, got, err, tt.want)
		}
	}
}

func TestCompare_OverThreshold_Verdicts(t *testing.T) {
	tests := []struct {
		name           string
		base, cur      Score
		wantPassed     bool
		wantRegression int
		wantViolations int
	}{
		{
			name:           "worse and now over the CRAP threshold fails",
			base:           makeScore("a.go", "F", 20, nil),
			cur:            makeScore("a.go", "F", 42, nil),
			wantPassed:     false,
			wantRegression: 1, wantViolations: 1,
		},
		{
			name:           "already over and worse fails",
			base:           makeScore("a.go", "F", 40, nil),
			cur:            makeScore("a.go", "F", 56, nil),
			wantPassed:     false,
			wantRegression: 1, wantViolations: 1,
		},
		{
			name:           "worse but within the threshold passes",
			base:           makeScore("a.go", "F", 2, nil),
			cur:            makeScore("a.go", "F", 6, nil),
			wantPassed:     true,
			wantRegression: 1, wantViolations: 0,
		},
		{
			name:           "worse to exactly the threshold passes (strict boundary)",
			base:           makeScore("a.go", "F", 20, nil),
			cur:            makeScore("a.go", "F", 30, nil),
			wantPassed:     true,
			wantRegression: 1, wantViolations: 0,
		},
		{
			name:       "already over and unchanged passes",
			base:       makeScore("a.go", "F", 90, nil),
			cur:        makeScore("a.go", "F", 90.2, nil),
			wantPassed: true,
		},
		{
			name:       "already over and improved passes",
			base:       makeScore("a.go", "F", 90, nil),
			cur:        makeScore("a.go", "F", 60, nil),
			wantPassed: true,
		},
		{
			name:           "GazeCRAP worse and now over its threshold fails",
			base:           makeScore("a.go", "F", 5, float64Ptr(20)),
			cur:            makeScore("a.go", "F", 5, float64Ptr(35)),
			wantPassed:     false,
			wantRegression: 1, wantViolations: 1,
		},
		{
			name:           "CRAP worse within threshold while GazeCRAP stays over and unchanged passes",
			base:           makeScore("a.go", "F", 10, float64Ptr(40)),
			cur:            makeScore("a.go", "F", 14, float64Ptr(40)),
			wantPassed:     true,
			wantRegression: 1, wantViolations: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Compare(
				&Report{Scores: []Score{tt.base}},
				&Report{Scores: []Score{tt.cur}},
				overThresholdOpts())
			s := result.Summary
			if s.Passed != tt.wantPassed {
				t.Errorf("Passed = %v, want %v", s.Passed, tt.wantPassed)
			}
			if s.Regressions != tt.wantRegression {
				t.Errorf("Regressions = %d, want %d", s.Regressions, tt.wantRegression)
			}
			if s.RegressionViolations == nil || *s.RegressionViolations != tt.wantViolations {
				t.Errorf("RegressionViolations = %v, want %d", s.RegressionViolations, tt.wantViolations)
			}
			if s.RegressionScope != RegressionScopeOverThreshold {
				t.Errorf("RegressionScope = %q, want %q", s.RegressionScope, RegressionScopeOverThreshold)
			}
		})
	}
}

// The default scope keeps failing on any regression, whatever its
// score, and leaves the new summary fields unset.
func TestCompare_DefaultScope_AnyRegressionFails(t *testing.T) {
	result := Compare(
		&Report{Scores: []Score{makeScore("a.go", "F", 2, nil)}},
		&Report{Scores: []Score{makeScore("a.go", "F", 6, nil)}},
		defaultNewFuncOpts())
	if result.Summary.Passed {
		t.Error("Passed = true, want false: the default scope fails on every regression")
	}
	if result.Summary.RegressionScope != "" || result.Summary.RegressionViolations != nil {
		t.Errorf("default scope set RegressionScope = %q, RegressionViolations = %v; want both unset",
			result.Summary.RegressionScope, result.Summary.RegressionViolations)
	}
}

// A new function over a threshold still fails under the
// over-threshold scope: an untested complex function added by a PR.
func TestCompare_OverThreshold_NewViolationFails(t *testing.T) {
	// Complexity 6 at 0% coverage: CRAP = 36 + 6 = 42.
	result := Compare(
		&Report{Scores: []Score{makeScore("a.go", "Old", 3, nil)}},
		&Report{Scores: []Score{makeScore("a.go", "Old", 3, nil), makeScore("a.go", "New", Formula(6, 0), nil)}},
		overThresholdOpts())
	if result.Summary.Passed {
		t.Error("Passed = true, want false for a new function over the threshold")
	}
	if result.Summary.NewViolations != 1 {
		t.Errorf("NewViolations = %d, want 1", result.Summary.NewViolations)
	}
}

func TestWriteComparisonJSON_OverThresholdMarksViolations(t *testing.T) {
	result := Compare(
		&Report{Scores: []Score{makeScore("a.go", "Bad", 20, nil), makeScore("a.go", "Fine", 2, nil)}},
		&Report{Scores: []Score{makeScore("a.go", "Bad", 42, nil), makeScore("a.go", "Fine", 6, nil)}},
		overThresholdOpts())
	var buf bytes.Buffer
	if err := WriteComparisonJSON(&buf, result); err != nil {
		t.Fatalf("WriteComparisonJSON: %v", err)
	}
	var out struct {
		Scores []struct {
			Function  string `json:"function"`
			Status    string `json:"status"`
			Violation *bool  `json:"violation"`
		} `json:"scores"`
		Comparison struct {
			RegressionScope      string `json:"regression_scope"`
			RegressionViolations *int   `json:"regression_violations"`
			Regressions          int    `json:"regressions"`
			Passed               bool   `json:"passed"`
		} `json:"comparison"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, buf.String())
	}
	if out.Comparison.RegressionScope != "over-threshold" || out.Comparison.RegressionViolations == nil ||
		*out.Comparison.RegressionViolations != 1 || out.Comparison.Regressions != 2 || out.Comparison.Passed {
		t.Errorf("comparison = %+v, want scope over-threshold, 2 regressions, 1 violation, not passed", out.Comparison)
	}
	got := map[string]bool{}
	for _, s := range out.Scores {
		if s.Status != "regression" {
			t.Errorf("%s status = %q, want regression", s.Function, s.Status)
		}
		got[s.Function] = s.Violation != nil && *s.Violation
	}
	if !got["Bad"] || got["Fine"] {
		t.Errorf("violation flags = %v, want Bad=true, Fine=false", got)
	}
}

// The default scope's JSON carries none of the new fields, so existing
// --baseline consumers see unchanged output.
func TestWriteComparisonJSON_DefaultScopeOmitsNewFields(t *testing.T) {
	result := Compare(
		&Report{Scores: []Score{makeScore("a.go", "F", 2, nil)}},
		&Report{Scores: []Score{makeScore("a.go", "F", 6, nil)}},
		defaultNewFuncOpts())
	var buf bytes.Buffer
	if err := WriteComparisonJSON(&buf, result); err != nil {
		t.Fatalf("WriteComparisonJSON: %v", err)
	}
	for _, field := range []string{`"violation"`, `"regression_scope"`, `"regression_violations"`} {
		if strings.Contains(buf.String(), field) {
			t.Errorf("default-scope JSON contains %s:\n%s", field, buf.String())
		}
	}
}

func TestWriteComparisonText_OverThresholdSplitsRegressions(t *testing.T) {
	result := Compare(
		&Report{Scores: []Score{makeScore("a.go", "Bad", 20, nil), makeScore("a.go", "Fine", 2, nil)}},
		&Report{Scores: []Score{makeScore("a.go", "Bad", 42, nil), makeScore("a.go", "Fine", 6, nil)}},
		overThresholdOpts())
	var buf bytes.Buffer
	if err := WriteComparisonText(&buf, result); err != nil {
		t.Fatalf("WriteComparisonText: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "2 regressions (1 over threshold)") {
		t.Errorf("counts line missing the over-threshold count:\n%s", out)
	}
	over := strings.Index(out, "Regressions (over threshold):")
	within := strings.Index(out, "Regressions (within threshold):")
	if over < 0 || within < 0 || over > within {
		t.Fatalf("want an over-threshold table before a within-threshold table:\n%s", out)
	}
	if bad := strings.Index(out[over:], "Bad"); bad < 0 || over+bad > within {
		t.Errorf("Bad must be listed under the over-threshold table:\n%s", out)
	}
	if fine := strings.Index(out[within:], "Fine"); fine < 0 {
		t.Errorf("Fine must be listed under the within-threshold table:\n%s", out)
	}
}
