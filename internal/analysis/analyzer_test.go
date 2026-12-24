package analysis_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/analysis"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// greetFixtureSrc is the single source file of the fixture
// module's library package. Greet and Fail have return shapes with
// known P0 side effects (ReturnValue and ErrorReturn); whisper is
// unexported, so it exercises the IncludeUnexported filter.
const greetFixtureSrc = `package greet

import "errors"

// Greet returns a greeting.
func Greet() string { return "hello" }

// Fail reports a failure.
func Fail() error { return errors.New("boom") }

func whisper() string { return "psst" }
`

// writeAnalysisModule creates a small Go module under a temp
// directory: a library package greet with the fixture source in
// greetFixtureSrc. It returns the module root directory.
func writeAnalysisModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":         "module example.com/analysismod\n\ngo 1.21\n",
		"greet/greet.go": greetFixtureSrc,
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// resultFunctions returns the analyzed function names, for failure
// messages.
func resultFunctions(results []taxonomy.AnalysisResult) []string {
	names := make([]string, 0, len(results))
	for _, r := range results {
		names = append(names, r.Target.Function)
	}
	return names
}

// TestLoadAndAnalyze_ResolvesInDirWhileCwdElsewhere pins the
// Options.Dir contract (openspec analysis-root-argument, design
// D3): LoadAndAnalyze must load and analyze the package in
// opts.Dir while the process working directory points at a tree
// with no Go source. If loading resolved against the cwd, the
// pattern could not resolve at all from the module-free scratch
// directory.
func TestLoadAndAnalyze_ResolvesInDirWhileCwdElsewhere(t *testing.T) {
	root := writeAnalysisModule(t)

	// The scratch cwd has no go.mod: the pattern can only resolve
	// through opts.Dir.
	scratch := t.TempDir()
	t.Chdir(scratch)

	results, err := analysis.LoadAndAnalyze(
		"example.com/analysismod/greet", analysis.Options{Dir: root})
	if err != nil {
		t.Fatalf("LoadAndAnalyze() failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected exactly 2 analyzed functions (Greet, Fail), got %d: %v",
			len(results), resultFunctions(results))
	}

	byFunc := make(map[string]taxonomy.AnalysisResult, len(results))
	for _, r := range results {
		byFunc[r.Target.Function] = r
	}

	greet, ok := byFunc["Greet"]
	if !ok {
		t.Fatalf("expected analyzed function Greet, got %v", resultFunctions(results))
	}
	if greet.Target.Package != "example.com/analysismod/greet" {
		t.Errorf("expected package path %q, got %q",
			"example.com/analysismod/greet", greet.Target.Package)
	}
	// The analyzed source must come from the root module's greet
	// package, not the scratch cwd.
	if want := filepath.Join("greet", "greet.go"); !strings.Contains(greet.Target.Location, want) {
		t.Errorf("expected Greet location to name %q, got %q", want, greet.Target.Location)
	}
	// Greet returns a string: exactly one P0 ReturnValue effect
	// targeting the string type.
	if len(greet.SideEffects) != 1 {
		t.Fatalf("expected exactly 1 side effect for Greet, got %d: %+v",
			len(greet.SideEffects), greet.SideEffects)
	}
	ge := greet.SideEffects[0]
	if ge.Type != taxonomy.ReturnValue {
		t.Errorf("expected side effect type %q, got %q", taxonomy.ReturnValue, ge.Type)
	}
	if ge.Tier != taxonomy.TierP0 {
		t.Errorf("expected tier %q, got %q", taxonomy.TierP0, ge.Tier)
	}
	if ge.Target != "string" {
		t.Errorf("expected effect target %q, got %q", "string", ge.Target)
	}

	fail, ok := byFunc["Fail"]
	if !ok {
		t.Fatalf("expected analyzed function Fail, got %v", resultFunctions(results))
	}
	// Fail returns an error: exactly one P0 ErrorReturn effect
	// targeting the error type.
	if len(fail.SideEffects) != 1 {
		t.Fatalf("expected exactly 1 side effect for Fail, got %d: %+v",
			len(fail.SideEffects), fail.SideEffects)
	}
	fe := fail.SideEffects[0]
	if fe.Type != taxonomy.ErrorReturn {
		t.Errorf("expected side effect type %q, got %q", taxonomy.ErrorReturn, fe.Type)
	}
	if fe.Tier != taxonomy.TierP0 {
		t.Errorf("expected tier %q, got %q", taxonomy.TierP0, fe.Tier)
	}
	if fe.Target != "error" {
		t.Errorf("expected effect target %q, got %q", "error", fe.Target)
	}

	// whisper is unexported: default Options must exclude it.
	if _, ok := byFunc["whisper"]; ok {
		t.Error("expected unexported function whisper to be excluded by default Options")
	}
}

// TestLoadAndAnalyze_IncludeUnexported proves Options fields other
// than Dir still thread through LoadAndAnalyze: with
// IncludeUnexported set, the fixture's unexported function is
// analyzed alongside the exported ones.
func TestLoadAndAnalyze_IncludeUnexported(t *testing.T) {
	root := writeAnalysisModule(t)

	scratch := t.TempDir()
	t.Chdir(scratch)

	results, err := analysis.LoadAndAnalyze(
		"example.com/analysismod/greet",
		analysis.Options{Dir: root, IncludeUnexported: true},
	)
	if err != nil {
		t.Fatalf("LoadAndAnalyze() failed: %v", err)
	}

	var whisper *taxonomy.AnalysisResult
	for i := range results {
		if results[i].Target.Function == "whisper" {
			whisper = &results[i]
			break
		}
	}
	if whisper == nil {
		t.Fatalf("expected unexported function whisper in results, got %v",
			resultFunctions(results))
	}
	if len(whisper.SideEffects) != 1 || whisper.SideEffects[0].Type != taxonomy.ReturnValue {
		t.Errorf("expected exactly one ReturnValue effect for whisper, got %+v",
			whisper.SideEffects)
	}
}

// TestLoadAndAnalyze_EmptyDirErrors pins the fail-closed rule: an
// empty Options.Dir must surface the loader's empty-dir error
// rather than silently resolving against the process working
// directory.
func TestLoadAndAnalyze_EmptyDirErrors(t *testing.T) {
	for _, pattern := range []string{"./...", "example.com/analysismod/greet"} {
		results, err := analysis.LoadAndAnalyze(pattern, analysis.Options{})
		if err == nil {
			t.Fatalf("LoadAndAnalyze(%q, Options{}) expected error for empty Dir, got nil", pattern)
		}
		if results != nil {
			t.Errorf("expected nil results alongside the error for pattern %q, got %v", pattern, results)
		}
		if !strings.Contains(err.Error(), "dir must not be empty") {
			t.Errorf("error should state the empty-dir rule for pattern %q, got: %v", pattern, err)
		}
		if !strings.Contains(err.Error(), pattern) {
			t.Errorf("error should name pattern %q, got: %v", pattern, err)
		}
	}
}
