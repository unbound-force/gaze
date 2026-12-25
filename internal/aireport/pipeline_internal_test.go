package aireport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// fakeSteps returns a pipelineStepFuncs with all four steps returning
// synthetic success results. Individual steps can be overridden after.
func fakeSteps() pipelineStepFuncs {
	return pipelineStepFuncs{
		crapStep: func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
			return &crapStepResult{
				JSON:           json.RawMessage(`{"crap":"ok"}`),
				CRAPload:       intPtr(5),
				GazeCRAPload:   intPtr(3),
				TotalFunctions: 20,
			}, nil
		},
		qualityStep: func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*qualityStepResult, error) {
			return &qualityStepResult{
				JSON:                json.RawMessage(`{"quality":"ok"}`),
				AvgContractCoverage: intPtr(85),
			}, nil
		},
		classifyStep: func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*classifyStepResult, error) {
			return &classifyStepResult{
				JSON:        json.RawMessage(`{"classify":"ok"}`),
				Contractual: 10,
				Ambiguous:   3,
				Incidental:  1,
			}, nil
		},
		docscanStep: func(_ context.Context, _ string, _ string, _ io.Writer) (json.RawMessage, error) {
			return json.RawMessage(`{"documents":[],"api_coverage":null}`), nil
		},
	}
}

func TestRunProductionPipeline_AllStepsSucceed(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	// All sections should be populated.
	if payload.CRAP == nil {
		t.Error("expected non-nil CRAP")
	}
	if payload.Quality == nil {
		t.Error("expected non-nil Quality")
	}
	if payload.Classify == nil {
		t.Error("expected non-nil Classify")
	}
	if payload.Docscan == nil {
		t.Error("expected non-nil Docscan")
	}

	// No errors should be set.
	if payload.Errors.CRAP != nil {
		t.Errorf("expected nil CRAP error, got: %v", *payload.Errors.CRAP)
	}
	if payload.Errors.Quality != nil {
		t.Errorf("expected nil Quality error, got: %v", *payload.Errors.Quality)
	}
	if payload.Errors.Classify != nil {
		t.Errorf("expected nil Classify error, got: %v", *payload.Errors.Classify)
	}
	if payload.Errors.Docscan != nil {
		t.Errorf("expected nil Docscan error, got: %v", *payload.Errors.Docscan)
	}

	// SSA should not be degraded when all steps succeed.
	if payload.Summary.SSADegraded {
		t.Error("expected SSADegraded=false when all steps succeed")
	}
	if len(payload.Summary.SSADegradedPackages) != 0 {
		t.Errorf("expected empty SSADegradedPackages, got %v", payload.Summary.SSADegradedPackages)
	}
	// T026: healthy runs keep the all-degraded flag false and carry no
	// degraded details (contracts/degraded-json.md).
	if payload.Summary.SSAAllDegraded {
		t.Error("expected SSAAllDegraded=false when all steps succeed")
	}
	if len(payload.Summary.SSADegradedDetails) != 0 {
		t.Errorf("expected empty SSADegradedDetails, got %v", payload.Summary.SSADegradedDetails)
	}

	// Classification counts should be propagated from classify step.
	if payload.Summary.Contractual != 10 {
		t.Errorf("expected Contractual=10, got %d", payload.Summary.Contractual)
	}
	if payload.Summary.Ambiguous != 3 {
		t.Errorf("expected Ambiguous=3, got %d", payload.Summary.Ambiguous)
	}
	if payload.Summary.Incidental != 1 {
		t.Errorf("expected Incidental=1, got %d", payload.Summary.Incidental)
	}
}

func TestRunProductionPipeline_CRAPStepSSADegradation(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return &crapStepResult{
			JSON:                json.RawMessage(`{"crap":"ok"}`),
			CRAPload:            intPtr(5),
			GazeCRAPload:        intPtr(3),
			TotalFunctions:      20,
			SSADegradedPackages: []string{"pkg/degraded-from-crap"},
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: "pkg/degraded-from-crap",
				Cause:   "simulated SSA build failure",
			}},
			SSAAllDegraded: true,
		}, nil
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	// SSA degradation from CRAP step should propagate to summary.
	if !payload.Summary.SSADegraded {
		t.Error("expected SSADegraded=true when CRAP step reports degraded packages")
	}
	found := false
	for _, pkg := range payload.Summary.SSADegradedPackages {
		if pkg == "pkg/degraded-from-crap" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected SSADegradedPackages to contain 'pkg/degraded-from-crap', got %v",
			payload.Summary.SSADegradedPackages)
	}
	// T026: the CRAP step's details and all-degraded flag merge onto the
	// payload summary alongside its packages.
	if !payload.Summary.SSAAllDegraded {
		t.Error("expected SSAAllDegraded=true when the CRAP step reports all-degraded")
	}
	detailFound := false
	for _, d := range payload.Summary.SSADegradedDetails {
		if d.Package == "pkg/degraded-from-crap" && d.Cause == "simulated SSA build failure" {
			detailFound = true
		}
	}
	if !detailFound {
		t.Errorf("expected SSADegradedDetails to carry the CRAP step's cause, got %+v",
			payload.Summary.SSADegradedDetails)
	}
}

// TestRunProductionPipeline_AllDegradedBothSteps pins the canonical
// all-degraded merge (T026): both steps derive true, so the payload flag
// is true and both steps' details append alongside their packages.
func TestRunProductionPipeline_AllDegradedBothSteps(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return &crapStepResult{
			JSON:                json.RawMessage(`{"crap":"ok"}`),
			CRAPload:            intPtr(5),
			GazeCRAPload:        intPtr(3),
			TotalFunctions:      20,
			SSADegradedPackages: []string{"pkg/a"},
			SSADegradedDetails:  []taxonomy.SSADegradedPackage{{Package: "pkg/a", Cause: "simulated from crap"}},
			SSAAllDegraded:      true,
		}, nil
	}
	steps.qualityStep = func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*qualityStepResult, error) {
		return &qualityStepResult{
			JSON:                json.RawMessage(`{"quality":"ok"}`),
			AvgContractCoverage: intPtr(85),
			SSADegraded:         true,
			SSADegradedPackages: []string{"pkg/b"},
			SSADegradedDetails:  []taxonomy.SSADegradedPackage{{Package: "pkg/b", Cause: "simulated from quality"}},
			SSAAllDegraded:      true,
		}, nil
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if !payload.Summary.SSAAllDegraded {
		t.Error("expected SSAAllDegraded=true when both steps report all-degraded")
	}
	for _, want := range []string{"pkg/a", "pkg/b"} {
		found := false
		for _, pkg := range payload.Summary.SSADegradedPackages {
			if pkg == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected SSADegradedPackages to contain %q, got %v", want, payload.Summary.SSADegradedPackages)
		}
	}
	for _, want := range []taxonomy.SSADegradedPackage{
		{Package: "pkg/a", Cause: "simulated from crap"},
		{Package: "pkg/b", Cause: "simulated from quality"},
	} {
		found := false
		for _, d := range payload.Summary.SSADegradedDetails {
			if d == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected SSADegradedDetails to contain %+v, got %+v", want, payload.Summary.SSADegradedDetails)
		}
	}
}

// TestRunProductionPipeline_AllDegradedCRAPPriority pins the T026 merge
// rule's direction: when the CRAP section ran, its prebuild's flag stands
// — a quality-only all-degraded view of the post-exclude subset must not
// over-flag the run, because the prebuild attempted a superset and
// observed a healthy package (contracts/all-degraded.md: the flag MUST
// NOT appear when only a subset of packages degraded).
func TestRunProductionPipeline_AllDegradedCRAPPriority(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return &crapStepResult{
			JSON:                json.RawMessage(`{"crap":"ok"}`),
			CRAPload:            intPtr(5),
			GazeCRAPload:        intPtr(3),
			TotalFunctions:      20,
			SSADegradedPackages: []string{"pkg/a"},
			SSAAllDegraded:      false, // partial: the prebuild saw a healthy package
		}, nil
	}
	steps.qualityStep = func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*qualityStepResult, error) {
		return &qualityStepResult{
			JSON:                json.RawMessage(`{"quality":"ok"}`),
			AvgContractCoverage: intPtr(85),
			SSADegraded:         true,
			SSADegradedPackages: []string{"pkg/b"},
			SSAAllDegraded:      true, // quality-only view: all its attempted packages degraded
		}, nil
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if payload.Summary.SSAAllDegraded {
		t.Error("expected SSAAllDegraded=false when the CRAP step's attempted set has a healthy package")
	}
}

// TestRunProductionPipeline_AllDegradedQualityOnly pins the quality-alone
// branch of the T026 merge rule: with the CRAP section not selected, the
// quality step's attempted set is the run's only SSA-degradation view, so
// its derivation becomes the payload flag.
func TestRunProductionPipeline_AllDegradedQualityOnly(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.qualityStep = func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*qualityStepResult, error) {
		return &qualityStepResult{
			JSON:                json.RawMessage(`{"quality":"ok"}`),
			AvgContractCoverage: intPtr(85),
			SSADegraded:         true,
			SSADegradedPackages: []string{"pkg/b"},
			SSADegradedDetails:  []taxonomy.SSADegradedPackage{{Package: "pkg/b", Cause: "simulated from quality"}},
			SSAAllDegraded:      true,
		}, nil
	}

	sections, err := ParseSections([]string{"quality"})
	if err != nil {
		t.Fatalf("ParseSections: %v", err)
	}
	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, sections.Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if payload.CRAP != nil {
		t.Error("expected no CRAP section payload")
	}
	if !payload.Summary.SSAAllDegraded {
		t.Error("expected SSAAllDegraded=true from the quality step alone")
	}
	if len(payload.Summary.SSADegradedDetails) != 1 || payload.Summary.SSADegradedDetails[0].Package != "pkg/b" {
		t.Errorf("expected SSADegradedDetails=[{pkg/b ...}], got %+v", payload.Summary.SSADegradedDetails)
	}
}

// TestRunProductionPipeline_AllDegradedCRAPStepFailed pins the third
// branch of the T026 merge gate: when the CRAP step fails, its
// packages' SSA status is unknown, so a quality-only all-degraded
// view must not set the payload flag — the claim cannot be made and
// the CRAP error callout carries the failure instead
// (contracts/all-degraded.md).
func TestRunProductionPipeline_AllDegradedCRAPStepFailed(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return nil, fmt.Errorf("crap analysis failed")
	}
	steps.qualityStep = func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*qualityStepResult, error) {
		return &qualityStepResult{
			JSON:                json.RawMessage(`{"quality":"ok"}`),
			AvgContractCoverage: intPtr(85),
			SSADegraded:         true,
			SSADegradedPackages: []string{"pkg/b"},
			SSADegradedDetails:  []taxonomy.SSADegradedPackage{{Package: "pkg/b", Cause: "simulated from quality"}},
			SSAAllDegraded:      true, // quality-only view: the failed CRAP step's status is unknown
		}, nil
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("pipeline should not return error on step failure, got: %v", err)
	}
	if payload.Errors.CRAP == nil {
		t.Fatal("expected non-nil CRAP error")
	}
	if payload.Summary.SSAAllDegraded {
		t.Error("expected SSAAllDegraded=false when the CRAP step failed — its packages' SSA status is unknown, so the all-degraded claim cannot be made")
	}
}

func TestRunProductionPipeline_CRAPStepFails(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return nil, fmt.Errorf("crap analysis failed")
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("pipeline should not return error on step failure, got: %v", err)
	}

	// CRAP error captured.
	if payload.Errors.CRAP == nil {
		t.Fatal("expected non-nil CRAP error")
	}
	if payload.CRAP != nil {
		t.Error("expected nil CRAP payload when step failed")
	}

	// Other sections still populated.
	if payload.Quality == nil {
		t.Error("expected non-nil Quality despite CRAP failure")
	}
	if payload.Classify == nil {
		t.Error("expected non-nil Classify despite CRAP failure")
	}
	if payload.Docscan == nil {
		t.Error("expected non-nil Docscan despite CRAP failure")
	}
}

func TestRunProductionPipeline_QualityStepFails(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.qualityStep = func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*qualityStepResult, error) {
		return nil, fmt.Errorf("quality analysis failed")
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("pipeline should not return error on step failure, got: %v", err)
	}

	if payload.Errors.Quality == nil {
		t.Fatal("expected non-nil Quality error")
	}
	if payload.Quality != nil {
		t.Error("expected nil Quality payload when step failed")
	}
	if payload.CRAP == nil {
		t.Error("expected non-nil CRAP despite Quality failure")
	}
}

func TestRunProductionPipeline_ClassifyStepFails(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.classifyStep = func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*classifyStepResult, error) {
		return nil, fmt.Errorf("classify failed")
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("pipeline should not return error on step failure, got: %v", err)
	}

	if payload.Errors.Classify == nil {
		t.Fatal("expected non-nil Classify error")
	}
	if payload.Classify != nil {
		t.Error("expected nil Classify payload when step failed")
	}
	if payload.CRAP == nil {
		t.Error("expected non-nil CRAP despite Classify failure")
	}
	if payload.Docscan == nil {
		t.Error("expected non-nil Docscan despite Classify failure")
	}
}

func TestRunProductionPipeline_DocscanStepFails(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.docscanStep = func(_ context.Context, _ string, _ string, _ io.Writer) (json.RawMessage, error) {
		return nil, fmt.Errorf("docscan failed")
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("pipeline should not return error on step failure, got: %v", err)
	}

	if payload.Errors.Docscan == nil {
		t.Fatal("expected non-nil Docscan error")
	}
	if payload.Docscan != nil {
		t.Error("expected nil Docscan payload when step failed")
	}
	if payload.CRAP == nil {
		t.Error("expected non-nil CRAP despite Docscan failure")
	}
	if payload.Quality == nil {
		t.Error("expected non-nil Quality despite Docscan failure")
	}
}

func TestRunProductionPipeline_MultipleStepsFail(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return nil, fmt.Errorf("crap failed")
	}
	steps.qualityStep = func(_ []string, _ string, _ string, _ io.Writer, _ ...qualityPipelineDeps) (*qualityStepResult, error) {
		return nil, fmt.Errorf("quality failed")
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("pipeline should not return error on step failures, got: %v", err)
	}

	// Both errors captured.
	if payload.Errors.CRAP == nil {
		t.Error("expected non-nil CRAP error")
	}
	if payload.Errors.Quality == nil {
		t.Error("expected non-nil Quality error")
	}

	// Other sections still populated.
	if payload.Classify == nil {
		t.Error("expected non-nil Classify despite CRAP+Quality failures")
	}
	if payload.Docscan == nil {
		t.Error("expected non-nil Docscan despite CRAP+Quality failures")
	}
}

func TestRunProductionPipeline_EmptyPatterns(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()

	// Track whether any step was called.
	called := false
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		called = true
		return nil, nil
	}

	_, err := runProductionPipeline(context.Background(), []string{}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err == nil {
		t.Fatal("expected error for empty patterns")
	}
	if called {
		t.Error("step functions should not be called when patterns are empty")
	}
}

// TestRunProductionPipeline_GazeCRAPloadFlowsThroughPipeline verifies that
// when the crapStep returns a non-zero GazeCRAPload, it propagates to
// payload.Summary.GazeCRAPload. Callback wiring (non-nil callback passed
// to crapStep) is verified by the integration test
// TestSC002_GazeCRAPloadMatchBetweenCrapAndReport in cmd/gaze/main_test.go.
func TestRunProductionPipeline_GazeCRAPloadFlowsThroughPipeline(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()

	// Override crapStep to return a known GazeCRAPload value.
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return &crapStepResult{
			JSON:           json.RawMessage(`{"crap":"ok"}`),
			CRAPload:       intPtr(2),
			GazeCRAPload:   intPtr(7),
			TotalFunctions: 15,
		}, nil
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	if payload.Summary.GazeCRAPload == nil || *payload.Summary.GazeCRAPload != 7 {
		t.Errorf("expected GazeCRAPload 7, got %v", payload.Summary.GazeCRAPload)
	}
}

func TestRunProductionPipeline_SummaryFields(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	if payload.Summary.CRAPload == nil || *payload.Summary.CRAPload != 5 {
		t.Errorf("expected CRAPload 5, got %v", payload.Summary.CRAPload)
	}
	if payload.Summary.GazeCRAPload == nil || *payload.Summary.GazeCRAPload != 3 {
		t.Errorf("expected GazeCRAPload 3, got %v", payload.Summary.GazeCRAPload)
	}
	if payload.Summary.AvgContractCoverage == nil || *payload.Summary.AvgContractCoverage != 85 {
		t.Errorf("expected AvgContractCoverage 85, got %v", payload.Summary.AvgContractCoverage)
	}
}

// TestRunProductionPipeline_CRAPStepFails_CRAPloadIsNil verifies that when
// the CRAP step fails, payload.Summary.CRAPload is nil (not zero). This is
// the pipeline-level regression test for #102: the *int type ensures that
// a failed step produces nil (unavailable) rather than the Go int zero value 0,
// which would silently pass threshold checks.
func TestRunProductionPipeline_CRAPStepFails_CRAPloadIsNil(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, _ bool) (*crapStepResult, error) {
		return nil, fmt.Errorf("crap analysis failed")
	}

	payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("pipeline should not return error on step failure, got: %v", err)
	}

	// CRAPload must be nil (unavailable), not zero.
	if payload.Summary.CRAPload != nil {
		t.Errorf("expected CRAPload=nil when CRAP step failed, got %d", *payload.Summary.CRAPload)
	}
	// GazeCRAPload must also be nil (same step).
	if payload.Summary.GazeCRAPload != nil {
		t.Errorf("expected GazeCRAPload=nil when CRAP step failed, got %d", *payload.Summary.GazeCRAPload)
	}
	// AvgContractCoverage should be populated (quality step succeeded).
	if payload.Summary.AvgContractCoverage == nil {
		t.Error("expected AvgContractCoverage to be populated (quality step succeeded)")
	}
}

// TestRunProductionPipeline_TestShortThreadsToStep verifies that the
// testShort parameter flows through runProductionPipeline to the crapStep
// function. This ensures --test-short on the report command reaches the
// line coverage provider.
func TestRunProductionPipeline_TestShortThreadsToStep(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()

	// Capture the short parameter passed to crapStep.
	var capturedShort bool
	steps.crapStep = func(_ []string, _ string, _ string, _ string, _ io.Writer, _ crap.ContractCoverageProvider, short bool) (*crapStepResult, error) {
		capturedShort = short
		return &crapStepResult{
			JSON:           json.RawMessage(`{"crap":"ok"}`),
			CRAPload:       intPtr(1),
			GazeCRAPload:   intPtr(0),
			TotalFunctions: 5,
		}, nil
	}

	// Pass testShort=true and verify it reaches the step.
	_, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", true, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if !capturedShort {
		t.Error("expected testShort=true to be passed to crapStep, got false")
	}

	// Pass testShort=false and verify it reaches the step.
	capturedShort = true // reset to non-default
	_, err = runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps())
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if capturedShort {
		t.Error("expected testShort=false to be passed to crapStep, got true")
	}
}

// TestResolveModulePackages_EmptyDir verifies that resolveModulePackages
// with an empty moduleDir uses the current working directory and
// successfully loads module packages (when run from a Go module root).
func TestResolveModulePackages_EmptyDir(t *testing.T) {
	pkgs := resolveModulePackages("")
	// When run from the gaze module root, this should return packages.
	// In CI, the working directory is the repo root.
	if pkgs == nil {
		t.Skip("not running from a Go module root — skipping")
	}
	if len(pkgs) == 0 {
		t.Error("expected non-empty package list from module root")
	}
}

// TestResolveModulePackages_InvalidDir verifies that resolveModulePackages
// returns nil for a directory that is not a Go module.
func TestResolveModulePackages_InvalidDir(t *testing.T) {
	pkgs := resolveModulePackages(t.TempDir())
	if pkgs != nil {
		t.Errorf("expected nil for non-module directory, got %d packages", len(pkgs))
	}
}

type ctxKey struct{}

// TestRunProductionPipeline_ContextForwardedToDocscanStep verifies that the
// caller-provided context is forwarded to the docscan step.
func TestRunProductionPipeline_ContextForwardedToDocscanStep(t *testing.T) {
	var stderr bytes.Buffer
	steps := fakeSteps()

	var captured context.Context
	steps.docscanStep = func(ctx context.Context, _ string, _ string, _ io.Writer) (json.RawMessage, error) {
		captured = ctx
		return json.RawMessage(`{"documents":[],"api_coverage":null}`), nil
	}

	ctx := context.WithValue(context.Background(), ctxKey{}, "value")
	if _, err := runProductionPipeline(ctx, []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, AllSections().Steps()); err != nil {
		t.Fatalf("runProductionPipeline: %v", err)
	}

	if captured == nil {
		t.Fatal("docscan step did not receive a context")
	}
	if got := captured.Value(ctxKey{}); got != "value" {
		t.Errorf("docscan step context value = %v, want %q", got, "value")
	}
}

// TestRunProductionPipeline_SectionSelection verifies that only the steps a
// section selection requires are invoked and that unselected steps leave both
// their payload field and their error entry nil.
func TestRunProductionPipeline_SectionSelection(t *testing.T) {
	cases := []struct {
		name      string
		sections  []string
		wantCrap  bool
		wantQual  bool
		wantClass bool
		wantDoc   bool
	}{
		{name: "crap", sections: []string{"crap"}, wantCrap: true},
		{name: "quality", sections: []string{"quality"}, wantQual: true},
		{name: "classification", sections: []string{"classification"}, wantClass: true},
		{name: "health", sections: []string{"health"}, wantCrap: true, wantQual: true, wantDoc: true},
		{name: "all", sections: []string{"crap", "quality", "classification", "health"},
			wantCrap: true, wantQual: true, wantClass: true, wantDoc: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sections, err := ParseSections(tc.sections)
			if err != nil {
				t.Fatalf("ParseSections: %v", err)
			}

			calls := make(map[string]int)
			steps := fakeSteps()
			crapStep := steps.crapStep
			qualityStep := steps.qualityStep
			classifyStep := steps.classifyStep
			docscanStep := steps.docscanStep

			steps.crapStep = func(p []string, m, cfg, c string, w io.Writer, cc crap.ContractCoverageProvider, s bool) (*crapStepResult, error) {
				calls["crap"]++
				return crapStep(p, m, cfg, c, w, cc, s)
			}
			steps.qualityStep = func(p []string, m, cfg string, w io.Writer, d ...qualityPipelineDeps) (*qualityStepResult, error) {
				calls["quality"]++
				return qualityStep(p, m, cfg, w, d...)
			}
			steps.classifyStep = func(p []string, m, cfg string, w io.Writer, d ...qualityPipelineDeps) (*classifyStepResult, error) {
				calls["classification"]++
				return classifyStep(p, m, cfg, w, d...)
			}
			steps.docscanStep = func(ctx context.Context, m, cfg string, w io.Writer) (json.RawMessage, error) {
				calls["docscan"]++
				return docscanStep(ctx, m, cfg, w)
			}

			var stderr bytes.Buffer
			payload, err := runProductionPipeline(context.Background(), []string{"./..."}, "/tmp", "/tmp", "", false, &stderr, steps, sectionSteps(sections))
			if err != nil {
				t.Fatalf("runProductionPipeline: %v", err)
			}

			want := map[string]bool{
				"crap":           tc.wantCrap,
				"quality":        tc.wantQual,
				"classification": tc.wantClass,
				"docscan":        tc.wantDoc,
			}
			for step, expected := range want {
				got := calls[step]
				if expected && got != 1 {
					t.Errorf("%s step calls = %d, want 1", step, got)
				}
				if !expected && got != 0 {
					t.Errorf("%s step calls = %d, want 0", step, got)
				}
			}

			assertUnselectedNil(t, "CRAP", payload.CRAP, payload.Errors.CRAP, tc.wantCrap)
			assertUnselectedNil(t, "Quality", payload.Quality, payload.Errors.Quality, tc.wantQual)
			assertUnselectedNil(t, "Classify", payload.Classify, payload.Errors.Classify, tc.wantClass)
			assertUnselectedNil(t, "Docscan", payload.Docscan, payload.Errors.Docscan, tc.wantDoc)
		})
	}
}

// assertUnselectedNil fails when an unselected step left a payload field or an
// error entry populated.
func assertUnselectedNil(t *testing.T, name string, field json.RawMessage, errField *string, selected bool) {
	t.Helper()

	if selected {
		return
	}
	if field != nil {
		t.Errorf("%s field is populated although the step was not selected", name)
	}
	if errField != nil {
		t.Errorf("%s error entry is set although the step was not selected: %q", name, *errField)
	}
}
