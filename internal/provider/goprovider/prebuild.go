// prebuild.go provides the Options-path handoff for SSA-degradation
// details (spec 041, R4): the crap.ContractCoverageProvider interface
// cannot carry cause-bearing details, so consumers pre-run Build once,
// read the details the provider stashes, set them on
// crap.Options.SSADegradedDetails before crap.Analyze, and hand Analyze
// a replay provider so the quality pipeline still runs exactly once.

package goprovider

import (
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// DegradedDetailer is the optional-capability interface for
// contract-coverage providers that record per-package SSA degradation
// details during Build. Consumers type-assert a
// crap.ContractCoverageProvider to DegradedDetailer to surface causes
// alongside degraded package names without changing the provider
// interface itself (spec 041, R4).
type DegradedDetailer interface {
	// DegradedDetails returns the details stashed by the most recent
	// Build call, index-aligned with the degraded package list that
	// Build returned; nil when no package degraded.
	DegradedDetails() []taxonomy.SSADegradedPackage
}

// DegradedDetails returns the SSA-degradation details stashed by the
// most recent Build call (nil on a healthy build). It implements
// DegradedDetailer.
func (p *GoContractCoverageProvider) DegradedDetails() []taxonomy.SSADegradedPackage {
	return p.SSADegradedDetails
}

// PrebuiltContractCoverageProvider replays a contract-coverage Build that
// already ran, so crap.Analyze consumes the same results without
// re-running the quality pipeline. Produced by PrebuildContractCoverage.
type PrebuiltContractCoverageProvider struct {
	// CCFunc is the contract coverage lookup the original Build produced.
	CCFunc func(pkg, function string) (crap.ContractCoverageInfo, bool)

	// DegradedPkgs is the degraded package list the original Build returned.
	DegradedPkgs []string

	// SSADegradedDetails is the cause-bearing, index-aligned companion of
	// DegradedPkgs: entry i pairs DegradedPkgs[i] with the sanitized cause
	// quality.Assess captured at degradation; nil when no package degraded.
	SSADegradedDetails []taxonomy.SSADegradedPackage

	// Err is the error the original Build returned, preserved so that
	// Analyze's Build-error path (warn, no GazeCRAP) behaves exactly as if
	// the original provider had been called.
	Err error
}

// Ensure PrebuiltContractCoverageProvider satisfies
// crap.ContractCoverageProvider.
var _ crap.ContractCoverageProvider = (*PrebuiltContractCoverageProvider)(nil)

// Build returns the pre-built contract coverage data verbatim.
func (p *PrebuiltContractCoverageProvider) Build(_ []string, _ string) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, error) {
	return p.CCFunc, p.DegradedPkgs, p.Err
}

// DegradedDetails returns the pre-built details, implementing
// DegradedDetailer so a prebuilt provider stays prebuildable (nested
// consumer wiring cannot double-run the quality pipeline).
func (p *PrebuiltContractCoverageProvider) DegradedDetails() []taxonomy.SSADegradedPackage {
	return p.SSADegradedDetails
}

// PrebuildContractCoverage runs provider.Build once ahead of
// crap.Analyze and returns a replay provider alongside the SSA
// degradation details the build stashed (spec 041, R4 Options path: the
// details must reach crap.Options.SSADegradedDetails before Analyze
// copies them into its Summary).
//
// A nil provider, or one that does not implement DegradedDetailer
// (mocks, test fakes), passes through untouched with nil details and its
// Build is NOT called — Analyze's own Build invocation is unchanged. For
// a DegradedDetailer, Build runs exactly once here, and the returned
// replay provider serves Analyze's Build call with the same lookup
// function, degraded package list, and error, so the quality pipeline
// executes exactly once per Analyze. The stashed details are returned
// verbatim, never re-sanitized (single-sanitization rule,
// contracts/cause-format.md).
func PrebuildContractCoverage(
	provider crap.ContractCoverageProvider,
	patterns []string,
	moduleDir string,
) (crap.ContractCoverageProvider, []taxonomy.SSADegradedPackage) {
	detailer, ok := provider.(DegradedDetailer)
	if !ok {
		return provider, nil
	}
	ccFunc, degradedPkgs, err := provider.Build(patterns, moduleDir)
	details := detailer.DegradedDetails()
	return &PrebuiltContractCoverageProvider{
		CCFunc:             ccFunc,
		DegradedPkgs:       degradedPkgs,
		SSADegradedDetails: details,
		Err:                err,
	}, details
}
