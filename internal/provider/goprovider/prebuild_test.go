// prebuild_test.go pins the Options-path handoff for SSA-degradation
// details (spec 041, R4): PrebuildContractCoverage runs Build once,
// returns the stashed details verbatim, and hands Analyze a replay
// provider whose Build serves the original results.

package goprovider

import (
	"errors"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// fakeDetailerProvider is a crap.ContractCoverageProvider test fake that
// implements DegradedDetailer, counting Build calls and serving canned
// results.
type fakeDetailerProvider struct {
	buildCalls   int
	ccFunc       func(pkg, function string) (crap.ContractCoverageInfo, bool)
	degradedPkgs []string
	details      []taxonomy.SSADegradedPackage
	allDegraded  bool
	err          error
}

func (f *fakeDetailerProvider) Build(_ []string, _ string) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, error) {
	f.buildCalls++
	return f.ccFunc, f.degradedPkgs, f.err
}

func (f *fakeDetailerProvider) DegradedDetails() []taxonomy.SSADegradedPackage {
	return f.details
}

func (f *fakeDetailerProvider) AllDegraded() bool {
	return f.allDegraded
}

// fakePlainProvider implements only crap.ContractCoverageProvider — the
// passthrough shape (mocks, test fakes) whose Build must NOT be called
// by PrebuildContractCoverage.
type fakePlainProvider struct {
	buildCalls int
}

func (f *fakePlainProvider) Build(_ []string, _ string) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, error) {
	f.buildCalls++
	return nil, nil, nil
}

// Compile-time interface checks for the fakes.
var (
	_ crap.ContractCoverageProvider = (*fakeDetailerProvider)(nil)
	_ crap.ContractCoverageProvider = (*fakePlainProvider)(nil)
	_ DegradedDetailer              = (*fakeDetailerProvider)(nil)
)

// TestPrebuildContractCoverage_DegradedDetailsCarried pins the primary
// handoff: a DegradedDetailer's Build runs exactly once during prebuild,
// the stashed details and all-degraded flag are returned, and the replay
// provider serves Analyze the original lookup function, degraded package
// list, and no error — without touching the original provider again.
func TestPrebuildContractCoverage_DegradedDetailsCarried(t *testing.T) {
	details := []taxonomy.SSADegradedPackage{
		{Package: "example.com/a", Cause: "ssa build failed: unsupported Go version"},
		{Package: "example.com/b", Cause: "cannot import \"C\""},
	}
	provider := &fakeDetailerProvider{
		ccFunc: func(pkg, function string) (crap.ContractCoverageInfo, bool) {
			return crap.ContractCoverageInfo{Percentage: 50}, true
		},
		degradedPkgs: []string{"example.com/a", "example.com/b"},
		details:      details,
		allDegraded:  true,
	}

	replay, gotDetails, gotAll := PrebuildContractCoverage(provider, []string{"./..."}, ".")

	if provider.buildCalls != 1 {
		t.Errorf("original provider Build calls = %d, want exactly 1 (prebuild)", provider.buildCalls)
	}
	if !gotAll {
		t.Error("returned allDegraded = false, want true (the flag the provider stashed)")
	}
	if len(gotDetails) != len(details) {
		t.Fatalf("details = %+v, want %+v", gotDetails, details)
	}
	for i, want := range details {
		if gotDetails[i] != want {
			t.Errorf("details[%d] = %+v, want %+v", i, gotDetails[i], want)
		}
	}
	pre, ok := replay.(*PrebuiltContractCoverageProvider)
	if !ok {
		t.Fatalf("replay provider type = %T, want *PrebuiltContractCoverageProvider", replay)
	}
	if pre.Err != nil {
		t.Errorf("replay Err = %v, want nil", pre.Err)
	}
	if len(pre.DegradedPkgs) != 2 || pre.DegradedPkgs[0] != "example.com/a" || pre.DegradedPkgs[1] != "example.com/b" {
		t.Errorf("replay DegradedPkgs = %v, want [example.com/a example.com/b]", pre.DegradedPkgs)
	}
	if !pre.SSAAllDegraded {
		t.Error("replay SSAAllDegraded = false, want true (carried from the original build)")
	}

	// The replay serves the original results without re-running the pipeline.
	fn, degradedPkgs, err := replay.Build([]string{"./..."}, ".")
	if err != nil {
		t.Fatalf("replay Build error = %v, want nil", err)
	}
	if fn == nil {
		t.Fatal("replay Build ccFunc = nil, want the original lookup function")
	}
	if info, ok := fn("example.com/a", "DoWork"); !ok || info.Percentage != 50 {
		t.Errorf("replay ccFunc = (%+v, %t), want (Percentage 50, true)", info, ok)
	}
	if len(degradedPkgs) != 2 || degradedPkgs[0] != "example.com/a" || degradedPkgs[1] != "example.com/b" {
		t.Errorf("replay Build degradedPkgs = %v, want [example.com/a example.com/b]", degradedPkgs)
	}
	if provider.buildCalls != 1 {
		t.Errorf("original provider Build calls after replay Build = %d, want 1", provider.buildCalls)
	}
}

// TestPrebuildContractCoverage_HealthyBuildNilDetails pins the healthy
// half of the handoff: a build that stashes no details returns nil with
// a false all-degraded flag, and the replay carries both through for
// Analyze's Options copy.
func TestPrebuildContractCoverage_HealthyBuildNilDetails(t *testing.T) {
	provider := &fakeDetailerProvider{}
	replay, details, allDegraded := PrebuildContractCoverage(provider, []string{"./..."}, ".")
	if details != nil {
		t.Errorf("details = %+v, want nil on healthy build", details)
	}
	if allDegraded {
		t.Error("allDegraded = true, want false on healthy build")
	}
	if provider.buildCalls != 1 {
		t.Errorf("Build calls = %d, want 1", provider.buildCalls)
	}
	pre, ok := replay.(*PrebuiltContractCoverageProvider)
	if !ok {
		t.Fatalf("replay provider type = %T, want *PrebuiltContractCoverageProvider", replay)
	}
	if pre.SSADegradedDetails != nil {
		t.Errorf("replay SSADegradedDetails = %+v, want nil", pre.SSADegradedDetails)
	}
	if pre.SSAAllDegraded {
		t.Error("replay SSAAllDegraded = true, want false on healthy build")
	}
}

// TestPrebuildContractCoverage_NonDetailerPassthrough pins the
// passthrough shape: providers that do not implement DegradedDetailer
// (mocks, test fakes) pass through unchanged with nil details, and
// their Build is NOT called — Analyze's own Build invocation stays
// exactly as before.
func TestPrebuildContractCoverage_NonDetailerPassthrough(t *testing.T) {
	provider := &fakePlainProvider{}
	replay, details, allDegraded := PrebuildContractCoverage(provider, []string{"./..."}, ".")
	if details != nil {
		t.Errorf("details = %+v, want nil for non-detailer passthrough", details)
	}
	if allDegraded {
		t.Error("allDegraded = true, want false for non-detailer passthrough")
	}
	if same, ok := replay.(*fakePlainProvider); !ok || same != provider {
		t.Errorf("replay provider = %T, want the original provider passed through unchanged", replay)
	}
	if provider.buildCalls != 0 {
		t.Errorf("Build calls = %d, want 0 (passthrough must not call Build)", provider.buildCalls)
	}
}

// TestPrebuildContractCoverage_NilProvider pins the nil handoff: a nil
// provider passes through as nil with nil details and a false flag.
func TestPrebuildContractCoverage_NilProvider(t *testing.T) {
	replay, details, allDegraded := PrebuildContractCoverage(nil, []string{"./..."}, ".")
	if replay != nil {
		t.Errorf("replay provider = %T, want nil", replay)
	}
	if details != nil {
		t.Errorf("details = %+v, want nil", details)
	}
	if allDegraded {
		t.Error("allDegraded = true, want false for nil provider")
	}
}

// TestPrebuildContractCoverage_BuildErrorPreserved pins the error path:
// the replay returns the original Build error alongside the degraded
// data, so Analyze's warn-and-continue semantics behave exactly as if
// the original provider had been called.
func TestPrebuildContractCoverage_BuildErrorPreserved(t *testing.T) {
	wantErr := errors.New("quality pipeline exploded")
	provider := &fakeDetailerProvider{
		degradedPkgs: []string{"example.com/a"},
		details:      []taxonomy.SSADegradedPackage{{Package: "example.com/a", Cause: "boom"}},
		err:          wantErr,
	}
	replay, details, _ := PrebuildContractCoverage(provider, []string{"./..."}, ".")
	if len(details) != 1 || details[0].Package != "example.com/a" {
		t.Errorf("details = %+v, want one entry for example.com/a", details)
	}
	pre, ok := replay.(*PrebuiltContractCoverageProvider)
	if !ok {
		t.Fatalf("replay provider type = %T, want *PrebuiltContractCoverageProvider", replay)
	}
	fn, degradedPkgs, err := pre.Build([]string{"./..."}, ".")
	if !errors.Is(err, wantErr) {
		t.Errorf("replay Build error = %v, want the original %v", err, wantErr)
	}
	if fn != nil {
		t.Error("replay Build ccFunc non-nil, want nil on the error path")
	}
	if len(degradedPkgs) != 1 || degradedPkgs[0] != "example.com/a" {
		t.Errorf("replay Build degradedPkgs = %v, want [example.com/a]", degradedPkgs)
	}
}

// TestPrebuildContractCoverage_CauseCarriedVerbatim pins the
// single-sanitization rule (contracts/cause-format.md): the cause was
// sanitized once at capture (quality.Assess, T017) and
// PrebuildContractCoverage must return it verbatim. The probe cause is
// load-error-shaped, carries an absolute path, and is longer than
// SanitizeCause's 200-rune budget — any re-sanitization would truncate
// or relativize it and fail the exact-equality assertion.
func TestPrebuildContractCoverage_CauseCarriedVerbatim(t *testing.T) {
	cause := "packages.Load: /abs/module/internal/foo/bar.go: " + strings.Repeat("x", 220)
	wantDetails := []taxonomy.SSADegradedPackage{{Package: "example.com/a", Cause: cause}}
	provider := &fakeDetailerProvider{
		degradedPkgs: []string{"example.com/a"},
		details:      wantDetails,
	}
	_, gotDetails, _ := PrebuildContractCoverage(provider, []string{"./..."}, ".")
	if len(gotDetails) != 1 || gotDetails[0].Cause != cause {
		t.Errorf("details[0].Cause = %q (len %d), want the original verbatim (len %d)",
			gotDetails, len(gotDetails), len(cause))
	}
}

// TestPrebuiltContractCoverageProvider_BuildReplay pins the replay
// contract directly: Build serves the pre-built lookup, degraded package
// list, and error verbatim, DegradedDetails serves the pre-built
// details, and AllDegraded serves the pre-built flag.
func TestPrebuiltContractCoverageProvider_BuildReplay(t *testing.T) {
	pre := &PrebuiltContractCoverageProvider{
		CCFunc: func(pkg, function string) (crap.ContractCoverageInfo, bool) {
			return crap.ContractCoverageInfo{Percentage: 42}, true
		},
		DegradedPkgs:       []string{"example.com/a"},
		SSADegradedDetails: []taxonomy.SSADegradedPackage{{Package: "example.com/a", Cause: "boom"}},
		SSAAllDegraded:     true,
	}
	fn, degradedPkgs, err := pre.Build([]string{"ignored"}, "ignored")
	if err != nil {
		t.Fatalf("Build error = %v, want nil", err)
	}
	if info, ok := fn("pkg", "Fn"); !ok || info.Percentage != 42 {
		t.Errorf("Build ccFunc = (%+v, %t), want (Percentage 42, true)", info, ok)
	}
	if len(degradedPkgs) != 1 || degradedPkgs[0] != "example.com/a" {
		t.Errorf("Build degradedPkgs = %v, want [example.com/a]", degradedPkgs)
	}
	if got := pre.DegradedDetails(); len(got) != 1 || got[0].Cause != "boom" {
		t.Errorf("DegradedDetails() = %+v, want one entry with cause boom", got)
	}
	if !pre.AllDegraded() {
		t.Error("AllDegraded() = false, want true (the pre-built flag)")
	}
}

// TestPrebuildContractCoverage_IdempotentOnReplay pins nested consumer
// wiring: prebuilding a prebuilt provider re-serves the same results
// without touching the original provider, so the quality pipeline can
// never double-run.
func TestPrebuildContractCoverage_IdempotentOnReplay(t *testing.T) {
	wantDetails := []taxonomy.SSADegradedPackage{{Package: "example.com/a", Cause: "boom"}}
	provider := &fakeDetailerProvider{
		degradedPkgs: []string{"example.com/a"},
		details:      wantDetails,
		allDegraded:  true,
	}
	replay1, details1, all1 := PrebuildContractCoverage(provider, []string{"./..."}, ".")
	replay2, details2, all2 := PrebuildContractCoverage(replay1, []string{"./..."}, ".")
	if provider.buildCalls != 1 {
		t.Errorf("original provider Build calls = %d, want 1 across both prebuilds", provider.buildCalls)
	}
	if _, ok := replay2.(*PrebuiltContractCoverageProvider); !ok {
		t.Errorf("second prebuild provider type = %T, want *PrebuiltContractCoverageProvider", replay2)
	}
	if len(details1) != 1 || details1[0] != wantDetails[0] {
		t.Errorf("first prebuild details = %+v, want %+v", details1, wantDetails)
	}
	if len(details2) != 1 || details2[0] != wantDetails[0] {
		t.Errorf("second prebuild details = %+v, want %+v", details2, wantDetails)
	}
	if !all1 || !all2 {
		t.Errorf("all-degraded flags = (%t, %t), want (true, true) — the replay re-serves the flag", all1, all2)
	}
}

// TestGoContractCoverageProvider_DegradedDetails pins the DegradedDetailer
// accessor on the production provider: it returns the details Build stashed
// and nil before any Build (the healthy-stash half is pinned by
// TestGoContractCoverageProvider_Build).
func TestGoContractCoverageProvider_DegradedDetails(t *testing.T) {
	p := NewContractCoverageProvider(nil)
	if got := p.DegradedDetails(); got != nil {
		t.Errorf("DegradedDetails() = %+v, want nil before any Build", got)
	}
	want := []taxonomy.SSADegradedPackage{{Package: "example.com/a", Cause: "boom"}}
	p.SSADegradedDetails = want
	if got := p.DegradedDetails(); len(got) != 1 || got[0] != want[0] {
		t.Errorf("DegradedDetails() = %+v, want %+v", got, want)
	}
}

// TestGoContractCoverageProvider_AllDegraded pins the second
// DegradedDetailer accessor on the production provider (spec 041, T025):
// AllDegraded returns the flag Build stashed and false before any Build.
func TestGoContractCoverageProvider_AllDegraded(t *testing.T) {
	p := NewContractCoverageProvider(nil)
	if p.AllDegraded() {
		t.Error("AllDegraded() = true, want false before any Build")
	}
	p.SSAAllDegraded = true
	if !p.AllDegraded() {
		t.Error("AllDegraded() = false, want true after Build stashed the flag")
	}
}
