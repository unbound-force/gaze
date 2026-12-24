package main

// Hermetic integration tests for `gaze quality --analysis-root` (task 4.3,
// design D8; openspec/changes/analysis-root-argument). Quality takes no
// --coverprofile input — its metrics are computed from the module's own
// tests through the real pipeline — so the task's pre-generated-profile
// seam does not apply and the full-pipeline tests use the parenthetical
// escape: a testing.Short()-guarded real run (TC-011), matching the
// goprovider-level precedent in
// internal/provider/goprovider/analysis_root_test.go. The scenarios:
//
//   - AR-FR-002: from a scratch invocation directory, the run analyzes
//     the root module's tests — the report's test location, target
//     location, and contract coverage all come from the root's tree —
//     and the invocation directory never leaks into the output.
//   - AR-FR-003: report paths identify the root's tree exactly as they
//     do with the flag omitted (quality's JSON has always carried
//     token.Position paths), pinned as byte-identity in the
//     equivalence test below.
//   - AR-FR-004: the root's .gaze.yaml is discovered and applied —
//     its thresholds (the validated values appear verbatim in the
//     error) and its exclude list — while a config in the invocation
//     directory is never consulted.
//   - AR-FR-001: a symlinked root produces the canonical report.
//   - Acceptance criterion 1: `--analysis-root <cwd-derived module
//     root>` output is byte-identical to the flag omitted.
//   - AR-FR-006: the external analyzer's initialize params carry
//     root_path equal to the resolved root.
//
// The seam-level behaviors (pre-flight error matrix, omitted-flag
// wiring, pattern-resolution seeding, cobra threading) live in
// analysis_root_test.go; the fixture module (writeAnalysisRootModule)
// and canonicalOf are shared with crap_analysis_root_test.go.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// analysisRootQualityJSON mirrors the quality command's JSON envelope
// (internal/quality.qualityOutput) for parsing test output.
type analysisRootQualityJSON struct {
	Reports []taxonomy.QualityReport `json:"quality_reports"`
	Summary *taxonomy.PackageSummary `json:"quality_summary"`
}

// parseAnalysisRootQualityJSON unmarshals the quality JSON envelope,
// failing the test on malformed output.
func parseAnalysisRootQualityJSON(t *testing.T, out string) analysisRootQualityJSON {
	t.Helper()
	var parsed analysisRootQualityJSON
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("parsing quality JSON: %v\noutput:\n%s", err, out)
	}
	return parsed
}

// normalizeAnalysisRootQualityJSON strips the run-relative fields the
// equivalence contract does not hold byte-identical: every report's
// metadata carries the run's timestamp and duration (serialized as
// timestamp / duration_ms), which unmarshal drops via their json:"-"
// tags — so re-marshaling the parsed envelope yields exactly the
// deterministic core the byte-identity test compares.
func normalizeAnalysisRootQualityJSON(t *testing.T, out string) string {
	t.Helper()
	parsed := parseAnalysisRootQualityJSON(t, out)
	normalized, err := json.Marshal(parsed)
	if err != nil {
		t.Fatalf("re-marshaling normalized quality JSON: %v", err)
	}
	return string(normalized)
}

// TestRunQuality_AnalysisRootFullPipelineFromScratchCwd pins the
// AR-FR-002 discovery list through the production quality pipeline:
// from a scratch invocation directory with no Go source, a run with
// `--analysis-root <root>` analyzes the root module's tests — the
// test package loads from the root (test_location), the side-effect
// analysis targets the root's source (target_function), and contract
// coverage reflects the root module's own tests (TestDoWork asserts
// DoWork's return value directly, so the single contractual effect is
// covered) — while nothing from the invocation directory appears in
// the output. Guarded by testing.Short because the pipeline builds
// SSA (TC-011); the task's pre-generated-coverprofile seam does not
// exist for quality, which computes its metrics from the module's
// tests rather than a coverage profile.
func TestRunQuality_AnalysisRootFullPipelineFromScratchCwd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: full quality pipeline (SSA build) in -short mode")
	}
	root := writeAnalysisRootModule(t)
	wantRoot := canonicalOf(t, root)

	scratch := t.TempDir()
	t.Chdir(scratch)

	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:        []string{"./..."},
		format:          "json",
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err != nil {
		t.Fatalf("runQuality returned error: %v\nstderr:\n%s", err, stderr.String())
	}

	parsed := parseAnalysisRootQualityJSON(t, stdout.String())
	if len(parsed.Reports) != 1 {
		t.Fatalf("reports = %d, want exactly TestDoWork; reports: %+v",
			len(parsed.Reports), parsed.Reports)
	}
	report := parsed.Reports[0]
	if report.TestFunction != "TestDoWork" {
		t.Errorf("test_function = %q, want TestDoWork", report.TestFunction)
	}
	// AR-FR-002: the test package loaded from the root's tree —
	// quality renders token.Position paths exactly as with the flag
	// omitted, so the location names the root's work_test.go, never a
	// file under the invocation directory.
	if want := filepath.Join(wantRoot, "pkg", "work_test.go") + ":5"; report.TestLocation != want {
		t.Errorf("test_location = %q, want the root's test file %q", report.TestLocation, want)
	}
	if report.TargetFunction.Package != "example.com/root/pkg" {
		t.Errorf("target package = %q, want the root module's import path %q",
			report.TargetFunction.Package, "example.com/root/pkg")
	}
	if report.TargetFunction.Function != "DoWork" {
		t.Errorf("target function = %q, want DoWork", report.TargetFunction.Function)
	}
	if want := filepath.Join(wantRoot, "pkg", "work.go") + ":4:1"; report.TargetFunction.Location != want {
		t.Errorf("target location = %q, want the root's source %q",
			report.TargetFunction.Location, want)
	}
	// Contract coverage reflects the root module's tests: TestDoWork
	// asserts DoWork's single contractual effect (ReturnValue)
	// directly.
	cc := report.ContractCoverage
	if cc.Percentage != 100 {
		t.Errorf("contract coverage = %g, want 100 (TestDoWork asserts the return value directly)",
			cc.Percentage)
	}
	if cc.CoveredCount != 1 || cc.TotalContractual != 1 {
		t.Errorf("covered/total contractual = %d/%d, want 1/1", cc.CoveredCount, cc.TotalContractual)
	}
	if parsed.Summary == nil {
		t.Fatal("quality_summary is missing")
	}
	if parsed.Summary.TotalTests != 1 {
		t.Errorf("summary total_tests = %d, want 1", parsed.Summary.TotalTests)
	}
	if parsed.Summary.AverageContractCoverage != 100 {
		t.Errorf("summary average_contract_coverage = %g, want 100",
			parsed.Summary.AverageContractCoverage)
	}
	if parsed.Summary.SSADegraded {
		t.Error("summary ssa_degraded = true, want false (the root's SSA built cleanly)")
	}
	// The invocation directory never leaks into the output.
	if strings.Contains(stdout.String(), scratch) {
		t.Errorf("report leaks the invocation directory %q", scratch)
	}
}

// TestRunQuality_AnalysisRootConfigDiscoveredAtRoot pins AR-FR-004
// "config is discovered at the root" with the .gaze.yaml knob the
// quality command actually applies: the classification thresholds.
// The root's config carries incoherent thresholds (contractual 40 <=
// incidental 50), which config.Load rejects — and the rejection
// embeds the loaded values verbatim, so the error doubles as proof
// that the ROOT's thresholds were applied. The poison config in the
// invocation directory carries different incoherent values (10/20):
// a run that consulted it would fail with those numbers instead, and
// one that consulted no config at all would proceed into the quality
// pipeline rather than fail at config load.
func TestRunQuality_AnalysisRootConfigDiscoveredAtRoot(t *testing.T) {
	root := writeAnalysisRootModule(t)
	if err := os.WriteFile(filepath.Join(root, ".gaze.yaml"),
		[]byte("classification:\n  thresholds:\n    contractual: 40\n    incidental: 50\n"), 0o644); err != nil {
		t.Fatalf("writing root .gaze.yaml: %v", err)
	}

	scratch := t.TempDir()
	t.Chdir(scratch)
	if err := os.WriteFile(filepath.Join(scratch, ".gaze.yaml"),
		[]byte("classification:\n  thresholds:\n    contractual: 10\n    incidental: 20\n"), 0o644); err != nil {
		t.Fatalf("writing scratch .gaze.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:        []string{"./..."},
		format:          "json",
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err == nil {
		t.Fatal("expected the incoherent-threshold config error, got nil")
	}
	if !strings.Contains(err.Error(), "loading config:") {
		t.Errorf("error must come through the quality path's config load: %s", err)
	}
	// The root's values, verbatim — the threshold-applied pin.
	want := "classification.thresholds.contractual (40) must be greater than incidental (50)"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error must carry the root config's thresholds verbatim, want %q: %s", want, err)
	}
	// The invocation directory's decoy values must never appear.
	if strings.Contains(err.Error(), "(10)") || strings.Contains(err.Error(), "(20)") {
		t.Errorf("error must carry the root's thresholds, not the invocation dir decoy's: %s", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the config failure, got %q", stdout.String())
	}
}

// TestRunQuality_AnalysisRootExcludeAppliedFromRoot pins AR-FR-004
// through the second .gaze.yaml knob the quality path applies: the
// analyzer-wide exclude list, resolved against the root. The root's
// config excludes every fixture file, so ExcludePackages drops the
// only package and the run fails at the no-packages-left gate — an
// outcome reachable only when the ROOT's exclude was applied. The
// invocation directory carries a decoy config whose exclude matches
// nothing: a run that consulted it (or no config at all) would
// proceed into the quality pipeline instead of failing here.
func TestRunQuality_AnalysisRootExcludeAppliedFromRoot(t *testing.T) {
	root := writeAnalysisRootModule(t)
	if err := os.WriteFile(filepath.Join(root, ".gaze.yaml"),
		[]byte("exclude:\n  - pkg/**\n"), 0o644); err != nil {
		t.Fatalf("writing root .gaze.yaml: %v", err)
	}

	scratch := t.TempDir()
	t.Chdir(scratch)
	if err := os.WriteFile(filepath.Join(scratch, ".gaze.yaml"),
		[]byte("exclude:\n  - nomatch/**\n"), 0o644); err != nil {
		t.Fatalf("writing scratch .gaze.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:        []string{"./..."},
		format:          "json",
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err == nil {
		t.Fatal("expected the no-packages-left error, got nil")
	}
	if !strings.Contains(err.Error(), "no packages left for patterns") {
		t.Errorf("error must be the exclude gate: %s", err)
	}
	if !strings.Contains(err.Error(), "after applying exclude") {
		t.Errorf("error must name the exclude application: %s", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the failure, got %q", stdout.String())
	}
}

// TestRunQuality_AnalysisRootByteIdentity pins acceptance criterion 1
// as an executable contract, plus the scratch-cwd and symlinked-root
// equivalences: four runs of the same analysis must produce identical
// report bytes —
//
//	A. from inside the module, flag omitted (today's behavior);
//	B. from inside the module, --analysis-root <module root> (the
//	   acceptance criterion: explicit root == omitted when the root
//	   is the cwd-derived module root);
//	C. from a scratch invocation dir, --analysis-root <module root>
//	   (the review-worktree form);
//	D. from the scratch dir, --analysis-root <symlink alias>
//	   (AR-FR-001: the canonicalized root produces the canonical
//	   report).
//
// Quality's JSON envelope carries two run-relative fields — each
// report's metadata.timestamp and metadata.duration_ms — so the
// comparison runs on the parsed-and-re-marshaled envelope: unmarshal
// drops those fields (json:"-" tags), leaving exactly the
// deterministic core the design holds identical. Everything else —
// report content, ordering, summary aggregates — must match
// byte-for-byte. Guarded by testing.Short because each run builds
// SSA (TC-011).
func TestRunQuality_AnalysisRootByteIdentity(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: full quality pipeline (SSA build) in -short mode")
	}
	root := writeAnalysisRootModule(t)

	scratch := t.TempDir()
	alias := filepath.Join(scratch, "root-alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatalf("creating root symlink: %v", err)
	}

	run := func(cwd, analysisRoot string, set bool) string {
		t.Helper()
		t.Chdir(cwd)
		var stdout, stderr bytes.Buffer
		err := runQuality(qualityParams{
			patterns:        []string{"./..."},
			format:          "json",
			analysisRoot:    analysisRoot,
			analysisRootSet: set,
			stdout:          &stdout,
			stderr:          &stderr,
		})
		if err != nil {
			t.Fatalf("runQuality(cwd %q, root %q, set %v) returned error: %v\nstderr:\n%s",
				cwd, analysisRoot, set, err, stderr.String())
		}
		return normalizeAnalysisRootQualityJSON(t, stdout.String())
	}

	// A: today's behavior — flag omitted, run from inside the module.
	omitted := run(root, "", false)
	if !strings.Contains(omitted, "DoWork") {
		t.Fatalf("test bug: reference run does not report DoWork:\n%s", omitted)
	}

	// B: acceptance criterion 1 — the explicit root equals the omitted
	// flag when it names the cwd-derived module root.
	explicit := run(root, root, true)
	if explicit != omitted {
		t.Errorf("--analysis-root <cwd-derived module root> output differs from the flag omitted:\n"+
			"--- omitted ---\n%s\n--- explicit ---\n%s", omitted, explicit)
	}

	// C: the scratch-cwd form — the same report from outside the module.
	fromScratch := run(scratch, root, true)
	if fromScratch != omitted {
		t.Errorf("scratch-cwd run output differs from the in-module run:\n"+
			"--- in-module ---\n%s\n--- scratch ---\n%s", omitted, fromScratch)
	}

	// D: AR-FR-001 — a symlinked root produces the canonical report.
	viaSymlink := run(scratch, alias, true)
	if viaSymlink != omitted {
		t.Errorf("symlinked-root output differs from the direct-root run:\n"+
			"--- direct ---\n%s\n--- symlink ---\n%s", omitted, viaSymlink)
	}
}

// TestRunQuality_AnalysisRootExternalAnalyzerReceivesRootPath pins
// AR-FR-006 end to end: with --analysis-root <root> and an external
// analyzer, the analyzer process receives root_path equal to the
// resolved (canonicalized) root in its initialize params — not the
// invocation directory — and the quality report is built from the
// analyzer's test-mapping data. The fake analyzer writes its raw
// initialize params to stderr under --echo-init-params, but the
// protocol client captures that stream in an internal buffer only
// readable after cmd.Wait() — not observable from the command layer —
// so the analyzer is wrapped in a shell script that redirects its
// stderr to a log file the test reads. Tier-1 discovery
// (--analyzer <path>) passes the script through as the binary with
// args ["--stdio"], which the wrapper forwards alongside
// --echo-init-params. Runs unguarded: the fake analyzer is a stub
// subprocess and no SSA or nested `go test` is involved (TC-011).
func TestRunQuality_AnalysisRootExternalAnalyzerReceivesRootPath(t *testing.T) {
	// The root models a non-Go project: the external quality path
	// imposes no Go-module requirement (the resolveReportModuleDir
	// contract the external branch shares).
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "math_utils"), 0o755); err != nil {
		t.Fatalf("creating math_utils dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "math_utils", "ops.py"),
		[]byte("def multiply(a, b):\n    return a * b\n"), 0o644); err != nil {
		t.Fatalf("writing ops.py: %v", err)
	}
	wantRoot := canonicalOf(t, root)

	scratch := t.TempDir()
	t.Chdir(scratch)

	echoLog := filepath.Join(scratch, "echoed-init-params.log")
	wrapper := filepath.Join(scratch, "echo-init-params.sh")
	script := fmt.Sprintf("#!/bin/sh\nexec %q --echo-init-params \"$@\" 2>>%q\n", fakeBinaryPath, echoLog)
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatalf("writing analyzer wrapper script: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:        []string{"./..."},
		format:          "json",
		analyzerFlag:    wrapper,
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err != nil {
		t.Fatalf("runQuality returned error: %v\nstderr:\n%s", err, stderr.String())
	}

	echoed, readErr := os.ReadFile(echoLog)
	if readErr != nil {
		t.Fatalf("reading echoed init params: %v", readErr)
	}
	if !strings.Contains(string(echoed), "fake_analyzer init params:") {
		t.Fatalf("analyzer did not echo its init params, log contains: %q", string(echoed))
	}
	// AR-FR-006: root_path equals the resolved root, never the
	// invocation directory.
	wantRootPath := fmt.Sprintf("%q:%q", "root_path", wantRoot)
	if !strings.Contains(string(echoed), wantRootPath) {
		t.Errorf("echoed initialize params must carry %s, got: %s", wantRootPath, string(echoed))
	}

	// The external quality flow completed against the root: the
	// report is built from the analyzer's test-mapping data.
	parsed := parseAnalysisRootQualityJSON(t, stdout.String())
	if len(parsed.Reports) != 4 {
		t.Errorf("reports = %d, want 4 (the fake analyzer's test_mapping fixtures): %+v",
			len(parsed.Reports), parsed.Reports)
	}
	var sawMathUtils bool
	for _, r := range parsed.Reports {
		if r.TargetFunction.Package == "math_utils" {
			sawMathUtils = true
			break
		}
	}
	if !sawMathUtils {
		t.Errorf("no report targets the math_utils package, reports: %+v", parsed.Reports)
	}
	if parsed.Summary == nil || parsed.Summary.TotalTests != 4 {
		t.Errorf("summary total_tests = %+v, want 4", parsed.Summary)
	}
}
