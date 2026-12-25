package main

// Integration tests for `gaze report --analysis-root` (task 5.2, design
// D8; openspec/changes/analysis-root-argument). Each test runs the real
// runReport production path — aireport.Run with the production pipeline,
// no analyzeFunc or runnerFunc stub — from a scratch invocation directory
// (t.Chdir) with a complete Go module in a separate t.TempDir, using a
// hand-written coverage profile so the CRAP step never spawns a nested
// `go test` (TC-011). The scenarios pin that report discovery follows the
// resolved root end to end:
//
//   - AR-FR-002 / acceptance criterion 3: the rendered markdown names
//     the root module's functions with root-relative paths, and the
//     header metadata's module path comes from the root's go.mod.
//   - Acceptance criterion 1: `--analysis-root <cwd-derived module
//     root>` output is byte-identical to the flag omitted, from inside
//     the module, from a scratch invocation dir, and through a symlink
//     alias (AR-FR-001).
//   - AR-FR-005 / design D1: `--coverprofile` still resolves from the
//     invocation directory while `--analysis-root` moves source
//     discovery.
//   - AR-FR-004 (renamed by analysis-root-config-from-invocation-dir):
//     the pipeline steps read .gaze.yaml from the invocation directory
//     — an invocation-dir exclude list drops root-module files from
//     the CRAP step — while a config at the root is never consulted.
//
// The report command cannot avoid the SSA build: runCRAPInto always wires
// the production GoContractCoverageProvider, so every run that selects
// the CRAP section prebuilds contract coverage through the real quality
// pipeline. These tests are therefore guarded by testing.Short per
// TC-011, matching TestRunCrap_AnalysisRootFullPipelineFromScratchCwd
// and TestRunQuality_AnalysisRootFullPipelineFromScratchCwd. The one
// exception is the external-analyzer twin: the external path builds no
// SSA, so TestRunReport_AnalysisRootExternalAnalyzerConfigFromInvocationDir
// runs unguarded like its crap/quality external siblings.
//
// The invalid-root pre-flight matrix is not duplicated here:
// TestRunReport_AnalysisRootPreFlightFailures (analysis_root_test.go)
// pins every failure mode at the runReport seam — the error names and
// quoting, the runner never firing, and nothing reaching stdout or
// stderr. The pre-flight error fires before the runner is constructed,
// so a production-pipeline run adds no observable behavior beyond that
// seam's assertions.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// reportAnalysisRootNow stamps every test run's metadata with one fixed
// clock, so the rendered Date header is deterministic — pinned to a
// date no test machine will coincidentally report — and byte-identity
// across runs holds without normalizing the header.
func reportAnalysisRootNow() time.Time {
	return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
}

// TestRunReport_AnalysisRootFullPipelineFromScratchCwd pins AR-FR-002's
// full discovery list through the production report pipeline: a
// `--format=markdown` run from a scratch invocation dir with
// `--analysis-root <root>` and a pre-generated coverprofile at the
// invocation dir renders the deterministic report (markdown needs no AI
// adapter), and every discovery step follows the root — the header's
// module path comes from the root's go.mod, the worst-CRAP table reports
// the root's functions with root-relative locations, the coverage
// numbers reflect the invocation-dir profile, and the quality section
// carries real contract coverage from the root's own tests. AR-FR-003:
// no absolute path — root or invocation dir — leaks into the report.
// The config/baseline exception (AR-FR-004, design D3 of
// analysis-root-config-from-invocation-dir) applies: the fixture plants
// no .gaze.yaml, so the pipeline's config read anchors on the scratch
// invocation dir and finds defaults — with a root-side config present,
// that read must keep ignoring it (pinned by
// TestRunReport_AnalysisRootConfigFromInvocationDir). Guarded by
// testing.Short because the pipeline builds SSA (TC-011).
func TestRunReport_AnalysisRootFullPipelineFromScratchCwd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: full report pipeline (SSA build) in -short mode")
	}
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	root := writeAnalysisRootModule(t)
	wantRoot := canonicalOf(t, root)

	// The scratch invocation directory has no Go source: nothing here
	// can satisfy the analysis, so any reported function proves
	// discovery followed the root.
	scratch := t.TempDir()
	t.Chdir(scratch)
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:        []string{"./..."},
		format:          "markdown",
		analysisRoot:    root,
		analysisRootSet: true,
		coverProfile:    "coverage.out",
		now:             reportAnalysisRootNow,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err != nil {
		t.Fatalf("runReport returned error: %v\nstderr:\n%s", err, stderr.String())
	}
	out := stdout.String()

	// The header's module path comes from the root's go.mod — never the
	// invocation directory — and the pinned clock stamps the date.
	if !strings.Contains(out, "Project: example.com/root") {
		t.Errorf("header module path missing the root's go.mod module path %q:\n%s",
			"example.com/root", out)
	}
	if !strings.Contains(out, "Date: 2026-01-15") {
		t.Errorf("header date missing the pinned clock value %q:\n%s", "2026-01-15", out)
	}

	// The worst-CRAP table reports the root's functions with
	// root-relative locations (acceptance criterion 3). DoWork's row
	// also proves the coverage join consumed the invocation-dir profile:
	// complexity 3 at 100% line coverage is CRAP 3.0.
	if !strings.Contains(out, "| `DoWork` | 3.0 | 3 | 100.0%") {
		t.Errorf("worst-CRAP table missing DoWork at CRAP 3.0 with 100.0%% coverage:\n%s", out)
	}
	if !strings.Contains(out, "pkg/work.go:4") {
		t.Errorf("report missing root-relative DoWork location %q:\n%s", "pkg/work.go:4", out)
	}
	if !strings.Contains(out, "| `LegacyHelper` | 2.0 | 1 | 0.0%") {
		t.Errorf("worst-CRAP table missing LegacyHelper at CRAP 2.0 with 0.0%% coverage:\n%s", out)
	}
	if !strings.Contains(out, "pkg/legacy.go:4") {
		t.Errorf("report missing root-relative LegacyHelper location %q:\n%s", "pkg/legacy.go:4", out)
	}

	// The quality section carries real contract coverage from the root's
	// own tests: TestDoWork asserts DoWork's return value directly, so
	// contract coverage is 100% with no gaps. Its presence proves the
	// quality step ran against the root's test package, not the
	// invocation dir (which has none).
	if !strings.Contains(out, "| `TestDoWork` | `DoWork` | 100.0% | 0 |") {
		t.Errorf("quality table missing TestDoWork targeting DoWork at 100.0%% contract coverage:\n%s", out)
	}

	// The prebuilt contract coverage also feeds the CRAP step's GazeCRAP
	// quadrant counts: DoWork (complexity 3 < threshold 15, contract
	// coverage 100%) is Q1 Safe; LegacyHelper has no contract data and
	// no quadrant.
	if !strings.Contains(out, "| 🟢 Q1 — Safe | 1 |") {
		t.Errorf("quadrant table missing the Q1 Safe count for DoWork:\n%s", out)
	}

	// AR-FR-003: no absolute root path may leak into the report —
	// neither the canonical form nor the raw t.TempDir spelling — and
	// the invocation directory must not appear either.
	for _, leaked := range []string{wantRoot, root, scratch} {
		if strings.Contains(out, leaked) {
			t.Errorf("report leaks the absolute path %q", leaked)
		}
	}
}

// TestRunReport_AnalysisRootByteIdentity pins acceptance criterion 1 as
// an executable contract, plus the scratch-cwd and symlinked-root
// equivalences: four runs of the same report must produce identical
// stdout bytes —
//
//	A. from inside the module, flag omitted (today's behavior);
//	B. from inside the module, --analysis-root <module root> (the
//	   acceptance criterion: explicit root == omitted when the root is
//	   the cwd-derived module root);
//	C. from a scratch invocation dir, --analysis-root <module root>
//	   (the review-worktree form; report paths are root-relative in
//	   both, so the bytes match);
//	D. from the scratch dir, --analysis-root <symlink alias>
//	   (AR-FR-001: the canonicalized root produces the canonical
//	   report).
//
// The profile is passed as a relative path in every run, so AR-FR-005
// (explicit file-path flags resolve from the invocation directory) holds
// in all four forms. The equivalence carries the config/baseline
// exception (AR-FR-004, design D3 of
// analysis-root-config-from-invocation-dir): the fixture plants no
// .gaze.yaml or baseline anywhere, so every run discovers the same
// (empty) configuration — a root-side config is exactly what a
// flag-set run ignores, and the as-if-cd equivalence never covered
// root-side config discovery. The pinned now clock makes the Date
// header deterministic; markdown output carries no other run-relative
// bytes, so the comparison needs no normalization. Guarded by
// testing.Short because each run builds SSA (TC-011).
func TestRunReport_AnalysisRootByteIdentity(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: report byte-identity (each run builds SSA) in -short mode")
	}
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	root := writeAnalysisRootModule(t)
	writeAnalysisRootCoverProfile(t, root, "coverage.out")

	scratch := t.TempDir()
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")
	alias := filepath.Join(scratch, "root-alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatalf("creating root symlink: %v", err)
	}

	run := func(cwd, analysisRoot string, set bool) string {
		t.Helper()
		t.Chdir(cwd)
		var stdout, stderr bytes.Buffer
		err := runReport(reportParams{
			patterns:        []string{"./..."},
			format:          "markdown",
			analysisRoot:    analysisRoot,
			analysisRootSet: set,
			coverProfile:    "coverage.out",
			now:             reportAnalysisRootNow,
			stdout:          &stdout,
			stderr:          &stderr,
		})
		if err != nil {
			t.Fatalf("runReport(cwd %q, root %q, set %v) returned error: %v\nstderr:\n%s",
				cwd, analysisRoot, set, err, stderr.String())
		}
		return stdout.String()
	}

	// A: today's behavior — flag omitted, run from inside the module,
	// profile resolved relative to the invocation dir.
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

// TestRunReport_AnalysisRootCoverProfileFromInvocationDir pins design
// D1's resolution split (AR-FR-005): --analysis-root moves source
// discovery to the root while --coverprofile keeps resolving from the
// invocation directory. The root carries a decoy profile — a valid,
// parseable profile reporting DoWork's block as uncovered — while the
// invocation dir carries the real fully-covered profile, both named
// "coverage.out". A run that resolved the profile against the root
// would silently report 0% coverage; the invocation-dir resolution
// reports the real 100%. The CRAP section alone exercises the coverage
// join; --sections=crap keeps the run to a single SSA prebuild. The
// same config/baseline exception as the byte-identity test applies:
// the fixture plants no .gaze.yaml, so the CRAP step's exclude load
// anchors on the scratch invocation dir and finds defaults — the
// coverprofile and the config are two independent invocation-side
// reads (flag-resolved and derived respectively). Guarded by
// testing.Short because the prebuild builds SSA (TC-011).
func TestRunReport_AnalysisRootCoverProfileFromInvocationDir(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: report CRAP step (SSA prebuild) in -short mode")
	}
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	root := writeAnalysisRootModule(t)
	wantRoot := canonicalOf(t, root)

	// The decoy at the root: the same block as the real profile, but
	// with execution count 0, so a root-resolving implementation would
	// parse it successfully and report DoWork as uncovered — a silent
	// wrong answer, the failure mode this test must discriminate from.
	decoy := "mode: set\n" +
		"example.com/root/pkg/work.go:4.25,11.14 5 0\n"
	if err := os.WriteFile(filepath.Join(root, "coverage.out"), []byte(decoy), 0o644); err != nil {
		t.Fatalf("writing decoy profile at the root: %v", err)
	}

	scratch := t.TempDir()
	t.Chdir(scratch)
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:        []string{"./..."},
		format:          "markdown",
		sections:        []string{"crap"},
		analysisRoot:    root,
		analysisRootSet: true,
		coverProfile:    "coverage.out",
		now:             reportAnalysisRootNow,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err != nil {
		t.Fatalf("runReport returned error: %v\nstderr:\n%s", err, stderr.String())
	}
	out := stdout.String()

	// The invocation-dir profile (fully covered) wins over the root
	// decoy (uncovered): DoWork reports 100.0% line coverage and CRAP
	// 3.0, and the module average reflects one covered function of two.
	if !strings.Contains(out, "| `DoWork` | 3.0 | 3 | 100.0%") {
		t.Errorf("worst-CRAP table missing DoWork at CRAP 3.0 with 100.0%% coverage "+
			"(the root decoy profile would report 0.0%%):\n%s", out)
	}
	if !strings.Contains(out, "| Average line coverage | 50.0% |") {
		t.Errorf("CRAP metrics missing the invocation-dir profile's 50.0%% average line coverage:\n%s", out)
	}

	// Source discovery still follows the root: root-relative locations
	// with no absolute path leak (AR-FR-003).
	if !strings.Contains(out, "pkg/work.go:4") {
		t.Errorf("report missing root-relative DoWork location %q:\n%s", "pkg/work.go:4", out)
	}
	for _, leaked := range []string{wantRoot, root, scratch} {
		if strings.Contains(out, leaked) {
			t.Errorf("report leaks the absolute path %q", leaked)
		}
	}
}

// TestRunReport_AnalysisRootConfigFromInvocationDir pins the delta
// scenario "Report steps read config from the invocation directory"
// (renamed AR-FR-004; the RunnerOptions.ConfigDir thread of
// analysis-root-config-from-invocation-dir task 2.2): the report's
// CRAP step loads the exclude list from the invocation directory's
// .gaze.yaml, never from the root's. The invocation dir excludes
// pkg/legacy.go; the root carries a decoy excluding pkg/work.go. A
// run that consulted the invocation dir drops exactly LegacyHelper
// from the worst-CRAP table; one that consulted the root decoy would
// drop DoWork instead, and one that consulted no config would report
// both — the table discriminates all three. The surviving DoWork row
// carries a root-relative location, pinning that the analyzed packages
// still come from the root while only the config read moved.
// --sections=crap keeps the run to a single SSA prebuild, matching
// TestRunReport_AnalysisRootCoverProfileFromInvocationDir. Guarded by
// testing.Short because the prebuild builds SSA (TC-011).
func TestRunReport_AnalysisRootConfigFromInvocationDir(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: report CRAP step (SSA prebuild) in -short mode")
	}
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	root := writeAnalysisRootModule(t)
	wantRoot := canonicalOf(t, root)

	// Decoy config at the root: excludes DoWork instead. A run that
	// read the root's .gaze.yaml would drop DoWork's row and keep
	// LegacyHelper's — the exact inversion of the expected table.
	if err := os.WriteFile(filepath.Join(root, ".gaze.yaml"),
		[]byte("exclude:\n  - pkg/work.go\n"), 0o644); err != nil {
		t.Fatalf("writing root .gaze.yaml: %v", err)
	}

	scratch := t.TempDir()
	t.Chdir(scratch)
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")
	// Invocation-dir config: excludes the legacy file only.
	if err := os.WriteFile(filepath.Join(scratch, ".gaze.yaml"),
		[]byte("exclude:\n  - pkg/legacy.go\n"), 0o644); err != nil {
		t.Fatalf("writing scratch .gaze.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:        []string{"./..."},
		format:          "markdown",
		sections:        []string{"crap"},
		analysisRoot:    root,
		analysisRootSet: true,
		coverProfile:    "coverage.out",
		now:             reportAnalysisRootNow,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err != nil {
		t.Fatalf("runReport returned error: %v\nstderr:\n%s", err, stderr.String())
	}
	out := stdout.String()

	// The invocation dir's exclude dropped exactly LegacyHelper: DoWork
	// survives with its root-relative location...
	if !strings.Contains(out, "| `DoWork` | 3.0 | 3 | 100.0%") {
		t.Errorf("worst-CRAP table missing DoWork at CRAP 3.0 with 100.0%% coverage "+
			"(the root decoy exclude would drop it):\n%s", out)
	}
	if !strings.Contains(out, "pkg/work.go:4") {
		t.Errorf("report missing root-relative DoWork location %q:\n%s", "pkg/work.go:4", out)
	}
	// ...and LegacyHelper appears nowhere in the report.
	if strings.Contains(out, "LegacyHelper") {
		t.Errorf("report must not carry LegacyHelper (excluded by the invocation dir's .gaze.yaml):\n%s", out)
	}

	// AR-FR-003: no absolute path leak on either side.
	for _, leaked := range []string{wantRoot, root, scratch} {
		if strings.Contains(out, leaked) {
			t.Errorf("report leaks the absolute path %q", leaked)
		}
	}
}

// TestRunReport_AnalysisRootExternalAnalyzerConfigFromInvocationDir pins
// the "External analyzer session reads config from the invocation
// directory" scenario (AR-FR-004) through the report command — the
// third and last call site of the one initExternalSession seam the
// crap and quality external twins already pin. runReport derives its
// config dir from the invocation directory (walking up from the cwd)
// when --analysis-root redirects the analysis, so the session's
// analyzer command and exclude list come from the invocation
// directory's .gaze.yaml — never the analyzed root's — while
// root_path still receives the root (AR-FR-006). The scratch
// invocation dir declares a wrapper around the fake analyzer for
// "python" with exclude [vendor/**]; the root declares a poison
// analyzer command and a decoy exclude [root-poison/**]. A run that
// consulted the root's config would fail initializing the analyzer;
// one that consulted no config would fall through to tier-3 PATH
// convention and find nothing. Markdown needs no AI adapter, and the
// external path imposes no Go-module requirement, so neither side of
// the fixture needs a go.mod. Runs unguarded like its crap/quality
// siblings (TC-011): the fake analyzer is a stub subprocess and no
// nested `go test` is involved.
func TestRunReport_AnalysisRootExternalAnalyzerConfigFromInvocationDir(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	// The root models a non-Go project under review: its config is
	// untrusted review input and must never steer the session.
	root := t.TempDir()
	rootCfg := `analyzers:
  python:
    command: /nonexistent/gaze-analyzer-poison
    args: ["--stdio"]
exclude:
  - root-poison/**
`
	if err := os.WriteFile(filepath.Join(root, ".gaze.yaml"), []byte(rootCfg), 0o644); err != nil {
		t.Fatalf("writing root .gaze.yaml: %v", err)
	}

	scratch := t.TempDir()
	echoLog := filepath.Join(scratch, "echoed-init-params.log")
	wrapper := filepath.Join(scratch, "echo-init-params.sh")
	script := fmt.Sprintf("#!/bin/sh\nexec %q --echo-init-params \"$@\" 2>>%q\n", fakeBinaryPath, echoLog)
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatalf("writing analyzer wrapper script: %v", err)
	}
	scratchCfg := fmt.Sprintf(`analyzers:
  python:
    command: %s
    args: ["--stdio"]
exclude:
  - vendor/**
`, wrapper)
	if err := os.WriteFile(filepath.Join(scratch, ".gaze.yaml"), []byte(scratchCfg), 0o644); err != nil {
		t.Fatalf("writing scratch .gaze.yaml: %v", err)
	}

	// The config-dir derivation walks up from the cwd, so the test
	// stands in the invocation directory.
	t.Chdir(scratch)

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:        []string{"./..."},
		format:          "markdown",
		languageFlag:    "python",
		analysisRoot:    root,
		analysisRootSet: true,
		ctx:             context.Background(),
		now:             reportAnalysisRootNow,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err != nil {
		t.Fatalf("runReport returned error: %v\nstderr:\n%s", err, stderr.String())
	}
	out := stdout.String()

	// The session initialized through the invocation side's analyzer
	// command and the pipeline ran to a rendered report over the fake
	// analyzer's fixtures — reachable only through the scratch config.
	if !strings.Contains(out, "Total functions analyzed") {
		t.Errorf("report does not carry the CRAP scorecard (fake analyzer fixtures missing?):\n%s", out)
	}

	// The echoed initialize params pin the config half of the split —
	// exclude from the invocation dir, no trace of the root decoy...
	echoed, readErr := os.ReadFile(echoLog)
	if readErr != nil {
		t.Fatalf("reading echoed init params: %v", readErr)
	}
	if !strings.Contains(string(echoed), "fake_analyzer init params:") {
		t.Fatalf("analyzer did not echo its init params, log contains: %q", string(echoed))
	}
	if want := `"exclude":["vendor/**"]`; !strings.Contains(string(echoed), want) {
		t.Errorf("echoed initialize params must carry %s, got: %s", want, string(echoed))
	}
	if strings.Contains(string(echoed), "root-poison") {
		t.Errorf("echoed initialize params must not carry the root decoy exclude: %s", string(echoed))
	}

	// ...and the root half — root_path equals the resolved root, never
	// the invocation-side config dir (AR-FR-006).
	wantRootPath := fmt.Sprintf("%q:%q", "root_path", canonicalOf(t, root))
	if !strings.Contains(string(echoed), wantRootPath) {
		t.Errorf("echoed initialize params must carry %s, got: %s", wantRootPath, string(echoed))
	}
}
